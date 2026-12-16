package medium

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

type Medium struct {
	Title       string   `json:"title"`
	Date        string   `json:"date"`
	Link        string   `json:"link"`
	Image       string   `json:"image"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type MediumResponse struct {
	DataMedium []Medium `json:"dataMedium"`
}

const (
	BASE_MEDIUM_URL = "https://mediumpostsapi.vercel.app/api/"

	defaultTimeout = 5 * time.Second
	defaultTTL     = 10 * time.Minute
)

// Client fetches an author's Medium posts with a bounded request timeout and an
// in-memory TTL cache. Upstream failures are absorbed by serving the last good
// response when one exists.
type Client struct {
	baseURL    string
	httpClient *http.Client
	ttl        time.Duration
	now        func() time.Time

	mu         sync.Mutex
	cached     *MediumResponse
	cachedAt   time.Time
	refreshing bool
}

// NewClient builds a client. Empty baseURL and non-positive timeout/ttl fall
// back to the package defaults.
func NewClient(baseURL string, timeout, ttl time.Duration) *Client {
	if baseURL == "" {
		baseURL = BASE_MEDIUM_URL
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if ttl <= 0 {
		ttl = defaultTTL
	}
	return &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: timeout},
		ttl:        ttl,
		now:        time.Now,
	}
}

var defaultClient = NewClient(BASE_MEDIUM_URL, defaultTimeout, defaultTTL)

// GetMediumProfileData uses the package default client.
func GetMediumProfileData(username string) (MediumResponse, error) {
	return defaultClient.GetMediumProfileData(username)
}

// GetMediumProfileData returns the author's posts, served from cache while it
// is fresh. On error a stale cached response is returned if one exists.
func (c *Client) GetMediumProfileData(username string) (MediumResponse, error) {
	if username == "" {
		return MediumResponse{}, fmt.Errorf("username is required")
	}

	if cached, ok := c.cachedFresh(); ok {
		return cached, nil
	}

	fresh, err := c.fetch(username)
	if err != nil {
		if stale, ok := c.cachedAny(); ok {
			return stale, nil
		}
		return MediumResponse{}, err
	}

	c.store(fresh)
	return fresh, nil
}

// Cached returns the last successful response without touching the network.
// The response may be stale; callers decide whether freshness matters.
func (c *Client) Cached() (MediumResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cached == nil {
		return MediumResponse{}, false
	}
	return *c.cached, true
}

// Refresh starts a background fetch when the cache is missing or older than the
// TTL. Concurrent calls are coalesced and the fetch is bounded by the client
// timeout, so callers never block on the upstream API.
func (c *Client) Refresh(username string) {
	if username == "" {
		return
	}

	c.mu.Lock()
	if c.refreshing || (c.cached != nil && c.now().Sub(c.cachedAt) < c.ttl) {
		c.mu.Unlock()
		return
	}
	c.refreshing = true
	c.mu.Unlock()

	go func() {
		fresh, err := c.fetch(username)

		c.mu.Lock()
		c.refreshing = false
		if err == nil {
			c.cached = &fresh
			c.cachedAt = c.now()
		}
		c.mu.Unlock()
	}()
}

func (c *Client) cachedFresh() (MediumResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cached == nil || c.now().Sub(c.cachedAt) >= c.ttl {
		return MediumResponse{}, false
	}
	return *c.cached, true
}

func (c *Client) cachedAny() (MediumResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cached == nil {
		return MediumResponse{}, false
	}
	return *c.cached, true
}

func (c *Client) store(resp MediumResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cached = &resp
	c.cachedAt = c.now()
}

func (c *Client) fetch(username string) (MediumResponse, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+username, nil)
	if err != nil {
		return MediumResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return MediumResponse{}, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}()

	if res.StatusCode != http.StatusOK {
		return MediumResponse{}, fmt.Errorf("error: %s", res.Status)
	}

	var mediumData MediumResponse
	if err := json.NewDecoder(res.Body).Decode(&mediumData); err != nil {
		return MediumResponse{}, err
	}
	return mediumData, nil
}
