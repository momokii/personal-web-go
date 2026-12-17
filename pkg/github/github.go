// Package github fetches public profile and repository metadata for the
// portfolio's GitHub-backed project layer. All requests are serial, cached in
// memory with an adaptive TTL, and revalidate with ETags so the page never
// blocks on the upstream API and tokens stay server-side.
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

	defaultTimeout      = 8 * time.Second
	failureBackoff      = time.Minute
	maxRepoPages        = 3
	maxRecent           = 30
	minDescriptionRune  = 20
	maxRecentPerPageCap = 30
	apiVersion          = "2022-11-28"
	userAgent           = "kelanach-web/1.0"
	maxResponseBytes    = 8 << 20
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

type Featured struct {
	Slug            string     `json:"slug"`
	Repo            string     `json:"repo"`
	URL             string     `json:"url"`
	Exists          bool       `json:"exists"`
	Languages       []Language `json:"languages"`
	LanguageSummary string     `json:"-"`
	Stars           int        `json:"stars"`
	Forks           int        `json:"forks"`
	CreatedAt       string     `json:"created_at"`
	PushedAt        string     `json:"pushed_at"`
	PushedLabel     string     `json:"-"`
	Commits         int        `json:"commits"`
	LatestRelease   *string    `json:"latest_release"`
}

type Profile struct {
	PublicRepos    int    `json:"public_repos,omitempty"`
	Followers      int    `json:"followers,omitempty"`
	AccountCreated string `json:"account_created,omitempty"`
}

type RecentRepo struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Language    string  `json:"language"`
	Stars       int     `json:"stars"`
	Forks       int     `json:"forks"`
	PushedAt    string  `json:"pushed_at"`
	CreatedAt   string  `json:"created_at"`
	HasHomepage bool    `json:"has_homepage"`
	HasLicense  bool    `json:"has_license"`
	Score       float64 `json:"score"`
	URL         string  `json:"url"`
}

type LanguageCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Snapshot struct {
	Username       string              `json:"username"`
	FetchedAt      *time.Time          `json:"fetched_at"`
	Profile        Profile             `json:"profile"`
	LastPush       string              `json:"last_push"`
	LastPushLabel  string              `json:"-"`
	Languages      []LanguageCount     `json:"languages"`
	Featured       []Featured          `json:"featured"`
	FeaturedBySlug map[string]Featured `json:"-"`
	Recent         []RecentRepo        `json:"recent"`
}

