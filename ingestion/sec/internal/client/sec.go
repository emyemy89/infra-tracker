package client

import ("fmt" "io" "net/http" "time")

const baseURL = "https://www.sec.gov"

type SECClient struct {
	httpClient *http.Client
	userAgent  string
}

func NewSECClient(userAgent string) *SECClient {
	return &SECClient{
		httpClient: &http.Client{Timeout: 30 * time.Second,},
		userAgent: userAgent,
	}
}

func (c *SECClient) Get(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept-Encoding", "gzip, deflate")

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

func (c *SECClient) GetJSON(url string) ([]byte, error) {
	return c.Get(url)
}

func (c *SECClient) GetCompanyTickers() ([]byte, error) {
	return c.Get(baseURL + "/files/company_tickers.json")
}
