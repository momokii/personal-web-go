// Package github fetches public profile and repository metadata for the
// portfolio's live GitHub overview and dynamically selected work. All requests
// are serial, cached in memory with an adaptive TTL, and revalidate with ETags
// so the page never blocks on the upstream API and tokens stay server-side.
package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	DefaultUsername   = "momokii"
	DefaultBaseURL    = "https://api.github.com"
	DefaultTokenTTL   = 20 * time.Minute
	DefaultNoTokenTTL = 60 * time.Minute

	defaultTimeout       = 8 * time.Second
	failureBackoff       = time.Minute
	maxRepoPages         = 3
	selectedLimit        = 6
	overviewMonths       = 12
	maxOverviewLanguages = 8
	minDescriptionRune   = 20
	apiVersion           = "2022-11-28"
	userAgent            = "kelanach-web/1.0"
	maxResponseBytes     = 8 << 20
)

type Config struct {
	// Username is the public GitHub login to display (defaults to momokii).
	Username string
	// Token is an optional read-only token used only for server-side requests.
	// With a token the default TTL is 20 minutes; without one it is 60 minutes.
	Token string
	// BaseURL overrides the GitHub API origin (tests and local proxies).
	BaseURL string
	// TTL overrides the adaptive default when positive.
	TTL time.Duration
	// Timeout bounds each upstream request (default 8s).
	Timeout time.Duration
}

type Language struct {
	Name    string  `json:"name"`
	Bytes   int64   `json:"bytes"`
	Percent float64 `json:"percent"`
	Start   float64 `json:"-"`
}

type MonthCount struct {
	Month     string   `json:"month"`
	Label     string   `json:"label"`
	FullLabel string   `json:"full_label"`
	Count     int      `json:"count"`
	Repos     []string `json:"repos"`
	Percent   float64  `json:"percent"`
	Y         float64  `json:"-"`
	Peak      bool     `json:"peak"`
}

type LanguageCount struct {
	Name       string   `json:"name"`
	Count      int      `json:"count"`
	Repos      []string `json:"repos"`
	Share      float64  `json:"share"`
	BarPercent float64  `json:"bar_percent"`
}

type Overview struct {
	TotalStars         int             `json:"total_stars"`
	TotalForks         int             `json:"total_forks"`
	ActiveLast12Months int             `json:"active_last_12_months"`
	LanguagesUsed      int             `json:"languages_used"`
	PushedByMonth      []MonthCount    `json:"pushed_by_month"`
	TopLanguages       []LanguageCount `json:"top_languages"`
	PulseSummary       string          `json:"-"`
	LanguageSummary    string          `json:"-"`
}

type ScoreParts struct {
	Recency     float64 `json:"recency"`
	Description float64 `json:"description"`
	Homepage    int     `json:"homepage"`
	License     int     `json:"license"`
	Stars       int     `json:"stars"`
}

