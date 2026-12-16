package medium

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newTestServer(t *testing.T, hits *int32, fail *int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		if atomic.LoadInt32(fail) == 1 {
			http.Error(w, "upstream down", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"dataMedium":[{"title":"Phoenix Project","date":"2026-02-19","link":"https://medium.com/@kelanach/x?source=rss"}]}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGetMediumProfileDataCachesWithinTTL(t *testing.T) {
	var hits int32
	var fail int32
	srv := newTestServer(t, &hits, &fail)

	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	c := NewClient(srv.URL+"/", time.Second, time.Minute)
	c.now = func() time.Time { return now }

	first, err := c.GetMediumProfileData("kelanach")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if len(first.DataMedium) != 1 || first.DataMedium[0].Title != "Phoenix Project" {
		t.Fatalf("unexpected payload: %+v", first)
	}

	now = now.Add(30 * time.Second)
	if _, err := c.GetMediumProfileData("kelanach"); err != nil {
		t.Fatalf("second call: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected 1 upstream request inside TTL, got %d", hits)
	}

	now = now.Add(time.Minute)
	if _, err := c.GetMediumProfileData("kelanach"); err != nil {
		t.Fatalf("third call: %v", err)
	}
	if hits != 2 {
		t.Fatalf("expected refresh after TTL, got %d requests", hits)
	}
}

func TestGetMediumProfileDataServesStaleOnError(t *testing.T) {
	var hits int32
	var fail int32
	srv := newTestServer(t, &hits, &fail)

	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	c := NewClient(srv.URL+"/", time.Second, time.Minute)
	c.now = func() time.Time { return now }

	if _, err := c.GetMediumProfileData("kelanach"); err != nil {
		t.Fatalf("seed call: %v", err)
	}

	atomic.StoreInt32(&fail, 1)
	now = now.Add(2 * time.Minute)

	stale, err := c.GetMediumProfileData("kelanach")
	if err != nil {
		t.Fatalf("expected stale fallback, got error: %v", err)
	}
	if len(stale.DataMedium) != 1 {
		t.Fatalf("expected cached payload, got %+v", stale)
	}
	if hits != 2 {
		t.Fatalf("expected one failed refresh, got %d requests", hits)
	}
}

func TestGetMediumProfileDataErrorsWithoutCache(t *testing.T) {
	var hits int32
	var fail int32 = 1
	srv := newTestServer(t, &hits, &fail)

	c := NewClient(srv.URL+"/", time.Second, time.Minute)
	if _, err := c.GetMediumProfileData("kelanach"); err == nil {
		t.Fatal("expected an error on first failed fetch")
	}
}

func TestGetMediumProfileDataRespectsTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
	}))
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL+"/", 30*time.Millisecond, time.Minute)
	start := time.Now()
	if _, err := c.GetMediumProfileData("kelanach"); err == nil {
		t.Fatal("expected timeout error")
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("request was not cut at the configured timeout: %s", elapsed)
	}
}

func TestGetMediumProfileDataRequiresUsername(t *testing.T) {
	c := NewClient("http://127.0.0.1:1/", time.Second, time.Minute)
	if _, err := c.GetMediumProfileData(""); err == nil {
		t.Fatal("expected error for empty username")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met before deadline")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCachedIsEmptyBeforeAnyFetch(t *testing.T) {
	c := NewClient("http://127.0.0.1:1/", time.Second, time.Minute)
	if _, ok := c.Cached(); ok {
		t.Fatal("expected an empty cache")
	}
}

func TestRefreshPopulatesCacheInBackground(t *testing.T) {
	var hits int32
	var fail int32
	srv := newTestServer(t, &hits, &fail)

	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	c := NewClient(srv.URL+"/", time.Second, time.Minute)
	c.now = func() time.Time { return now }

	c.Refresh("kelanach")
	waitFor(t, func() bool { _, ok := c.Cached(); return ok })
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("expected 1 background fetch, got %d", hits)
	}

	// within TTL: no new network request
	c.Refresh("kelanach")
	time.Sleep(40 * time.Millisecond)
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("refresh inside TTL fetched again: %d", hits)
	}

	// after TTL: stale data stays available and Refresh triggers a new fetch
	now = now.Add(2 * time.Minute)
	if _, ok := c.Cached(); !ok {
		t.Fatal("stale cache should still be readable")
	}
	c.Refresh("kelanach")
	waitFor(t, func() bool { return atomic.LoadInt32(&hits) == 2 })
}

func TestRefreshCoalescesConcurrentCalls(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		time.Sleep(80 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"dataMedium":[]}`)
	}))
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL+"/", time.Second, time.Minute)
	for i := 0; i < 5; i++ {
		c.Refresh("kelanach")
	}
	waitFor(t, func() bool { _, ok := c.Cached(); return ok })
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("expected coalesced refresh (1 fetch), got %d", got)
	}
}
