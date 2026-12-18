package lastfm

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const recentTracksActive = `{"recenttracks":{"track":[
 {"artist":{"#text":"Nujabes"},"album":{"#text":"Modal Soul"},"name":"Feather","url":"https://last.fm/feather","date":{"uts":"1765000000"},"@attr":{"nowplaying":"true"},"image":[{"size":"extralarge","#text":"https://img.example/feather.jpg"}]},
 {"artist":{"#text":"Artist Two"},"name":"Second Track","url":"https://last.fm/second","image":[]}
]}}`

const recentTracksIdle = `{"recenttracks":{"track":[
 {"artist":{"#text":"Nujabes"},"album":{"#text":"Modal Soul"},"name":"Feather","url":"https://last.fm/feather","date":{"uts":"1765000000"},"image":[{"size":"large","#text":"https://img.example/feather.jpg"}]}
]}}`

const topArtistsOK = `{"topartists":{"artist":[
 {"name":"Nujabes","url":"https://last.fm/nujabes","image":[{"size":"large","#text":"https://img.example/nujabes.jpg"}]}
]}}`

const recentTracksEmpty = `{"recenttracks":{"track":[]}}`

// fakeLastfm answers by the method query parameter and counts requests.
func fakeLastfm(t *testing.T, handler func(method string) (int, string), hits *int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		code, body := handler(r.URL.Query().Get("method"))
		w.WriteHeader(code)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestNowPlayingOffWithoutCredentials(t *testing.T) {
	c := New("", "")
	if np := c.NowPlaying(); np.State != StateOff {
		t.Fatalf("state = %q, want off", np.State)
	}
}

func TestNowPlayingActive(t *testing.T) {
	var hits int32
	srv := fakeLastfm(t, func(method string) (int, string) {
		switch method {
		case "user.getrecenttracks":
			return http.StatusOK, recentTracksActive
		case "user.gettopartists":
			return http.StatusOK, topArtistsOK
		default:
			return http.StatusBadRequest, `{}`
		}
	}, &hits)

	c := New("key", "kelanach")
	c.baseURL = srv.URL + "/"
	np := c.NowPlaying()

	if np.State != StateActive {
		t.Fatalf("state = %q, want active", np.State)
	}
	if np.Track != "Feather" || np.Artist != "Nujabes" || np.Album != "Modal Soul" {
		t.Fatalf("unexpected track: %+v", np)
	}
	if np.ImageURL != "https://img.example/feather.jpg" || np.URL != "https://last.fm/feather" || np.Timestamp != 1765000000 {
		t.Fatalf("unexpected metadata: %+v", np)
	}
	if len(np.RecentTracks) != 1 || np.RecentTracks[0].Name != "Second Track" {
		t.Fatalf("unexpected recent tracks: %+v", np.RecentTracks)
	}
	if len(np.TopArtists) != 1 || np.TopArtists[0].Name != "Nujabes" {
		t.Fatalf("unexpected top artists: %+v", np.TopArtists)
	}
	if hits != 2 {
		t.Fatalf("expected 2 upstream calls, got %d", hits)
	}
}

func TestNowPlayingIdle(t *testing.T) {
	var hits int32
	srv := fakeLastfm(t, func(method string) (int, string) {
		if method == "user.getrecenttracks" {
			return http.StatusOK, recentTracksIdle
		}
		return http.StatusOK, topArtistsOK
	}, &hits)

	c := New("key", "kelanach")
	c.baseURL = srv.URL + "/"
	if np := c.NowPlaying(); np.State != StateIdle {
		t.Fatalf("state = %q, want idle", np.State)
	}
}

func TestNowPlayingFallback(t *testing.T) {
	var hits int32
	srv := fakeLastfm(t, func(method string) (int, string) {
		if method == "user.getrecenttracks" {
			return http.StatusOK, recentTracksEmpty
		}
		return http.StatusOK, topArtistsOK
	}, &hits)

	c := New("key", "kelanach")
	c.baseURL = srv.URL + "/"
	np := c.NowPlaying()
	if np.State != StateFallback {
		t.Fatalf("state = %q, want fallback", np.State)
	}
	if np.Artist != "Nujabes" || np.Track != "" {
		t.Fatalf("unexpected fallback payload: %+v", np)
	}
}

func TestNowPlayingOffOnUpstreamFailure(t *testing.T) {
	var hits int32
	srv := fakeLastfm(t, func(method string) (int, string) {
		return http.StatusInternalServerError, "boom"
	}, &hits)

	c := New("key", "kelanach")
	c.baseURL = srv.URL + "/"
	if np := c.NowPlaying(); np.State != StateOff {
		t.Fatalf("state = %q, want off", np.State)
	}
}

func TestNowPlayingCachesForTTL(t *testing.T) {
	var hits int32
	srv := fakeLastfm(t, func(method string) (int, string) {
		if method == "user.getrecenttracks" {
			return http.StatusOK, recentTracksActive
		}
		return http.StatusOK, topArtistsOK
	}, &hits)

	c := New("key", "kelanach")
	c.baseURL = srv.URL + "/"

	first := c.NowPlaying()
	if first.State != StateActive {
		t.Fatalf("first state = %q", first.State)
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Fatalf("expected 2 upstream calls after first read, got %d", got)
	}

	second := c.NowPlaying()
	if second.State != StateActive || second.Track != first.Track {
		t.Fatalf("cached payload mismatch: %+v", second)
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Fatalf("cache miss inside TTL: upstream calls = %d", got)
	}

	c.mu.Lock()
	c.cachedAt = time.Now().Add(-time.Hour)
	c.mu.Unlock()

	_ = c.NowPlaying()
	if got := atomic.LoadInt32(&hits); got != 4 {
		t.Fatalf("expected refresh after TTL (4 upstream calls), got %d", got)
	}
}

func TestDoGetRejectsNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	c := New("key", "kelanach")
	c.baseURL = srv.URL + "/"
	body, err := c.doGet(srv.URL + "/?method=user.getrecenttracks")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body != nil {
		t.Fatalf("expected nil body for non-200, got %q", strings.TrimSpace(string(body)))
	}
}

func TestErrorLogsDoNotLeakAPIKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := srv.URL
	srv.Close()

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	c := New("super-secret-key", "kelanach")
	c.baseURL = addr + "/"
	np := c.NowPlaying()
	if np.State != StateOff {
		t.Fatalf("state = %q, want off", np.State)
	}
	logged := buf.String()
	if !strings.Contains(logged, "lastfm") {
		t.Fatalf("expected a lastfm error log, got %q", logged)
	}
	if strings.Contains(logged, "super-secret-key") || strings.Contains(logged, "api_key") {
		t.Fatalf("API key leaked into logs: %q", logged)
	}
}

func TestNowPlayingCoalescesConcurrentFetches(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		time.Sleep(120 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		if r.URL.Query().Get("method") == "user.getrecenttracks" {
			fmt.Fprint(w, recentTracksActive)
			return
		}
		fmt.Fprint(w, topArtistsOK)
	}))
	t.Cleanup(srv.Close)

	c := New("key", "kelanach")
	c.baseURL = srv.URL + "/"

	const callers = 6
	results := make([]NowPlaying, callers)
	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func(i int) {
			defer wg.Done()
			results[i] = c.NowPlaying()
		}(i)
	}
	wg.Wait()

	for i, np := range results {
		if np.State != StateActive || np.Track != "Feather" {
			t.Fatalf("caller %d got %+v", i, np)
		}
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Fatalf("concurrent cold reads made %d upstream calls, want 2 (single coalesced fetch)", got)
	}
}