// EmptySnapshot returns the cold-cache payload rendered before the first
// successful fetch (and while upstream data is unavailable).
func EmptySnapshot(username string) Snapshot {
	username = strings.TrimSpace(username)
	if username == "" {
		username = DefaultUsername
	}
	return Snapshot{
		Username:       username,
		Profile:        Profile{},
		Languages:      []LanguageCount{},
		Featured:       []Featured{},
		FeaturedBySlug: map[string]Featured{},
		Recent:         []RecentRepo{},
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

type featuredDef struct {
	Slug string
	Repo string
}

var featuredDefs = []featuredDef{
	{"higth", "highth"},
	{"zerodrop", "zerodrop"},
	{"codecheck", "go-codecheck"},
	{"thermavibe", "thermavibe"},
	{"grafana", "grafa-monit"},
	{"cli-notes", "go-cli-notes"},
	{"sso", "go-sso-web"},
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

type featuredDetail struct {
	exists    bool
	languages map[string]int64
	commits   int
	release   *string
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
	details, err := c.fetchFeaturedDetails(repos)
	if err != nil {
		return Snapshot{}, err
	}
	fetchedAt := c.now().UTC()
	return normalizeSnapshot(c.username, profile, repos, details, fetchedAt), nil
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

func (c *Client) fetchFeaturedDetails(repos []rawRepo) (map[string]featuredDetail, error) {
	byName := make(map[string]rawRepo, len(repos))
	for _, r := range repos {
		byName[r.Name] = r
	}
	details := make(map[string]featuredDetail, len(featuredDefs))
	base := "/repos/" + url.PathEscape(c.username) + "/"
	for _, def := range featuredDefs {
		detail := featuredDetail{languages: map[string]int64{}}
		meta, ok := byName[def.Repo]
		if !ok || meta.Archived {
			details[def.Slug] = detail
			continue
		}

		langResp, err := c.getURL(c.apiURL(base + url.PathEscape(def.Repo) + "/languages"))
		if err != nil {
			return nil, err
		}
		switch langResp.status {
		case http.StatusOK:
			if err := json.Unmarshal(langResp.body, &detail.languages); err != nil {
				return nil, fmt.Errorf("github: decode languages for %s: %w", def.Repo, err)
			}
		case http.StatusNotFound:
			details[def.Slug] = detail
			continue
		default:
			return nil, fmt.Errorf("github: languages for %s status %d", def.Repo, langResp.status)
		}

		commitResp, err := c.getURL(c.apiURL(base + url.PathEscape(def.Repo) + "/commits?per_page=1"))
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
		case http.StatusConflict:
			detail.commits = 0
		case http.StatusNotFound:
			details[def.Slug] = detail
			continue
		default:
			return nil, fmt.Errorf("github: commits for %s status %d", def.Repo, commitResp.status)
		}

		releaseResp, err := c.getURL(c.apiURL(base + url.PathEscape(def.Repo) + "/releases/latest"))
		if err != nil {
			return nil, err
		}
		switch releaseResp.status {
		case http.StatusOK:
			var rel rawRelease
			if err := json.Unmarshal(releaseResp.body, &rel); err != nil {
				return nil, fmt.Errorf("github: decode latest release for %s: %w", def.Repo, err)
			}
			if rel.TagName != "" {
				tag := rel.TagName
				detail.release = &tag
			}
		case http.StatusNotFound:
			detail.release = nil
		default:
			return nil, fmt.Errorf("github: latest release for %s status %d", def.Repo, releaseResp.status)
		}

		detail.exists = true
		details[def.Slug] = detail
	}
	return details, nil
}

func normalizeSnapshot(username string, profile rawUser, repos []rawRepo, details map[string]featuredDetail, fetchedAt time.Time) Snapshot {
	snap := EmptySnapshot(username)
	snap.FetchedAt = &fetchedAt
	snap.Profile = Profile{
		PublicRepos:    profile.PublicRepos,
		Followers:      profile.Followers,
		AccountCreated: formatTime(profile.CreatedAt),
	}

	var lastPush time.Time
	byName := make(map[string]rawRepo, len(repos))
	for _, r := range repos {
		byName[r.Name] = r
		if r.PushedAt.After(lastPush) {
			lastPush = r.PushedAt
		}
	}
	if !lastPush.IsZero() {
		snap.LastPush = formatTime(lastPush)
		snap.LastPushLabel = formatDate(lastPush)
	}
	snap.Languages = languageHistogram(repos)

	for _, def := range featuredDefs {
		detail := details[def.Slug]
		item := Featured{
			Slug:      def.Slug,
			Repo:      def.Repo,
			URL:       fmt.Sprintf("https://github.com/%s/%s", username, def.Repo),
			Exists:    detail.exists,
			Languages: []Language{},
		}
		if detail.exists {
			meta, ok := byName[def.Repo]
			if !ok || meta.Archived {
				item.Exists = false
			} else {
				item.Stars = meta.StargazersCount
				item.Forks = meta.ForksCount
				item.CreatedAt = formatTime(meta.CreatedAt)
				item.PushedAt = formatTime(meta.PushedAt)
				item.PushedLabel = formatDate(meta.PushedAt)
				item.Commits = detail.commits
				item.LatestRelease = detail.release
				item.Languages, item.LanguageSummary = groupLanguages(detail.languages)
			}
		}
		snap.Featured = append(snap.Featured, item)
		snap.FeaturedBySlug[def.Slug] = item
	}

	snap.Recent = buildRecent(username, repos, fetchedAt)
	return snap
}

func languageHistogram(repos []rawRepo) []LanguageCount {
	counts := map[string]int{}
	for _, r := range repos {
		if r.Fork || r.Archived || r.Language == "" {
			continue
		}
		counts[r.Language]++
	}
	out := make([]LanguageCount, 0, len(counts))
	for name, count := range counts {
		out = append(out, LanguageCount{Name: name, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > 8 {
		out = out[:8]
	}
	return out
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

func buildRecent(username string, repos []rawRepo, fetchedAt time.Time) []RecentRepo {
	excluded := map[string]bool{
		strings.ToLower(username): true,
		"personal-web-go":         true,
	}
	for _, def := range featuredDefs {
		excluded[strings.ToLower(def.Repo)] = true
	}

	type scored struct {
		item   RecentRepo
		pushed time.Time
	}
	candidates := make([]scored, 0, len(repos))
	for _, r := range repos {
		if r.Fork || r.Archived {
			continue
		}
		if excluded[strings.ToLower(r.Name)] {
			continue
		}
		desc := strings.TrimSpace(r.Description)
		descRunes := utf8.RuneCountInString(desc)
		if descRunes < minDescriptionRune {
			continue
		}

		ageDays := fetchedAt.Sub(r.PushedAt).Hours() / 24
		if ageDays < 0 {
			ageDays = 0
		}
		recency := 55 * math.Max(0, 1-ageDays/180)
		clarity := 20 * math.Min(float64(descRunes), 120) / 120
		score := recency + clarity
		hasHomepage := strings.TrimSpace(r.Homepage) != ""
		if hasHomepage {
			score += 8
		}
		hasLicense := r.License != nil && r.License.SPDXID != "" && !strings.EqualFold(r.License.SPDXID, "NOASSERTION")
		if hasLicense {
			score += 7
		}
		stars := r.StargazersCount
		if stars < 0 {
			stars = 0
		}
		score += math.Min(float64(stars), 5) * 2
		score = math.Round(score*10) / 10

		candidates = append(candidates, scored{
			item: RecentRepo{
				Name:        r.Name,
				Description: desc,
				Language:    r.Language,
				Stars:       r.StargazersCount,
				Forks:       r.ForksCount,
				PushedAt:    formatTime(r.PushedAt),
				CreatedAt:   formatTime(r.CreatedAt),
				HasHomepage: hasHomepage,
				HasLicense:  hasLicense,
				Score:       score,
				URL:         fmt.Sprintf("https://github.com/%s/%s", username, r.Name),
			},
			pushed: r.PushedAt,
		})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.item.Score != b.item.Score {
			return a.item.Score > b.item.Score
		}
		if !a.pushed.Equal(b.pushed) {
			return a.pushed.After(b.pushed)
		}
		return a.item.Name < b.item.Name
	})
	if len(candidates) > maxRecent {
		candidates = candidates[:maxRecent]
	}
	out := make([]RecentRepo, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.item)
	}
	return out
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
