package github

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

var fixtureNow = time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)

func mkRepo(name, desc, lang string, stars, forks int, pushed time.Time, mutate func(map[string]any)) map[string]any {
	m := map[string]any{
		"name":             name,
		"description":      nil,
		"language":         nil,
		"stargazers_count": stars,
		"forks_count":      forks,
		"created_at":       pushed.AddDate(0, 0, -30).Format(time.RFC3339),
		"pushed_at":        pushed.UTC().Format(time.RFC3339),
		"homepage":         "",
		"archived":         false,
		"fork":             false,
		"topics":           []string{},
		"license":          nil,
	}
	if desc != "" {
		m["description"] = desc
	}
	if lang != "" {
		m["language"] = lang
	}
	if mutate != nil {
		mutate(m)
	}
	return m
}

func standardRepos() []map[string]any {
	names := []string{
		"kevelry", "artex-lab-setup", "shirudo-poc", "relay-nest", "boxbox-replay",
		"pilar-kit", "buktirilis", "agentscope", "go-cleanarch-api-template", "t3-workflow",
		"t3-brain", "cilik", "sahabat", "notes-sync", "inkwell",
		"paper-trail", "local-first", "edge-proxy", "queue-runner", "trace-lens",
		"log-lens", "cost-lens", "schema-sync", "flag-flip", "cron-watch",
		"secret-scan", "dns-guard", "cert-watch", "backup-box", "mail-pipe",
		"signal-box", "chart-kit", "table-kit", "form-kit", "pdf-kit",
	}
	langs := []string{"Go", "TypeScript", "Python", "Shell"}
	repos := make([]map[string]any, 0, len(names)+6)
	for i, name := range names {
		stars, forks := 0, 0
		lang := langs[i%len(langs)]
		var pushed time.Time
		switch {
		case i == 0:
			stars, forks, lang = 6, 2, "TypeScript"
			pushed = fixtureNow
		case i >= 1 && i <= 5:
			pushed = fixtureNow.AddDate(0, 0, -2*i)
		default:
			stars = 1
			monthOffset := ((i - 6) % 11) + 1
			dayOffset := i % 8
			pushed = fixtureNow.AddDate(0, -monthOffset, -dayOffset)
		}
		desc := fmt.Sprintf("Qualifying public repository %02d with a clear and useful description.", i)
		repo := mkRepo(name, desc, lang, stars, forks, pushed, nil)
		if i == 0 {
			repo["description"] = strings.Repeat("CVE intelligence with replayable snapshots. ", 4)
			repo["homepage"] = "https://kevelry.example"
			repo["license"] = map[string]any{"spdx_id": "MIT"}
		}
		repos = append(repos, repo)
	}

	repos = append(repos,
		mkRepo("momokii", "Profile README for momokii with current focus and links.", "Python", 0, 0, fixtureNow, nil),
		mkRepo("personal-web-go", "Personal portfolio website served at kelanach.xyz.", "Go", 0, 0, fixtureNow.Add(-time.Hour), nil),
		mkRepo("fork-example", "Forked repository that must not appear in the selected work.", "Go", 9, 9, fixtureNow, func(m map[string]any) { m["fork"] = true }),
		mkRepo("archived-example", "Archived repository that must not appear in the selected work.", "Go", 9, 9, fixtureNow, func(m map[string]any) { m["archived"] = true }),
		mkRepo("shortdesc", "x", "Go", 0, 0, fixtureNow, nil),
		mkRepo("nodesc", "", "", 0, 0, fixtureNow, nil),
	)
	return repos
}

type fixtureState struct {
	mu                 sync.Mutex
	hits               int
	paths              []string
	headers            []http.Header
	active             int
	maxActive          int
	profileETag        bool
	profile304         int
	failStatus         int
	rateReset          string
	missingLangRepo    string
	conflictCommitRepo string
	reposPages         map[string]any
	reposLink          string
}

