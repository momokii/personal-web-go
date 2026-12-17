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

var langFixtures = map[string]map[string]int64{
	"highth":       {"Go": 50, "Shell": 30, "JavaScript": 15, "Python": 4, "SQL": 1},
	"zerodrop":     {"Go": 70, "TypeScript": 20, "HTML": 10},
	"go-codecheck": {"Svelte": 60, "Go": 30, "TypeScript": 10},
	"thermavibe":   {"Python": 65, "TypeScript": 25, "Astro": 10},
	"grafa-monit":  {"Shell": 85, "Go Template": 15},
	"go-cli-notes": {"Go": 90, "Shell": 8, "PLpgSQL": 2},
	"go-sso-web":   {"HTML": 55, "Go": 35, "JavaScript": 10},
}

var commitFixtures = map[string]int{
	"highth":       39,
	"zerodrop":     129,
	"go-codecheck": 7,
	"thermavibe":   173,
	"grafa-monit":  47,
	"go-cli-notes": 16,
	"go-sso-web":   13,
}

var releaseFixtures = map[string]string{"go-cli-notes": "v2.0.0"}

func mkRepo(name, desc, lang string, stars int, pushed time.Time, mutate func(map[string]any)) map[string]any {
	m := map[string]any{
		"name":             name,
		"description":      nil,
		"language":         nil,
		"stargazers_count": stars,
		"forks_count":      0,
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
	repos := []map[string]any{
		mkRepo("highth", "Time-series database for IoT telemetry with BRIN indexes.", "Go", 0, time.Date(2026, 4, 23, 14, 56, 59, 0, time.UTC), nil),
		mkRepo("zerodrop", "Zero-knowledge credential delivery terminal with QR burn.", "Go", 0, time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC), nil),
		mkRepo("go-codecheck", "Desktop Semgrep scanner that surfaces vulnerabilities locally.", "Svelte", 1, time.Date(2025, 8, 2, 10, 0, 0, 0, time.UTC), nil),
		mkRepo("thermavibe", "Autonomous AI photobooth with thermal printing and QRIS.", "Python", 0, time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC), nil),
		mkRepo("grafa-monit", "CLI wizard provisioning Docker Compose observability stacks.", "Shell", 0, time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC), nil),
		mkRepo("go-cli-notes", "Go CLI keeping technical notes in sync across servers.", "Go", 0, time.Date(2026, 2, 5, 10, 0, 0, 0, time.UTC), nil),
		mkRepo("go-sso-web", "Central single sign-on dashboard hosting side projects.", "HTML", 0, time.Date(2025, 8, 28, 10, 0, 0, 0, time.UTC), nil),
		mkRepo("momokii", "Profile README for momokii with current focus and links.", "Python", 0, fixtureNow, nil),
		mkRepo("personal-web-go", "Personal portfolio website served at kelanach.xyz.", "Go", 0, fixtureNow.Add(-time.Hour), nil),
		mkRepo("fork-example", "Forked repository that must not appear in the explorer.", "Go", 0, fixtureNow, func(m map[string]any) { m["fork"] = true }),
		mkRepo("archived-example", "Archived repository that must not appear in the explorer.", "Go", 0, fixtureNow, func(m map[string]any) { m["archived"] = true }),
		mkRepo("shortdesc", "x", "Go", 0, fixtureNow, nil),
		mkRepo("nodesc", "", "Go", 0, fixtureNow, func(m map[string]any) { m["language"] = nil }),
	}

	extraNames := []string{
		"kevelry", "artex-lab-setup", "shirudo-poc", "relay-nest", "boxbox-replay",
		"buktirilis", "agentscope", "go-cleanarch-api-template", "t3-workflow", "t3-brain",
		"cilik", "sahabat", "notes-sync", "inkwell", "paper-trail", "local-first",
		"edge-proxy", "queue-runner", "trace-lens", "log-lens", "cost-lens",
		"schema-sync", "flag-flip", "cron-watch", "secret-scan", "dns-guard",
		"cert-watch", "backup-box", "mail-pipe", "signal-box", "chart-kit",
		"table-kit", "form-kit", "pdf-kit", "search-kit",
	}
	languages := []string{"Go", "TypeScript", "Python", "Shell"}
	for i, name := range extraNames {
		if i == 0 {
			repos = append(repos, mkRepo(name, strings.Repeat("CVE intelligence with replayable snapshots. ", 4), "TypeScript", 6, fixtureNow, func(m map[string]any) {
				m["homepage"] = "https://kevelry.example"
				m["license"] = map[string]any{"spdx_id": "MIT"}
			}))
			continue
		}
		repos = append(repos, mkRepo(
			name,
			fmt.Sprintf("Qualifying public repository %02d for the recent index.", i),
			languages[i%len(languages)],
			i%3,
			fixtureNow.AddDate(0, 0, -i),
			nil,
		))
	}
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
	archivedFeatured   string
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
		s.mu.Unlock()
		if pages == nil {
			repos := standardRepos()
			s.mu.Lock()
			archived := s.archivedFeatured
			s.mu.Unlock()
			if archived != "" {
				for _, r := range repos {
					if r["name"] == archived {
						r["archived"] = true
					}
				}
			}
			writeJSON(w, http.StatusOK, repos)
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
		s.mu.Lock()
		linkOverride := s.reposLink
		s.mu.Unlock()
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
				langs, ok := langFixtures[repo]
				if !ok {
					writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
					return
				}
				writeJSON(w, http.StatusOK, langs)
				return
			case len(parts) == 2 && parts[1] == "commits":
				s.mu.Lock()
				conflict := s.conflictCommitRepo
				s.mu.Unlock()
				if repo == conflict {
					writeJSON(w, http.StatusConflict, map[string]string{"message": "Git Repository is empty."})
					return
				}
				count, ok := commitFixtures[repo]
				if !ok {
					writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
					return
				}
				w.Header().Set("Link", fmt.Sprintf("<http://%s/repos/momokii/%s/commits?per_page=1&page=%d>; rel=\"last\"", r.Host, repo, count))
				writeJSON(w, http.StatusOK, []map[string]string{{"sha": "abc"}})
				return
			case len(parts) == 3 && parts[1] == "releases" && parts[2] == "latest":
				tag, ok := releaseFixtures[repo]
				if !ok {
					writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
					return
				}
				writeJSON(w, http.StatusOK, map[string]string{"tag_name": tag})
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

func featuredBySlug(t *testing.T, snap Snapshot, slug string) Featured {
	t.Helper()
	for _, f := range snap.Featured {
		if f.Slug == slug {
			return f
		}
	}
	t.Fatalf("featured slug %q not found in snapshot", slug)
	return Featured{}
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

func TestFetchSnapshotNormalizesData(t *testing.T) {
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

	if len(snap.Featured) != 7 {
		t.Fatalf("featured len = %d, want 7", len(snap.Featured))
	}
	wantSlugs := []string{"higth", "zerodrop", "codecheck", "thermavibe", "grafana", "cli-notes", "sso"}
	for i, slug := range wantSlugs {
		if snap.Featured[i].Slug != slug {
			t.Errorf("featured[%d].Slug = %q, want %q", i, snap.Featured[i].Slug, slug)
		}
		if _, ok := snap.FeaturedBySlug[slug]; !ok {
			t.Errorf("FeaturedBySlug missing %q", slug)
		}
	}

	highth := featuredBySlug(t, snap, "higth")
	if !highth.Exists || highth.Repo != "highth" || highth.URL != "https://github.com/momokii/highth" {
		t.Errorf("highth identity = %+v", highth)
	}
	if highth.Commits != 39 || highth.PushedAt != "2026-04-23T14:56:59Z" || highth.PushedLabel != "23 Apr 2026" {
		t.Errorf("highth meta = %+v", highth)
	}
	if highth.LatestRelease != nil {
		t.Errorf("highth release = %v, want nil", *highth.LatestRelease)
	}
	if len(highth.Languages) != 5 {
		t.Fatalf("highth languages len = %d, want 5: %+v", len(highth.Languages), highth.Languages)
	}
	wantLangs := []struct {
		name    string
		bytes   int64
		percent float64
		start   float64
	}{
		{"Go", 50, 50, 0},
		{"Shell", 30, 30, 50},
		{"JavaScript", 15, 15, 80},
		{"Python", 4, 4, 95},
		{"Other", 1, 1, 99},
	}
	for i, want := range wantLangs {
		got := highth.Languages[i]
		if got.Name != want.name || got.Bytes != want.bytes {
			t.Errorf("language[%d] = %+v, want %+v", i, got, want)
		}
		if math.Abs(got.Percent-want.percent) > 1e-9 || math.Abs(got.Start-want.start) > 1e-9 {
			t.Errorf("language[%d] percent/start = %v/%v, want %v/%v", i, got.Percent, got.Start, want.percent, want.start)
		}
	}
	if highth.LanguageSummary != "Go 50%, Shell 30%, JavaScript 15%, Python 4%, Other 1%" {
		t.Errorf("language summary = %q", highth.LanguageSummary)
	}

	cliNotes := featuredBySlug(t, snap, "cli-notes")
	if cliNotes.LatestRelease == nil || *cliNotes.LatestRelease != "v2.0.0" {
		t.Errorf("cli-notes release = %v, want v2.0.0", cliNotes.LatestRelease)
	}
	if cliNotes.Commits != 16 {
		t.Errorf("cli-notes commits = %d, want 16", cliNotes.Commits)
	}
	zerodrop := featuredBySlug(t, snap, "zerodrop")
	if zerodrop.Commits != 129 || zerodrop.Stars != 0 {
		t.Errorf("zerodrop = %+v", zerodrop)
	}
	codecheck := featuredBySlug(t, snap, "codecheck")
	if codecheck.Stars != 1 || codecheck.Commits != 7 {
		t.Errorf("codecheck = %+v", codecheck)
	}

	if len(snap.Recent) != 30 {
		t.Fatalf("recent len = %d, want capped at 30", len(snap.Recent))
	}
	first := snap.Recent[0]
	if first.Name != "kevelry" || first.Score != 100.0 {
		t.Errorf("recent[0] = %+v, want kevelry score 100", first)
	}
	if first.Language != "TypeScript" || first.Stars != 6 || !first.HasHomepage || !first.HasLicense {
		t.Errorf("recent[0] fields = %+v", first)
	}
	if first.URL != "https://github.com/momokii/kevelry" || first.PushedAt != fixtureNow.Format(time.RFC3339) || first.CreatedAt == "" {
		t.Errorf("recent[0] dates/url = %+v", first)
	}
	if first.Description == "" {
		t.Error("recent[0] description should be preserved")
	}
	for i := 1; i < len(snap.Recent); i++ {
		if snap.Recent[i].Score > snap.Recent[i-1].Score {
			t.Fatalf("recent scores not descending at %d: %v > %v", i, snap.Recent[i].Score, snap.Recent[i-1].Score)
		}
	}
	excluded := map[string]bool{
		"highth": true, "zerodrop": true, "go-codecheck": true, "thermavibe": true,
		"grafa-monit": true, "go-cli-notes": true, "go-sso-web": true,
		"momokii": true, "personal-web-go": true, "fork-example": true,
		"archived-example": true, "shortdesc": true, "nodesc": true,
	}
	for _, r := range snap.Recent {
		if excluded[r.Name] {
			t.Errorf("recent contains excluded repo %q", r.Name)
		}
	}

	if len(snap.Languages) == 0 || len(snap.Languages) > 8 {
		t.Fatalf("language histogram len = %d, want 1..8", len(snap.Languages))
	}
	if snap.Languages[0].Name != "Go" || snap.Languages[0].Count != 13 {
		t.Errorf("language histogram[0] = %+v, want Go 13", snap.Languages[0])
	}
	for i := 1; i < len(snap.Languages); i++ {
		if snap.Languages[i].Count > snap.Languages[i-1].Count {
			t.Errorf("language histogram not sorted desc: %+v", snap.Languages)
		}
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

			if hits != 23 {
				t.Fatalf("hits = %d, want 23 requests for 7 featured + profile + repos", hits)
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
	if hits != 46 {
		t.Fatalf("total hits = %d, want 46", hits)
	}
	if second.Profile.PublicRepos != first.Profile.PublicRepos || second.Profile.AccountCreated != first.Profile.AccountCreated {
		t.Errorf("304 did not reuse raw profile body: first=%+v second=%+v", first.Profile, second.Profile)
	}
	if len(headers) != 46 {
		t.Fatalf("captured headers = %d", len(headers))
	}
	if got := headers[0].Get("If-None-Match"); got != "" {
		t.Errorf("first wave should not send If-None-Match, got %q", got)
	}
	secondWaveFirst := headers[23]
	if got := secondWaveFirst.Get("If-None-Match"); got != `"profile-v1"` {
		t.Errorf("second wave If-None-Match = %q", got)
	}
	if got := secondWaveFirst.Get("Authorization"); got != "Bearer tok" {
		t.Errorf("conditional request must stay authorized, got %q", got)
	}
}

func TestFetchPaginationFollowsNextLink(t *testing.T) {
	pageOne := mkRepo("page-one", "Qualifying repository from the first page.", "Go", 1, fixtureNow, nil)
	pageTwo := mkRepo("page-two", "Qualifying repository from the second page.", "Python", 0, fixtureNow.AddDate(0, 0, -1), nil)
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

	if hits != 3 {
		t.Fatalf("hits = %d, want profile + 2 repo pages = 3 (no detail calls for missing featured repos)", hits)
	}
	if len(paths) != 3 || !strings.Contains(paths[2], "page=2") {
		t.Fatalf("unexpected paths: %v", paths)
	}
	if len(snap.Recent) != 2 || snap.Recent[0].Name != "page-one" || snap.Recent[1].Name != "page-two" {
		t.Fatalf("recent repos across pages = %+v", snap.Recent)
	}
	for _, f := range snap.Featured {
		if f.Exists {
			t.Errorf("featured repo %q should not exist in paginated fixture", f.Repo)
		}
	}
}

func TestFetchHandlesMissingRepoAndEmptyCommits(t *testing.T) {
	state := &fixtureState{missingLangRepo: "go-sso-web", conflictCommitRepo: "go-cli-notes"}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	c.now = func() time.Time { return fixtureNow }

	snap, err := c.fetch()
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	sso := featuredBySlug(t, snap, "sso")
	if sso.Exists {
		t.Errorf("sso should be marked missing when languages returns 404: %+v", sso)
	}
	cliNotes := featuredBySlug(t, snap, "cli-notes")
	if !cliNotes.Exists || cliNotes.Commits != 0 {
		t.Errorf("cli-notes conflict should mean exists=true commits=0: %+v", cliNotes)
	}
	highth := featuredBySlug(t, snap, "higth")
	if !highth.Exists || highth.Commits != 39 {
		t.Errorf("highth = %+v", highth)
	}
	state.mu.Lock()
	paths := append([]string(nil), state.paths...)
	state.mu.Unlock()
	for _, p := range paths {
		if strings.Contains(p, "/go-sso-web/commits") || strings.Contains(p, "/go-sso-web/releases") {
			t.Errorf("missing featured repo should not trigger further detail requests: %s", p)
		}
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
	if hits != 23 {
		t.Fatalf("hits after coalesced refresh = %d, want 23", hits)
	}
	first, ok := c.Cached()
	if !ok || first.FetchedAt == nil || !first.FetchedAt.Equal(fixtureNow) {
		t.Fatalf("cached snapshot = %+v, ok=%v", first.FetchedAt, ok)
	}

	// Inside TTL: Refresh does not hit the network.
	c.Refresh()
	time.Sleep(40 * time.Millisecond)
	state.mu.Lock()
	hits = state.hits
	state.mu.Unlock()
	if hits != 23 {
		t.Fatalf("refresh inside TTL fetched again: %d", hits)
	}

	// Stale cache remains readable, and after TTL Refresh fetches fresh data.
	now = now.Add(2 * time.Minute)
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
		return state.hits == 46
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
		return hits == 24 && refreshDone(c)
	})

	// Cached stale snapshot is still served after the failed refresh.
	stale, ok := c.Cached()
	if !ok || stale.FetchedAt == nil || !stale.FetchedAt.Equal(*first.FetchedAt) {
		t.Fatalf("stale snapshot lost after rate limit: %+v", stale.FetchedAt)
	}

	// Refresh is suppressed until the reset time.
	for i := 0; i < 3; i++ {
		c.Refresh()
	}
	time.Sleep(60 * time.Millisecond)
	state.mu.Lock()
	hitsBefore := state.hits
	state.mu.Unlock()
	if hitsBefore != 24 {
		t.Fatalf("refresh retried during rate limit window: hits=%d", hitsBefore)
	}

	// After reset, a new refresh succeeds.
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
		if hits != 47 || !refreshDone(c) {
			return false
		}
		snap, ok := c.Cached()
		return ok && snap.FetchedAt != nil && snap.FetchedAt.Equal(now)
	})
}

func TestCachedEmptyDecodesColdSnapshot(t *testing.T) {
	c := NewClient(Config{})
	snap, ok := c.Cached()
	if ok {
		t.Fatal("expected no cached snapshot")
	}
	if snap.Username != DefaultUsername || snap.FetchedAt != nil || len(snap.Featured) != 0 || len(snap.Recent) != 0 {
		t.Fatalf("unexpected cold snapshot: %+v", snap)
	}
	if snap.FeaturedBySlug == nil {
		t.Fatal("cold snapshot should have an initialized FeaturedBySlug map")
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
		"featured":   "[]",
		"recent":     "[]",
		"languages":  "[]",
	} {
		if got := strings.TrimSpace(string(fields[key])); got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}
	if _, ok := fields["featured_by_slug"]; ok {
		t.Error("FeaturedBySlug must not be serialized")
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

func TestFetchPaginationRejectsCrossOriginLink(t *testing.T) {
	pageOne := mkRepo("page-one", "Qualifying repository from the first page.", "Go", 1, fixtureNow, nil)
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

	// Inside the generic failure backoff window: no retry.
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

	// After the backoff window: the next Refresh succeeds.
	now = now.Add(2 * time.Minute)
	state.mu.Lock()
	state.failStatus = 0
	state.mu.Unlock()
	c.Refresh()
	waitFor(t, func() bool {
		state.mu.Lock()
		hits := state.hits
		state.mu.Unlock()
		if hits != 24 || !refreshDone(c) {
			return false
		}
		_, ok := c.Cached()
		return ok
	})
}

func TestFetchHidesArchivedFeaturedRepo(t *testing.T) {
	state := &fixtureState{archivedFeatured: "highth"}
	srv := newFixture(t, state)
	c := newTestClient(srv.URL, "tok")
	c.now = func() time.Time { return fixtureNow }

	snap, err := c.fetch()
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	highth := featuredBySlug(t, snap, "higth")
	if highth.Exists {
		t.Fatalf("archived featured repo must not render live details: %+v", highth)
	}
	zerodrop := featuredBySlug(t, snap, "zerodrop")
	if !zerodrop.Exists {
		t.Errorf("non-archived featured repo should still exist: %+v", zerodrop)
	}
	state.mu.Lock()
	paths := append([]string(nil), state.paths...)
	state.mu.Unlock()
	for _, p := range paths {
		if strings.Contains(p, "/highth/languages") || strings.Contains(p, "/highth/commits") || strings.Contains(p, "/highth/releases") {
			t.Errorf("archived featured repo should not trigger detail requests: %s", p)
		}
	}
}
