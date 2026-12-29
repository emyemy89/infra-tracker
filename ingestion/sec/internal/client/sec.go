// Package client provides a reusable, rate-limited HTTP client
// for communicating with SEC EDGAR.
package client

import (
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// SECClient handles HTTP requests to SEC EDGAR.
type SECClient struct {
	httpClient *http.Client
	userAgent  string

	mu                 sync.Mutex
	lastRequest        time.Time
	minRequestInterval time.Duration
}

// NewSECClient creates an SEC client with request throttling.
func NewSECClient(userAgent string) *SECClient {
	return &SECClient{
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		userAgent:          userAgent,
		minRequestInterval: 150 * time.Millisecond,
	}
}

// waitForRateLimit ensures requests are spaced apart.
func (c *SECClient) waitForRateLimit() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.lastRequest.IsZero() {
		wait := c.minRequestInterval - time.Since(c.lastRequest)
		if wait > 0 {
			time.Sleep(wait)
		}
	}

	c.lastRequest = time.Now()
}

// Get performs an HTTP GET request and returns its response body.
// Go's default HTTP transport automatically handles gzip decompression.
func (c *SECClient) Get(url string) ([]byte, error) {
	c.waitForRateLimit()

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("SEC request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"SEC returned HTTP %d for %s",
			resp.StatusCode,
			url,
		)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	return body, nil
}

// GetCompanyTickers retrieves the SEC company ticker reference file.
func (c *SECClient) GetCompanyTickers() ([]byte, error) {
	return c.Get("https://www.sec.gov/files/company_tickers.json")
}