type SelectedRepo struct {
	Rank            int        `json:"rank"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	URL             string     `json:"url"`
	Homepage        string     `json:"homepage,omitempty"`
	License         string     `json:"license,omitempty"`
	Language        string     `json:"language"`
	Languages       []Language `json:"languages"`
	LanguageSummary string     `json:"-"`
	Commits         int        `json:"commits"`
	Stars           int        `json:"stars"`
	Forks           int        `json:"forks"`
	CreatedAt       string     `json:"created_at"`
	CreatedLabel    string     `json:"-"`
	PushedAt        string     `json:"pushed_at"`
	PushedLabel     string     `json:"-"`
	LatestRelease   *string    `json:"latest_release"`
	Score           float64    `json:"score"`
	ScoreParts      ScoreParts `json:"score_parts"`
}

type Profile struct {
	PublicRepos    int    `json:"public_repos,omitempty"`
	Followers      int    `json:"followers,omitempty"`
	AccountCreated string `json:"account_created,omitempty"`
}

type Snapshot struct {
	Username      string         `json:"username"`
	FetchedAt     *time.Time     `json:"fetched_at"`
	Profile       Profile        `json:"profile"`
	LastPush      string         `json:"last_push"`
	LastPushLabel string         `json:"-"`
	Overview      Overview       `json:"overview"`
	Selected      []SelectedRepo `json:"selected"`
}

// EmptySnapshot returns the cold-cache payload rendered before the first
// successful fetch (and while upstream data is unavailable).
func EmptySnapshot(username string) Snapshot {
	username = strings.TrimSpace(username)
	if username == "" {
		username = DefaultUsername
	}
	return Snapshot{
		Username: username,
		Profile:  Profile{},
		Overview: Overview{
			PushedByMonth: []MonthCount{},
			TopLanguages:  []LanguageCount{},
		},
		Selected: []SelectedRepo{},
	}
}

type rawResponse struct {
	etag string
	body []byte
	link string
}

type Client struct {
	baseURL    string
	username   string
	token      string
	ttl        time.Duration
	httpClient *http.Client
	now        func() time.Time

	raw map[string]rawResponse

	mu           sync.Mutex
	cached       *Snapshot
	cachedAt     time.Time
	refreshing   bool
	blockedUntil time.Time
}

// NewClient builds a GitHub client. Empty baseURL/username and non-positive
// timeout/ttl fall back to defaults; TTL is adaptive when Token presence
// changes the primary rate limit (20 minutes with a token, 60 without).
func NewClient(cfg Config) *Client {
	username := strings.TrimSpace(cfg.Username)
	if username == "" {
		username = DefaultUsername
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	token := strings.TrimSpace(cfg.Token)
	ttl := cfg.TTL
	if ttl <= 0 {
		if token != "" {
			ttl = DefaultTokenTTL
		} else {
			ttl = DefaultNoTokenTTL
		}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	return &Client{
		baseURL:    baseURL,
		username:   username,
		token:      token,
		ttl:        ttl,
		httpClient: &http.Client{Timeout: timeout},
		now:        time.Now,
		raw:        make(map[string]rawResponse),
	}
}

func (c *Client) Username() string { return c.username }

// Cached returns a copy of the last successful snapshot without touching the
// network. A cold cache returns an empty snapshot and ok=false.
func (c *Client) Cached() (Snapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cached == nil {
		return EmptySnapshot(c.username), false
	}
	return *c.cached, true
}

// Refresh starts a background fetch when the cache is missing or older than
// the TTL, coalescing concurrent callers and respecting any active rate-limit
// block. Callers never block on upstream requests.
func (c *Client) Refresh() {
	now := c.now()
	c.mu.Lock()
	if c.refreshing {
		c.mu.Unlock()
		return
	}
	if !c.blockedUntil.IsZero() && now.Before(c.blockedUntil) {
		c.mu.Unlock()
		return
	}
	if c.cached != nil && now.Sub(c.cachedAt) < c.ttl {
		c.mu.Unlock()
		return
	}
	c.refreshing = true
	c.mu.Unlock()

	go func() {
		snap, err := c.fetch()
		c.mu.Lock()
		c.refreshing = false
		if err == nil {
			c.cached = &snap
			c.cachedAt = c.now()
		}
		c.mu.Unlock()
		if err != nil {
			var rl *rateLimitError
			if !errors.As(err, &rl) {
				// Back off after generic failures so frequent page views cannot
				// turn a flaky upstream into a request storm.
				c.setBlockedUntil(c.now().Add(failureBackoff))
			}
			log.Printf("github refresh failed: %v", err)
		}
	}()
}

type rawUser struct {
	Login       string    `json:"login"`
	PublicRepos int       `json:"public_repos"`
	Followers   int       `json:"followers"`
	CreatedAt   time.Time `json:"created_at"`
}

type rawLicense struct {
	SPDXID string `json:"spdx_id"`
}

type rawRepo struct {
	Name            string      `json:"name"`
	Description     string      `json:"description"`
	Language        string      `json:"language"`
	StargazersCount int         `json:"stargazers_count"`
	ForksCount      int         `json:"forks_count"`
	PushedAt        time.Time   `json:"pushed_at"`
	CreatedAt       time.Time   `json:"created_at"`
	Homepage        string      `json:"homepage"`
	Archived        bool        `json:"archived"`
	Fork            bool        `json:"fork"`
	License         *rawLicense `json:"license"`
}

type rawRelease struct {
	TagName string `json:"tag_name"`
}

type selectedDetail struct {
	languages map[string]int64
	commits   int
	release   *string
}

type scoredRepo struct {
	raw   rawRepo
	score float64
	parts ScoreParts
}

type rateLimitError struct {
	until time.Time
}

func (e *rateLimitError) Error() string {
	return "github: rate limited until " + e.until.Format(time.RFC3339)
}

func (c *Client) fetch() (Snapshot, error) {
	profile, err := c.fetchProfile()
	if err != nil {
		return Snapshot{}, err
	}
	repos, err := c.fetchRepos()
	if err != nil {
		return Snapshot{}, err
	}
	fetchedAt := c.now().UTC()
	selected := rankSelected(c.username, repos, fetchedAt)
	details, err := c.fetchSelectedDetails(selected)
	if err != nil {
		return Snapshot{}, err
	}
	return normalizeSnapshot(c.username, profile, repos, selected, details, fetchedAt), nil
}

func (c *Client) fetchProfile() (rawUser, error) {
	resp, err := c.getURL(c.apiURL("/users/" + url.PathEscape(c.username)))
	if err != nil {
		return rawUser{}, err
	}
	if resp.status != http.StatusOK {
		return rawUser{}, fmt.Errorf("github: profile status %d", resp.status)
	}
	var user rawUser
	if err := json.Unmarshal(resp.body, &user); err != nil {
		return rawUser{}, fmt.Errorf("github: decode profile: %w", err)
	}
	return user, nil
}

func (c *Client) fetchRepos() ([]rawRepo, error) {
	next := c.apiURL("/users/" + url.PathEscape(c.username) + "/repos?per_page=100&sort=pushed&direction=desc")
	var all []rawRepo
	for page := 0; page < maxRepoPages && next != ""; page++ {
		resp, err := c.getURL(next)
		if err != nil {
			return nil, err
		}
		if resp.status != http.StatusOK {
			return nil, fmt.Errorf("github: repositories status %d", resp.status)
		}
		var batch []rawRepo
		if err := json.Unmarshal(resp.body, &batch); err != nil {
			return nil, fmt.Errorf("github: decode repositories: %w", err)
		}
		all = append(all, batch...)
		next = ""
		if ref := parseLink(resp.link)["next"]; ref != "" {
			nextURL, err := c.sameOriginURL(ref)
			if err != nil {
				return nil, err
			}
			next = nextURL
		}
	}
	return all, nil
}

// rankSelected implements the transparent selected-work score from
// docs/GITHUB-DYNAMIC-RESEARCH.md: recency 55, description clarity 20,
// homepage 8, license 7 and stars 10 (max 100), with deterministic tie-breaks.
func rankSelected(username string, repos []rawRepo, fetchedAt time.Time) []scoredRepo {
	excluded := map[string]bool{
		strings.ToLower(username): true,
		"personal-web-go":         true,
	}
	candidates := make([]scoredRepo, 0, selectedLimit)
	for _, r := range repos {
		if r.Fork || r.Archived || excluded[strings.ToLower(r.Name)] {
			continue
		}
		desc := strings.TrimSpace(r.Description)
		if utf8.RuneCountInString(desc) < minDescriptionRune {
			continue
		}
		score, parts := scoreRepo(r, desc, fetchedAt)
		candidates = append(candidates, scoredRepo{raw: r, score: score, parts: parts})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if !a.raw.PushedAt.Equal(b.raw.PushedAt) {
			return a.raw.PushedAt.After(b.raw.PushedAt)
		}
		return a.raw.Name < b.raw.Name
	})
	if len(candidates) > selectedLimit {
		candidates = candidates[:selectedLimit]
	}
	return candidates
}

func scoreRepo(r rawRepo, desc string, fetchedAt time.Time) (float64, ScoreParts) {
	ageDays := fetchedAt.Sub(r.PushedAt).Hours() / 24
	if ageDays < 0 {
		ageDays = 0
	}
	recency := 55 * math.Max(0, 1-ageDays/180)
	clarity := 20 * math.Min(float64(utf8.RuneCountInString(desc)), 120) / 120
	homepage := 0
	if strings.TrimSpace(r.Homepage) != "" {
		homepage = 8
	}
	license := 0
	if licenseLabel(r.License) != "" {
		license = 7
	}
	stars := r.StargazersCount
	if stars < 0 {
		stars = 0
	}
	starPoints := int(math.Min(float64(stars), 5)) * 2
	total := recency + clarity + float64(homepage+license+starPoints)
	parts := ScoreParts{
		Recency:     math.Round(recency*10) / 10,
		Description: math.Round(clarity*10) / 10,
		Homepage:    homepage,
		License:     license,
		Stars:       starPoints,
	}
	return math.Round(total*10) / 10, parts
}

func (c *Client) fetchSelectedDetails(selected []scoredRepo) (map[string]*selectedDetail, error) {
	details := make(map[string]*selectedDetail, len(selected))
	base := "/repos/" + url.PathEscape(c.username) + "/"
	for _, cand := range selected {
		repo := cand.raw.Name
		detail := &selectedDetail{languages: map[string]int64{}}
		details[repo] = detail

		langResp, err := c.getURL(c.apiURL(base + url.PathEscape(repo) + "/languages"))
		if err != nil {
			return nil, err
		}
		switch langResp.status {
		case http.StatusOK:
			if err := json.Unmarshal(langResp.body, &detail.languages); err != nil {
				return nil, fmt.Errorf("github: decode languages for %s: %w", repo, err)
			}
		case http.StatusNotFound:
			// Leave languages empty; the card still renders other live data.
		default:
			return nil, fmt.Errorf("github: languages for %s status %d", repo, langResp.status)
		}

		commitResp, err := c.getURL(c.apiURL(base + url.PathEscape(repo) + "/commits?per_page=1"))
		if err != nil {
			return nil, err
		}
		switch commitResp.status {
		case http.StatusOK:
			detail.commits = 1
			if last := parseLink(commitResp.link)["last"]; last != "" {
				if page := linkPage(last); page > 0 {
					detail.commits = page
				}
			}
		case http.StatusConflict, http.StatusNotFound:
			detail.commits = 0
		default:
			return nil, fmt.Errorf("github: commits for %s status %d", repo, commitResp.status)
		}

		releaseResp, err := c.getURL(c.apiURL(base + url.PathEscape(repo) + "/releases/latest"))
		if err != nil {
			return nil, err
		}
		switch releaseResp.status {
		case http.StatusOK:
			var rel rawRelease
			if err := json.Unmarshal(releaseResp.body, &rel); err != nil {
				return nil, fmt.Errorf("github: decode latest release for %s: %w", repo, err)
			}
			if rel.TagName != "" {
				tag := rel.TagName
				detail.release = &tag
			}
		case http.StatusNotFound:
			detail.release = nil
		default:
			return nil, fmt.Errorf("github: latest release for %s status %d", repo, releaseResp.status)
		}
	}
	return details, nil
}

func normalizeSnapshot(username string, profile rawUser, repos []rawRepo, selected []scoredRepo, details map[string]*selectedDetail, fetchedAt time.Time) Snapshot {
	snap := EmptySnapshot(username)
	t := fetchedAt.UTC()
	snap.FetchedAt = &t
	snap.Profile = Profile{
		PublicRepos:    profile.PublicRepos,
		Followers:      profile.Followers,
		AccountCreated: formatTime(profile.CreatedAt),
	}

	var lastPush time.Time
	for _, r := range repos {
		if r.PushedAt.After(lastPush) {
			lastPush = r.PushedAt
		}
	}
	if !lastPush.IsZero() {
		snap.LastPush = formatTime(lastPush)
		snap.LastPushLabel = formatDate(lastPush)
	}
	snap.Overview = buildOverview(repos, fetchedAt)

	for i, cand := range selected {
		r := cand.raw
		detail := details[r.Name]
		if detail == nil {
			detail = &selectedDetail{languages: map[string]int64{}}
		}
		item := SelectedRepo{
			Rank:          i + 1,
			Name:          r.Name,
			Description:   strings.TrimSpace(r.Description),
			URL:           fmt.Sprintf("https://github.com/%s/%s", username, r.Name),
			Homepage:      validHomepage(r.Homepage),
			License:       licenseLabel(r.License),
			Language:      r.Language,
			Commits:       detail.commits,
			Stars:         r.StargazersCount,
			Forks:         r.ForksCount,
			CreatedAt:     formatTime(r.CreatedAt),
			CreatedLabel:  formatDate(r.CreatedAt),
			PushedAt:      formatTime(r.PushedAt),
			PushedLabel:   formatDate(r.PushedAt),
			LatestRelease: detail.release,
			Score:         cand.score,
			ScoreParts:    cand.parts,
		}
		item.Languages, item.LanguageSummary = groupLanguages(detail.languages)
		snap.Selected = append(snap.Selected, item)
	}
	return snap
}

func buildOverview(repos []rawRepo, fetchedAt time.Time) Overview {
	ov := Overview{
		PushedByMonth: []MonthCount{},
		TopLanguages:  []LanguageCount{},
	}
	langCounts := map[string]int{}
	langRepos := map[string][]string{}
	totalWithLang := 0
	activeCutoff := fetchedAt.AddDate(-1, 0, 0)

	currentMonth := time.Date(fetchedAt.Year(), fetchedAt.Month(), 1, 0, 0, 0, 0, time.UTC)
	months := make([]time.Time, overviewMonths)
	for i := 0; i < overviewMonths; i++ {
		months[i] = currentMonth.AddDate(0, -(overviewMonths - 1 - i), 0)
	}
	monthlyCounts := make([]int, overviewMonths)
	monthlyRepos := make([][]string, overviewMonths)
	for i := range monthlyRepos {
		monthlyRepos[i] = []string{}
	}

	for _, r := range repos {
		if r.Fork || r.Archived {
			continue
		}
		if !r.PushedAt.IsZero() && !r.PushedAt.Before(activeCutoff) {
			ov.ActiveLast12Months++
		}
		if r.Language != "" {
			langCounts[r.Language]++
			langRepos[r.Language] = append(langRepos[r.Language], r.Name)
			totalWithLang++
		}
		if !r.PushedAt.IsZero() {
			pushedMonth := time.Date(r.PushedAt.Year(), r.PushedAt.Month(), 1, 0, 0, 0, 0, time.UTC)
			for i, m := range months {
				if pushedMonth.Equal(m) {
					monthlyCounts[i]++
					monthlyRepos[i] = append(monthlyRepos[i], r.Name)
					break
				}
			}
		}
		if r.StargazersCount > 0 {
			ov.TotalStars += r.StargazersCount
		}
		if r.ForksCount > 0 {
			ov.TotalForks += r.ForksCount
		}
	}

	maxMonth := 0
	for _, count := range monthlyCounts {
		if count > maxMonth {
			maxMonth = count
		}
	}
	pulseParts := make([]string, 0, overviewMonths)
	for i, m := range months {
		count := monthlyCounts[i]
		percent, y := 0.0, 100.0
		if maxMonth > 0 {
			percent = float64(count) / float64(maxMonth) * 100
			y = 100 - percent
		}
		fullLabel := m.Format("Jan 2006")
		ov.PushedByMonth = append(ov.PushedByMonth, MonthCount{
			Month:     m.Format("2006-01"),
			Label:     m.Format("Jan"),
			FullLabel: fullLabel,
			Count:     count,
			Repos:     monthlyRepos[i],
			Percent:   percent,
			Y:         y,
			Peak:      maxMonth > 0 && count == maxMonth,
		})
		pulseParts = append(pulseParts, fmt.Sprintf("%s: %d", fullLabel, count))
	}
	ov.PulseSummary = strings.Join(pulseParts, ", ")

	ov.LanguagesUsed = len(langCounts)
	top := make([]LanguageCount, 0, len(langCounts))
	maxLang := 0
	for name, count := range langCounts {
		if count > maxLang {
			maxLang = count
		}
		top = append(top, LanguageCount{Name: name, Count: count, Repos: langRepos[name]})
	}
	if maxLang == 0 {
		maxLang = 1
	}
	langParts := make([]string, 0, len(top))
	for i := range top {
		if totalWithLang > 0 {
			top[i].Share = float64(top[i].Count) / float64(totalWithLang) * 100
		}
		top[i].BarPercent = float64(top[i].Count) / float64(maxLang) * 100
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Count != top[j].Count {
			return top[i].Count > top[j].Count
		}
		return top[i].Name < top[j].Name
	})
	if len(top) > maxOverviewLanguages {
		top = top[:maxOverviewLanguages]
	}
	for _, lang := range top {
		langParts = append(langParts, fmt.Sprintf("%s %d", lang.Name, lang.Count))
	}
	ov.TopLanguages = top
	ov.LanguageSummary = strings.Join(langParts, ", ")
	return ov
}

func licenseLabel(l *rawLicense) string {
	if l == nil {
		return ""
	}
	spdx := strings.TrimSpace(l.SPDXID)
	if spdx == "" || strings.EqualFold(spdx, "NOASSERTION") {
		return ""
	}
	return spdx
}

func validHomepage(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return raw
}

func groupLanguages(raw map[string]int64) ([]Language, string) {
	if len(raw) == 0 {
		return []Language{}, ""
	}
	all := make([]Language, 0, len(raw))
	var total int64
	for name, bytes := range raw {
		if bytes <= 0 {
			continue
		}
		all = append(all, Language{Name: name, Bytes: bytes})
		total += bytes
	}
	if total == 0 {
		return []Language{}, ""
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Bytes != all[j].Bytes {
			return all[i].Bytes > all[j].Bytes
		}
		return all[i].Name < all[j].Name
	})

	segments := make([]Language, 0, 5)
	var otherBytes int64
	for i, lang := range all {
		if i < 4 {
			segments = append(segments, Language{Name: lang.Name, Bytes: lang.Bytes})
		} else {
			otherBytes += lang.Bytes
		}
	}
	if otherBytes > 0 {
		segments = append(segments, Language{Name: "Other", Bytes: otherBytes})
	}

	var start float64
	parts := make([]string, 0, len(segments))
	for i := range segments {
		pct := float64(segments[i].Bytes) / float64(total) * 100
		segments[i].Percent = pct
		segments[i].Start = start
		start += pct
		parts = append(parts, fmt.Sprintf("%s %.0f%%", segments[i].Name, pct))
	}
	return segments, strings.Join(parts, ", ")
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2 Jan 2006")
}

type apiResponse struct {
	status int
	body   []byte
	link   string
}

func (c *Client) apiURL(path string) string {
	return c.baseURL + path
}

func (c *Client) getURL(fullURL string) (apiResponse, error) {
	req, err := http.NewRequest(http.MethodGet, fullURL, nil)
	if err != nil {
		return apiResponse{}, fmt.Errorf("github: build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", userAgent)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if entry, ok := c.raw[fullURL]; ok && entry.etag != "" {
		req.Header.Set("If-None-Match", entry.etag)
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return apiResponse{}, fmt.Errorf("github: request failed: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusNotModified {
		entry, ok := c.raw[fullURL]
		if !ok {
			return apiResponse{}, errors.New("github: unexpected 304 without cached body")
		}
		return apiResponse{status: http.StatusOK, body: entry.body, link: entry.link}, nil
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return apiResponse{}, fmt.Errorf("github: read response: %w", err)
	}

	if res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests {
		until := retryUntil(res.Header, c.now())
		if until.IsZero() {
			until = c.now().Add(time.Minute)
		}
		c.setBlockedUntil(until)
		return apiResponse{status: res.StatusCode}, &rateLimitError{until: until}
	}

	if res.StatusCode == http.StatusOK {
		if etag := res.Header.Get("ETag"); etag != "" {
			c.raw[fullURL] = rawResponse{etag: etag, body: body, link: res.Header.Get("Link")}
		}
	}
	return apiResponse{
		status: res.StatusCode,
		body:   body,
		link:   res.Header.Get("Link"),
	}, nil
}

func (c *Client) setBlockedUntil(until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if until.After(c.blockedUntil) {
		c.blockedUntil = until
	}
}

func retryUntil(h http.Header, now time.Time) time.Time {
	if raw := strings.TrimSpace(h.Get("Retry-After")); raw != "" {
		if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
			return now.Add(time.Duration(secs) * time.Second)
		}
		if t, err := http.ParseTime(raw); err == nil && t.After(now) {
			return t
		}
	}
	if raw := strings.TrimSpace(h.Get("X-RateLimit-Reset")); raw != "" {
		if unix, err := strconv.ParseInt(raw, 10, 64); err == nil {
			t := time.Unix(unix, 0).UTC()
			if t.After(now) {
				return t
			}
		}
	}
	return time.Time{}
}

// parseLink parses RFC 5988 Link headers into a rel -> URL map.
func parseLink(header string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(header, ",") {
		segs := strings.Split(part, ";")
		if len(segs) < 2 {
			continue
		}
		raw := strings.TrimSpace(segs[0])
		if !strings.HasPrefix(raw, "<") || !strings.HasSuffix(raw, ">") {
			continue
		}
		linkURL := strings.TrimSpace(raw[1 : len(raw)-1])
		for _, seg := range segs[1:] {
			seg = strings.TrimSpace(seg)
			if !strings.HasPrefix(seg, "rel=") {
				continue
			}
			rel := strings.Trim(strings.TrimPrefix(seg, "rel="), `"`)
			if rel != "" {
				out[rel] = linkURL
			}
		}
	}
	return out
}

func linkPage(link string) int {
	u, err := url.Parse(link)
	if err != nil {
		return 0
	}
	page, err := strconv.Atoi(u.Query().Get("page"))
	if err != nil || page <= 0 {
		return 0
	}
	return page
}

// sameOriginURL resolves a Link reference against the API base and rejects
// cross-origin URLs so an authorization header is never forwarded elsewhere.
func (c *Client) sameOriginURL(ref string) (string, error) {
	resolved := resolveURL(c.baseURL, ref)
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("github: parse api base: %w", err)
	}
	target, err := url.Parse(resolved)
	if err != nil {
		return "", fmt.Errorf("github: parse pagination link: %w", err)
	}
	if !strings.EqualFold(target.Scheme, base.Scheme) || !strings.EqualFold(target.Host, base.Host) {
		return "", errors.New("github: pagination link origin mismatch")
	}
	return resolved, nil
}

func resolveURL(baseURL, ref string) string {
	base, err := url.Parse(baseURL + "/")
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(r).String()
}
