package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatSendsHeadersAndParsesContent(t *testing.T) {
	var gotModel string
	var gotMessages []Message
	var gotMaxTokens int
	var gotAuth, gotUA, gotSession, gotCT string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		gotSession = r.Header.Get("x-opencode-session")
		gotCT = r.Header.Get("Content-Type")
		var body struct {
			Model     string    `json:"model"`
			Messages  []Message `json:"messages"`
			MaxTokens int       `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		gotModel = body.Model
		gotMessages = body.Messages
		gotMaxTokens = body.MaxTokens
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"  hello from go  "}}]}`)
	}))
	t.Cleanup(srv.Close)

	c := NewOpenCode("test-key", srv.URL, "")
	reply, err := c.Chat(context.Background(), []Message{
		{Role: "system", Content: "be helpful"},
		{Role: "user", Content: "hi"},
	}, "web-session-123")
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if reply != "hello from go" {
		t.Fatalf("reply = %q, want trimmed content", reply)
	}
	if gotModel != DefaultModel {
		t.Errorf("model = %q, want %q", gotModel, DefaultModel)
	}
	if gotMaxTokens != DefaultMaxTokens || gotMaxTokens <= 0 || gotMaxTokens > 2048 {
		t.Errorf("max_tokens = %d, want %d (bounded)", gotMaxTokens, DefaultMaxTokens)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotUA != DefaultUserAgent {
		t.Errorf("User-Agent = %q, want %q", gotUA, DefaultUserAgent)
	}
	if gotSession != "web-session-123" {
		t.Errorf("x-opencode-session = %q", gotSession)
	}
	if gotCT != "application/json" {
		t.Errorf("Content-Type = %q", gotCT)
	}
	if len(gotMessages) != 2 || gotMessages[1].Content != "hi" || gotMessages[0].Role != "system" {
		t.Errorf("messages = %+v", gotMessages)
	}
}

func TestChatCustomModelOmitsEmptySession(t *testing.T) {
	var gotModel, gotSession string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSession = r.Header.Get("x-opencode-session")
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	t.Cleanup(srv.Close)

	c := NewOpenCode("k", srv.URL, "custom-model")
	if _, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, ""); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if gotModel != "custom-model" {
		t.Fatalf("model = %q", gotModel)
	}
	if gotSession != "" {
		t.Fatalf("expected no session header, got %q", gotSession)
	}
}

func TestChatErrors(t *testing.T) {
	t.Run("empty api key", func(t *testing.T) {
		c := NewOpenCode("", "http://127.0.0.1:1", "")
		if _, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, "s"); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"error":{"message":"bad session"}}`, http.StatusBadRequest)
		}))
		t.Cleanup(srv.Close)
		c := NewOpenCode("k", srv.URL, "")
		_, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, "s")
		if err == nil || !strings.Contains(err.Error(), "400") {
			t.Fatalf("expected status error, got %v", err)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, "not-json")
		}))
		t.Cleanup(srv.Close)
		c := NewOpenCode("k", srv.URL, "")
		if _, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, "s"); err == nil {
			t.Fatal("expected decode error")
		}
	})

	t.Run("no choices", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"choices":[]}`)
		}))
		t.Cleanup(srv.Close)
		c := NewOpenCode("k", srv.URL, "")
		if _, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, "s"); err == nil {
			t.Fatal("expected empty choices error")
		}
	})

	t.Run("timeout", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(200 * time.Millisecond)
		}))
		t.Cleanup(srv.Close)
		c := NewOpenCode("k", srv.URL, "")
		c.httpClient = &http.Client{Timeout: 30 * time.Millisecond}
		start := time.Now()
		if _, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, "s"); err == nil {
			t.Fatal("expected timeout error")
		}
		if time.Since(start) > 150*time.Millisecond {
			t.Fatalf("timeout not honoured")
		}
	})
}

func TestChatHonoursContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(500 * time.Millisecond):
		}
	}))
	t.Cleanup(srv.Close)

	c := NewOpenCode("k", srv.URL, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	start := time.Now()
	if _, err := c.Chat(ctx, []Message{{Role: "user", Content: "hi"}}, "s"); err == nil {
		t.Fatal("expected context cancellation error")
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatalf("Chat did not honour context cancellation: %s", time.Since(start))
	}
}

func TestUsageReadsMeters(t *testing.T) {
	var gotMethod, gotAuth, gotUA, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotUA = r.Header.Get("User-Agent")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"usage":{"rolling":{"status":"ok","percent":8,"resetsAt":"2026-12-18T19:54:50Z"},"weekly":{"status":"ok","percent":64,"resetsAt":"2026-12-21T00:00:00Z"},"monthly":{"status":"ok","percent":32,"resetsAt":"2027-01-14T11:59:40Z"}}}`)
	}))
	t.Cleanup(srv.Close)

	c := NewOpenCode("usage-key", "", "")
	c.usageURL = srv.URL + "/usage"
	u, err := c.Usage(context.Background())
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/usage" || gotAuth != "Bearer usage-key" || gotUA != DefaultUserAgent {
		t.Errorf("request = %s %s auth=%q ua=%q", gotMethod, gotPath, gotAuth, gotUA)
	}
	if u.Rolling.Percent != 8 || u.Weekly.Percent != 64 || u.Monthly.Percent != 32 || u.Weekly.Status != "ok" || u.Weekly.ResetsAt != "2026-12-21T00:00:00Z" {
		t.Errorf("usage = %+v", u)
	}
}

func TestUsageErrorsDoNotLeakKey(t *testing.T) {
	t.Run("empty key", func(t *testing.T) {
		c := NewOpenCode("", "http://127.0.0.1:1", "")
		if _, err := c.Usage(context.Background()); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("non-200", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"error":"bad key"}`, http.StatusUnauthorized)
		}))
		t.Cleanup(srv.Close)
		c := NewOpenCode("secret-usage-key", "", "")
		c.usageURL = srv.URL
		_, err := c.Usage(context.Background())
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("expected 401 error, got %v", err)
		}
		if strings.Contains(err.Error(), "secret-usage-key") {
			t.Fatalf("error leaked key: %v", err)
		}
	})
	t.Run("invalid json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, "not-json")
		}))
		t.Cleanup(srv.Close)
		c := NewOpenCode("k", "", "")
		c.usageURL = srv.URL
		if _, err := c.Usage(context.Background()); err == nil {
			t.Fatal("expected decode error")
		}
	})
	t.Run("context cancellation", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)
		c := NewOpenCode("k", "", "")
		c.usageURL = srv.URL
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		if _, err := c.Usage(ctx); err == nil {
			t.Fatal("expected context cancellation error")
		}
	})
}