func newFixture(t *testing.T, state *fixtureState) *httptest.Server {
	t.Helper()
	if state == nil {
		state = &fixtureState{}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.hits++
		state.paths = append(state.paths, r.URL.RequestURI())
		state.headers = append(state.headers, r.Header.Clone())
		state.active++
		if state.active > state.maxActive {
			state.maxActive = state.active
		}
		state.mu.Unlock()
		defer func() {
			state.mu.Lock()
			state.active--
			state.mu.Unlock()
		}()
		state.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *fixtureState) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	failStatus := s.failStatus
	rateReset := s.rateReset
	s.mu.Unlock()

	if failStatus != 0 {
		if failStatus == http.StatusForbidden || failStatus == http.StatusTooManyRequests {
			if rateReset != "" {
				w.Header().Set("X-RateLimit-Reset", rateReset)
			}
			w.WriteHeader(failStatus)
			return
		}
		http.Error(w, "upstream boom", failStatus)
		return
	}

	switch r.URL.Path {
	case "/users/momokii":
		s.mu.Lock()
		etagEnabled := s.profileETag
		s.mu.Unlock()
		if etagEnabled {
			if r.Header.Get("If-None-Match") == `"profile-v1"` {
				s.mu.Lock()
				s.profile304++
				s.mu.Unlock()
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"profile-v1"`)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"login":        "momokii",
			"public_repos": 78,
			"followers":    5,
			"created_at":   "2021-01-25T08:50:19Z",
		})
		return
	case "/users/momokii/repos":
		s.mu.Lock()
		pages := s.reposPages
		linkOverride := s.reposLink
		s.mu.Unlock()
		if pages == nil {
			writeJSON(w, http.StatusOK, standardRepos())
			return
		}
		page := r.URL.Query().Get("page")
		if page == "" {
			page = "1"
		}
		payload, ok := pages[page]
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		var pageNum int
		fmt.Sscanf(page, "%d", &pageNum)
		if linkOverride != "" {
			w.Header().Set("Link", linkOverride)
		} else if _, hasNext := pages[fmt.Sprintf("%d", pageNum+1)]; hasNext {
			w.Header().Set("Link", fmt.Sprintf("<http://%s/users/momokii/repos?per_page=100&page=%d>; rel=\"next\"", r.Host, pageNum+1))
		}
		writeJSON(w, http.StatusOK, payload)
		return
	}

	if strings.HasPrefix(r.URL.Path, "/repos/momokii/") {
		rest := strings.TrimPrefix(r.URL.Path, "/repos/momokii/")
		parts := strings.Split(rest, "/")
		if len(parts) >= 2 {
			repo := parts[0]
			switch {
			case len(parts) == 2 && parts[1] == "languages":
				s.mu.Lock()
				missing := s.missingLangRepo
				s.mu.Unlock()
				if repo == missing {
					writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
					return
				}
				if repo == "kevelry" {
					writeJSON(w, http.StatusOK, map[string]int64{"TypeScript": 70, "Go": 20, "Shell": 10})
					return
				}
				writeJSON(w, http.StatusOK, map[string]int64{"Go": 100})
				return
			case len(parts) == 2 && parts[1] == "commits":
				s.mu.Lock()
				conflict := s.conflictCommitRepo
				s.mu.Unlock()
				if repo == conflict {
					writeJSON(w, http.StatusConflict, map[string]string{"message": "Git Repository is empty."})
					return
				}
				count := 10
				if repo == "kevelry" {
					count = 112
				}
				w.Header().Set("Link", fmt.Sprintf("<http://%s/repos/momokii/%s/commits?per_page=1&page=%d>; rel=\"last\"", r.Host, repo, count))
				writeJSON(w, http.StatusOK, []map[string]string{{"sha": "abc"}})
				return
			case len(parts) == 3 && parts[1] == "releases" && parts[2] == "latest":
				if repo == "kevelry" {
					writeJSON(w, http.StatusOK, map[string]string{"tag_name": "v1.4.0"})
					return
				}
				writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
				return
			}
		}
	}

	writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
}

func newTestClient(baseURL, token string) *Client {
	return NewClient(Config{
		Username: "momokii",
		Token:    token,
		BaseURL:  baseURL,
		TTL:      time.Minute,
		Timeout:  2 * time.Second,
	})
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met before deadline")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func refreshDone(c *Client) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.refreshing
}

func findSelected(t *testing.T, snap Snapshot, name string) SelectedRepo {
	t.Helper()
	for _, s := range snap.Selected {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("selected repo %q not found", name)
	return SelectedRepo{}
}

func selectedNames(selected []SelectedRepo) []string {
	out := make([]string, 0, len(selected))
	for _, s := range selected {
		out = append(out, s.Name)
	}
	return out
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func TestNewClientDefaultsAndAdaptiveTTL(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		wantUser  string
		wantBase  string
		wantTTL   time.Duration
		wantToken string
	}{
		{"defaults without token", Config{}, DefaultUsername, DefaultBaseURL, DefaultNoTokenTTL, ""},
		{"token enables shorter TTL", Config{Token: " tok "}, DefaultUsername, DefaultBaseURL, DefaultTokenTTL, "tok"},
		{"explicit ttl wins", Config{Token: "tok", TTL: 5 * time.Minute}, DefaultUsername, DefaultBaseURL, 5 * time.Minute, "tok"},
		{"custom identity and base", Config{Username: " octocat ", BaseURL: "https://example.test/", Token: "t", TTL: time.Minute}, "octocat", "https://example.test", time.Minute, "t"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient(tc.cfg)
			if c.username != tc.wantUser {
				t.Errorf("username = %q, want %q", c.username, tc.wantUser)
			}
			if c.baseURL != tc.wantBase {
				t.Errorf("baseURL = %q, want %q", c.baseURL, tc.wantBase)
			}
			if c.ttl != tc.wantTTL {
				t.Errorf("ttl = %s, want %s", c.ttl, tc.wantTTL)
			}
			if c.token != tc.wantToken {
				t.Errorf("token mismatch: got %q", c.token)
			}
			if c.httpClient.Timeout <= 0 {
				t.Error("http timeout should be positive")
			}
		})
	}
	if c := NewClient(Config{Timeout: 3 * time.Second}); c.httpClient.Timeout != 3*time.Second {
		t.Errorf("custom timeout not applied: %s", c.httpClient.Timeout)
	}
}

func TestFetchSnapshotNormalizesOverviewAndSelected(t *testing.T) {
	state := &fixtureState{}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	c.now = func() time.Time { return fixtureNow }

	snap, err := c.fetch()
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}

	if snap.Username != "momokii" {
		t.Errorf("username = %q", snap.Username)
	}
	if snap.FetchedAt == nil || !snap.FetchedAt.Equal(fixtureNow) {
		t.Errorf("fetched_at = %v, want %v", snap.FetchedAt, fixtureNow)
	}
	if snap.Profile.PublicRepos != 78 || snap.Profile.Followers != 5 || snap.Profile.AccountCreated != "2021-01-25T08:50:19Z" {
		t.Errorf("profile = %+v", snap.Profile)
	}
	if snap.LastPush != fixtureNow.Format(time.RFC3339) || snap.LastPushLabel != "16 Dec 2026" {
		t.Errorf("last push = %q / %q", snap.LastPush, snap.LastPushLabel)
	}

	// Overview is derived from all non-fork, non-archived public repos.
	ov := snap.Overview
	if ov.TotalStars != 35 || ov.TotalForks != 2 {
		t.Errorf("overview stars/forks = %d/%d, want 35/2", ov.TotalStars, ov.TotalForks)
	}
	if ov.ActiveLast12Months != 39 || ov.LanguagesUsed != 4 {
		t.Errorf("overview active/languages = %d/%d, want 39/4", ov.ActiveLast12Months, ov.LanguagesUsed)
	}
	if len(ov.TopLanguages) != 4 {
		t.Fatalf("top languages len = %d, want 4: %+v", len(ov.TopLanguages), ov.TopLanguages)
	}
	wantLangs := []struct {
		name  string
		count int
		bar   float64
	}{
		{"Go", 10, 100},
		{"Python", 10, 100},
		{"TypeScript", 10, 100},
		{"Shell", 8, 80},
	}
	for i, want := range wantLangs {
		got := ov.TopLanguages[i]
		if got.Name != want.name || got.Count != want.count || math.Abs(got.BarPercent-want.bar) > 1e-9 {
			t.Errorf("top language[%d] = %+v, want %+v", i, got, want)
		}
	}
	if math.Abs(ov.TopLanguages[0].Share-10.0/38.0*100) > 1e-6 {
		t.Errorf("Go share = %v, want %v", ov.TopLanguages[0].Share, 10.0/38.0*100)
	}
	if len(ov.TopLanguages[0].Repos) != 10 || !containsString(ov.TopLanguages[0].Repos, "personal-web-go") || !containsString(ov.TopLanguages[0].Repos, "shortdesc") || containsString(ov.TopLanguages[0].Repos, "fork-example") {
		t.Errorf("Go repos = %v", ov.TopLanguages[0].Repos)
	}
	if !strings.Contains(ov.LanguageSummary, "Go 10") {
		t.Errorf("language summary = %q", ov.LanguageSummary)
	}
	if len(ov.PushedByMonth) != 12 {
		t.Fatalf("pushed_by_month len = %d, want 12", len(ov.PushedByMonth))
	}
	if ov.PushedByMonth[0].Month != "2026-01" || ov.PushedByMonth[0].Label != "Jan" {
		t.Errorf("first month = %+v", ov.PushedByMonth[0])
	}
	lastMonth := ov.PushedByMonth[11]
	if lastMonth.Month != "2026-12" || lastMonth.Label != "Dec" || lastMonth.FullLabel != "Dec 2026" {
		t.Errorf("last month labels = %+v", lastMonth)
	}
	if lastMonth.Count != 10 || !lastMonth.Peak || math.Abs(lastMonth.Percent-100) > 1e-9 || math.Abs(lastMonth.Y) > 1e-9 {
		t.Errorf("last month = %+v, want Dec count 10 peak 100/0", lastMonth)
	}
	if len(lastMonth.Repos) != 10 || !containsString(lastMonth.Repos, "kevelry") || !containsString(lastMonth.Repos, "momokii") || containsString(lastMonth.Repos, "fork-example") || containsString(lastMonth.Repos, "archived-example") {
		t.Errorf("Dec repos = %v", lastMonth.Repos)
	}
	totalPushed := 0
	for _, m := range ov.PushedByMonth {
		totalPushed += m.Count
		if math.Abs(m.Y+m.Percent-100) > 1e-6 && m.Count != 0 {
			t.Errorf("month %s y+percent = %v", m.Month, m.Y+m.Percent)
		}
	}
	if totalPushed != 39 {
		t.Errorf("pushed_by_month total = %d, want 39", totalPushed)
	}
	if !strings.Contains(ov.PulseSummary, "Dec 2026: 10") {
		t.Errorf("pulse summary = %q", ov.PulseSummary)
	}

	// Selected work: top 6 dynamic repos, details fetched only for them.
	if len(snap.Selected) != 6 {
		t.Fatalf("selected len = %d, want 6", len(snap.Selected))
	}
	wantNames := []string{"kevelry", "artex-lab-setup", "shirudo-poc", "relay-nest", "boxbox-replay", "pilar-kit"}
	if got := strings.Join(selectedNames(snap.Selected), ","); got != strings.Join(wantNames, ",") {
		t.Fatalf("selected order = %v, want %v", selectedNames(snap.Selected), wantNames)
	}
	for i, s := range snap.Selected {
		if s.Rank != i+1 {
			t.Errorf("selected[%d].Rank = %d, want %d", i, s.Rank, i+1)
		}
		if s.Score <= 0 || s.Score > 100 {
			t.Errorf("selected[%d].Score = %v", i, s.Score)
		}
		if s.URL != "https://github.com/momokii/"+s.Name {
			t.Errorf("selected[%d].URL = %q", i, s.URL)
		}
		if s.Commits <= 0 || s.PushedAt == "" || s.CreatedAt == "" || s.PushedLabel == "" || s.CreatedLabel == "" {
			t.Errorf("selected[%d] missing live fields: %+v", i, s)
		}
	}
	for _, excluded := range []string{"momokii", "personal-web-go", "fork-example", "archived-example", "shortdesc", "nodesc"} {
		for _, s := range snap.Selected {
			if s.Name == excluded {
				t.Errorf("selected contains ineligible repo %q", excluded)
			}
		}
	}

	kev := snap.Selected[0]
	if kev.Name != "kevelry" || kev.Score != 100.0 {
		t.Errorf("kevelry identity/score = %+v", kev)
	}
	if kev.Language != "TypeScript" || kev.Stars != 6 || kev.Forks != 2 || kev.License != "MIT" || kev.Homepage != "https://kevelry.example" {
		t.Errorf("kevelry properties = %+v", kev)
	}
	if kev.Description != strings.TrimSpace(strings.Repeat("CVE intelligence with replayable snapshots. ", 4)) {
		t.Errorf("kevelry description = %q", kev.Description)
	}
	wantParts := ScoreParts{Recency: 55, Description: 20, Homepage: 8, License: 7, Stars: 10}
	if kev.ScoreParts != wantParts {
		t.Errorf("kevelry score parts = %+v, want %+v", kev.ScoreParts, wantParts)
	}
	if kev.Commits != 112 || kev.PushedAt != fixtureNow.Format(time.RFC3339) || kev.PushedLabel != "16 Dec 2026" || kev.CreatedLabel != "16 Nov 2026" {
		t.Errorf("kevelry dates/commits = %+v", kev)
	}
	if kev.LatestRelease == nil || *kev.LatestRelease != "v1.4.0" {
		t.Errorf("kevelry release = %v, want v1.4.0", kev.LatestRelease)
	}
	if len(kev.Languages) != 3 {
		t.Fatalf("kevelry languages = %+v", kev.Languages)
	}
	wantKevLangs := []struct {
		name string
		pct  float64
		at   float64
	}{
		{"TypeScript", 70, 0},
		{"Go", 20, 70},
		{"Shell", 10, 90},
	}
	for i, want := range wantKevLangs {
		got := kev.Languages[i]
		if got.Name != want.name || math.Abs(got.Percent-want.pct) > 1e-9 || math.Abs(got.Start-want.at) > 1e-9 {
			t.Errorf("kevelry language[%d] = %+v, want %+v", i, got, want)
		}
	}
	if kev.LanguageSummary != "TypeScript 70%, Go 20%, Shell 10%" {
		t.Errorf("kevelry language summary = %q", kev.LanguageSummary)
	}

	artex := snap.Selected[1]
	if artex.Commits != 10 || artex.LatestRelease != nil || artex.Homepage != "" || artex.License != "" || len(artex.Languages) != 1 || artex.Languages[0].Name != "Go" {
		t.Errorf("artex properties = %+v", artex)
	}

	state.mu.Lock()
	hits := state.hits
	state.mu.Unlock()
	if hits != 20 {
		t.Fatalf("hits = %d, want profile + repos + 6 selected x 3 details = 20", hits)
	}
}

func TestFetchRequestHeadersAndSerialRequests(t *testing.T) {
	for _, tc := range []struct {
		name     string
		token    string
		wantAuth string
	}{
		{"with token", "ghp_test_secret", "Bearer ghp_test_secret"},
		{"without token", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &fixtureState{}
			srv := newFixture(t, state)
			c := newTestClient(srv.URL, tc.token)
			c.now = func() time.Time { return fixtureNow }

			if _, err := c.fetch(); err != nil {
				t.Fatalf("fetch: %v", err)
			}

			state.mu.Lock()
			hits := state.hits
			maxActive := state.maxActive
			headers := state.headers
			paths := state.paths
			state.mu.Unlock()

			if hits != 20 {
				t.Fatalf("hits = %d, want 20 requests", hits)
			}
			if maxActive != 1 {
				t.Fatalf("max concurrent requests = %d, want serial requests", maxActive)
			}
			if len(paths) < 2 || paths[0] != "/users/momokii" || !strings.HasPrefix(paths[1], "/users/momokii/repos?") {
				t.Fatalf("unexpected path order: %v", paths[:2])
			}
			for i, h := range headers {
				if got := h.Get("Accept"); got != "application/vnd.github+json" {
					t.Errorf("request %d Accept = %q", i, got)
				}
				if got := h.Get("X-GitHub-Api-Version"); got != "2022-11-28" {
					t.Errorf("request %d api version = %q", i, got)
				}
				if got := h.Get("User-Agent"); got != "kelanach-web/1.0" {
					t.Errorf("request %d User-Agent = %q", i, got)
				}
				if got := h.Get("Authorization"); got != tc.wantAuth {
					t.Errorf("request %d Authorization = %q, want %q", i, got, tc.wantAuth)
				}
			}
		})
	}
}

func TestFetchConditionalRequestsReuseCachedBodies(t *testing.T) {
	state := &fixtureState{profileETag: true}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	c.now = func() time.Time { return fixtureNow }

	first, err := c.fetch()
	if err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	second, err := c.fetch()
	if err != nil {
		t.Fatalf("second fetch: %v", err)
	}

	state.mu.Lock()
	profile304 := state.profile304
	hits := state.hits
	headers := append([]http.Header(nil), state.headers...)
	state.mu.Unlock()

	if profile304 != 1 {
		t.Fatalf("profile 304 count = %d, want 1", profile304)
	}
	if hits != 40 {
		t.Fatalf("total hits = %d, want 40", hits)
	}
	if second.Profile.PublicRepos != first.Profile.PublicRepos || second.Profile.AccountCreated != first.Profile.AccountCreated {
		t.Errorf("304 did not reuse raw profile body: first=%+v second=%+v", first.Profile, second.Profile)
	}
	if len(headers) != 40 {
		t.Fatalf("captured headers = %d", len(headers))
	}
	if got := headers[0].Get("If-None-Match"); got != "" {
		t.Errorf("first wave should not send If-None-Match, got %q", got)
	}
	secondWaveFirst := headers[20]
	if got := secondWaveFirst.Get("If-None-Match"); got != `"profile-v1"` {
		t.Errorf("second wave If-None-Match = %q", got)
	}
	if got := secondWaveFirst.Get("Authorization"); got != "Bearer tok" {
		t.Errorf("conditional request must stay authorized, got %q", got)
	}
}

func TestFetchPaginationFollowsNextLink(t *testing.T) {
	pageOne := mkRepo("page-one", "Qualifying repository from the first page.", "Go", 1, 0, fixtureNow, nil)
	pageTwo := mkRepo("page-two", "Qualifying repository from the second page.", "Python", 0, 0, fixtureNow.AddDate(0, 0, -1), nil)
	state := &fixtureState{
		reposPages: map[string]any{
			"1": []map[string]any{pageOne},
			"2": []map[string]any{pageTwo},
		},
	}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	c.now = func() time.Time { return fixtureNow }

	snap, err := c.fetch()
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}

	state.mu.Lock()
	hits := state.hits
	paths := append([]string(nil), state.paths...)
	state.mu.Unlock()

	if hits != 9 {
		t.Fatalf("hits = %d, want profile + 2 repo pages + 2 selected x 3 details = 9", hits)
	}
	if len(paths) < 3 || !strings.Contains(paths[2], "page=2") {
		t.Fatalf("unexpected paths: %v", paths)
	}
	if got := strings.Join(selectedNames(snap.Selected), ","); got != "page-one,page-two" {
		t.Fatalf("selected repos across pages = %s", got)
	}
	if len(snap.Overview.PushedByMonth) != 12 || snap.Overview.ActiveLast12Months != 2 {
		t.Errorf("overview in paginated fixture = %+v", snap.Overview)
	}
}

func TestFetchPaginationRejectsCrossOriginLink(t *testing.T) {
	pageOne := mkRepo("page-one", "Qualifying repository from the first page.", "Go", 1, 0, fixtureNow, nil)
	state := &fixtureState{
		reposPages: map[string]any{"1": []map[string]any{pageOne}},
		reposLink:  `<https://evil.example/users/momokii/repos?page=2>; rel="next"`,
	}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	c.now = func() time.Time { return fixtureNow }

	_, err := c.fetch()
	if err == nil {
		t.Fatal("expected cross-origin pagination link to be rejected")
	}
	if !strings.Contains(err.Error(), "origin mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
	state.mu.Lock()
	hits := state.hits
	paths := append([]string(nil), state.paths...)
	state.mu.Unlock()
	if hits != 2 || len(paths) != 2 {
		t.Fatalf("cross-origin link should stop after profile + repos, hits=%d paths=%v", hits, paths)
	}
}

func TestFetchHandlesMissingDetailsGracefully(t *testing.T) {
	state := &fixtureState{missingLangRepo: "kevelry", conflictCommitRepo: "pilar-kit"}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	c.now = func() time.Time { return fixtureNow }

	snap, err := c.fetch()
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	kev := findSelected(t, snap, "kevelry")
	if len(kev.Languages) != 0 || kev.LanguageSummary != "" {
		t.Errorf("missing languages should yield empty languages: %+v", kev.Languages)
	}
	if kev.Commits != 112 || kev.LatestRelease == nil || *kev.LatestRelease != "v1.4.0" {
		t.Errorf("kevelry should still keep commits/release: %+v", kev)
	}
	pilar := findSelected(t, snap, "pilar-kit")
	if pilar.Commits != 0 || pilar.LatestRelease != nil {
		t.Errorf("conflict commits should yield commits=0: %+v", pilar)
	}
	state.mu.Lock()
	hits := state.hits
	state.mu.Unlock()
	if hits != 20 {
		t.Errorf("hits = %d, want 20 (details still attempted for selected repos)", hits)
	}
}

func TestFetchErrorDoesNotLeakToken(t *testing.T) {
	state := &fixtureState{failStatus: http.StatusInternalServerError}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "ghp_secret_token_value")
	c.now = func() time.Time { return fixtureNow }

	_, err := c.fetch()
	if err == nil {
		t.Fatal("expected fetch error")
	}
	if strings.Contains(err.Error(), "ghp_secret_token_value") {
		t.Fatalf("error leaked token: %v", err)
	}
	state.mu.Lock()
	hits := state.hits
	state.mu.Unlock()
	if hits != 1 {
		t.Fatalf("fetch should abort on first error, hits=%d", hits)
	}
}

func TestRefreshCachesWithinTTLAndCoalesces(t *testing.T) {
	state := &fixtureState{}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	now := fixtureNow
	c.now = func() time.Time { return now }
	c.ttl = time.Hour

	for i := 0; i < 5; i++ {
		c.Refresh()
	}
	waitFor(t, func() bool {
		_, ok := c.Cached()
		return ok && refreshDone(c)
	})

	state.mu.Lock()
	hits := state.hits
	state.mu.Unlock()
	if hits != 20 {
		t.Fatalf("hits after coalesced refresh = %d, want 20", hits)
	}
	first, ok := c.Cached()
	if !ok || first.FetchedAt == nil || !first.FetchedAt.Equal(fixtureNow) {
		t.Fatalf("cached snapshot = %+v, ok=%v", first.FetchedAt, ok)
	}

	c.Refresh()
	time.Sleep(40 * time.Millisecond)
	state.mu.Lock()
	hits = state.hits
	state.mu.Unlock()
	if hits != 20 {
		t.Fatalf("refresh inside TTL fetched again: %d", hits)
	}

	now = now.Add(2 * time.Hour)
	if _, ok := c.Cached(); !ok {
		t.Fatal("stale cache should still be readable")
	}
	c.Refresh()
	waitFor(t, func() bool {
		_, ok := c.Cached()
		if !ok || !refreshDone(c) {
			return false
		}
		state.mu.Lock()
		defer state.mu.Unlock()
		return state.hits == 40
	})
	second, _ := c.Cached()
	if second.FetchedAt == nil || !second.FetchedAt.Equal(now) {
		t.Errorf("refreshed fetched_at = %v, want %v", second.FetchedAt, now)
	}
}

func TestRefreshRateLimitHonorsResetAndServesStale(t *testing.T) {
	state := &fixtureState{}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	now := fixtureNow
	c.now = func() time.Time { return now }

	c.Refresh()
	waitFor(t, func() bool {
		_, ok := c.Cached()
		return ok && refreshDone(c)
	})
	first, _ := c.Cached()

	resetAt := now.Add(10 * time.Minute)
	state.mu.Lock()
	state.failStatus = http.StatusForbidden
	state.rateReset = fmt.Sprintf("%d", resetAt.Unix())
	state.mu.Unlock()
	now = now.Add(2 * time.Minute)

	c.Refresh()
	waitFor(t, func() bool {
		state.mu.Lock()
		hits := state.hits
		state.mu.Unlock()
		return hits == 21 && refreshDone(c)
	})

	stale, ok := c.Cached()
	if !ok || stale.FetchedAt == nil || !stale.FetchedAt.Equal(*first.FetchedAt) {
		t.Fatalf("stale snapshot lost after rate limit: %+v", stale.FetchedAt)
	}

	for i := 0; i < 3; i++ {
		c.Refresh()
	}
	time.Sleep(60 * time.Millisecond)
	state.mu.Lock()
	hitsBefore := state.hits
	state.mu.Unlock()
	if hitsBefore != 21 {
		t.Fatalf("refresh retried during rate limit window: hits=%d", hitsBefore)
	}

	now = resetAt.Add(time.Second)
	state.mu.Lock()
	state.failStatus = 0
	state.rateReset = ""
	state.mu.Unlock()
	c.Refresh()
	waitFor(t, func() bool {
		state.mu.Lock()
		hits := state.hits
		state.mu.Unlock()
		if hits != 41 || !refreshDone(c) {
			return false
		}
		snap, ok := c.Cached()
		return ok && snap.FetchedAt != nil && snap.FetchedAt.Equal(now)
	})
}

func TestRefreshBacksOffAfterGenericFailure(t *testing.T) {
	state := &fixtureState{failStatus: http.StatusInternalServerError}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	now := fixtureNow
	c.now = func() time.Time { return now }

	c.Refresh()
	waitFor(t, func() bool {
		state.mu.Lock()
		hits := state.hits
		state.mu.Unlock()
		return hits == 1 && refreshDone(c)
	})

	now = now.Add(30 * time.Second)
	for i := 0; i < 3; i++ {
		c.Refresh()
	}
	time.Sleep(50 * time.Millisecond)
	state.mu.Lock()
	hits := state.hits
	state.mu.Unlock()
	if hits != 1 {
		t.Fatalf("refresh retried during generic failure backoff: hits=%d", hits)
	}

	now = now.Add(2 * time.Minute)
	state.mu.Lock()
	state.failStatus = 0
	state.mu.Unlock()
	c.Refresh()
	waitFor(t, func() bool {
		state.mu.Lock()
		hits := state.hits
		state.mu.Unlock()
		if hits != 21 || !refreshDone(c) {
			return false
		}
		_, ok := c.Cached()
		return ok
	})
}

func TestCachedEmptyDecodesColdSnapshot(t *testing.T) {
	c := NewClient(Config{})
	snap, ok := c.Cached()
	if ok {
		t.Fatal("expected no cached snapshot")
	}
	if snap.Username != DefaultUsername || snap.FetchedAt != nil || len(snap.Selected) != 0 {
		t.Fatalf("unexpected cold snapshot: %+v", snap)
	}
	if snap.Overview.PushedByMonth == nil || snap.Overview.TopLanguages == nil {
		t.Fatalf("cold overview slices should be initialized: %+v", snap.Overview)
	}
}

func TestEmptySnapshotJSON(t *testing.T) {
	snap := EmptySnapshot("")
	if snap.Username != DefaultUsername {
		t.Errorf("username = %q, want default", snap.Username)
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for key, want := range map[string]string{
		"username":   `"momokii"`,
		"fetched_at": "null",
		"profile":    "{}",
		"selected":   "[]",
	} {
		if got := strings.TrimSpace(string(fields[key])); got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}
	var overview map[string]json.RawMessage
	if err := json.Unmarshal(fields["overview"], &overview); err != nil {
		t.Fatalf("overview unmarshal: %v", err)
	}
	for _, key := range []string{"pushed_by_month", "top_languages"} {
		if got := strings.TrimSpace(string(overview[key])); got != "[]" {
			t.Errorf("overview.%s = %s, want []", key, got)
		}
	}
	if snap2 := EmptySnapshot("custom"); snap2.Username != "custom" {
		t.Errorf("custom username = %q", snap2.Username)
	}
}

func TestRetryUntil(t *testing.T) {
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		headers map[string]string
		want    time.Time
	}{
		{"retry after seconds", map[string]string{"Retry-After": "120"}, now.Add(120 * time.Second)},
		{"retry after http date", map[string]string{"Retry-After": now.Add(5 * time.Minute).Format(http.TimeFormat)}, now.Add(5 * time.Minute)},
		{"rate limit reset", map[string]string{"X-RateLimit-Reset": fmt.Sprintf("%d", now.Add(10*time.Minute).Unix())}, now.Add(10 * time.Minute)},
		{"past reset ignored", map[string]string{"X-RateLimit-Reset": fmt.Sprintf("%d", now.Add(-time.Minute).Unix())}, time.Time{}},
		{"no headers", map[string]string{}, time.Time{}},
		{"invalid values", map[string]string{"Retry-After": "soon", "X-RateLimit-Reset": "nope"}, time.Time{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := http.Header{}
			for k, v := range tc.headers {
				h.Set(k, v)
			}
			got := retryUntil(h, now)
			if !got.Equal(tc.want) {
				t.Errorf("retryUntil = %v, want %v", got, tc.want)
			}
		})
	}
}
