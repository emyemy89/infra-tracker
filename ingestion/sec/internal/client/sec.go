package client

// Package client provides a reusable HTTP client for communicating
// with SEC EDGAR endpoints.

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

// SECClient handles HTTP requests to SEC EDGAR.
type SECClient struct {
	httpClient *http.Client
	userAgent  string
}

// NewSECClient creates an SEC client with the supplied User-Agent.
func NewSECClient(userAgent string) *SECClient {
	return &SECClient{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		userAgent: userAgent,
	}
}

// Get performs an HTTP GET request and returns the response body.
// The default Go transport automatically handles gzip decompression.
func (c *SECClient) Get(url string) ([]byte, error) {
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
		return nil, fmt.Errorf("SEC returned HTTP %d for %s", resp.StatusCode, url)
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
