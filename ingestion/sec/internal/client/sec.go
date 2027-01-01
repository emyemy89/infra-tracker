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

// Get performs an HTTP GET request with rate limiting and retries
// for transient SEC and network failures.
func (c *SECClient) Get(url string) ([]byte, error) {
	const maxAttempts = 5

	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		c.waitForRateLimit()

		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}

		req.Header.Set("User-Agent", c.userAgent)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("SEC request failed: %w", err)

			// Retry network errors, but not request construction errors.
			if attempt < maxAttempts {
				wait := time.Duration(1<<(attempt-1)) * time.Second
				time.Sleep(wait)
				continue
			}

			break
		}

		if resp.StatusCode != http.StatusOK {
			statusCode := resp.StatusCode
			resp.Body.Close()

			lastErr = fmt.Errorf(
				"SEC returned HTTP %d for %s",
				statusCode,
				url,
			)

			// Retry only transient HTTP errors.
			if statusCode == http.StatusTooManyRequests ||
				statusCode == http.StatusInternalServerError ||
				statusCode == http.StatusBadGateway ||
				statusCode == http.StatusServiceUnavailable ||
				statusCode == http.StatusGatewayTimeout {

				if attempt < maxAttempts {
					wait := time.Duration(1<<(attempt-1)) * time.Second
					time.Sleep(wait)
					continue
				}
			}

			return nil, lastErr
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()

		if err != nil {
			lastErr = fmt.Errorf("read response: %w", err)

			if attempt < maxAttempts {
				wait := time.Duration(1<<(attempt-1)) * time.Second
				time.Sleep(wait)
				continue
			}

			break
		}

		return body, nil
	}

	return nil, fmt.Errorf(
		"SEC request failed after %d attempts: %w",
		maxAttempts,
		lastErr,
	)
}

// GetCompanyTickers retrieves the SEC company ticker reference file.
func (c *SECClient) GetCompanyTickers() ([]byte, error) {
	return c.Get("https://www.sec.gov/files/company_tickers.json")
}
