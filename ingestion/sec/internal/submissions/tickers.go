package submissions

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/client"
)

type Company struct {
	CIK    int    `json:"cik_str"`
	Ticker string `json:"ticker"`
	Title  string `json:"title"`
}

func FindCompanyByTicker(
	secClient *client.SECClient,
	ticker string,
) (*Company, error) {

	data, err := secClient.GetCompanyTickers()
	if err != nil {
		return nil, err
	}

	var companies map[string]Company

	if err := json.Unmarshal(data, &companies); err != nil {
		return nil, fmt.Errorf("decode company tickers: %w", err)
	}

	for _, company := range companies {
		if strings.EqualFold(company.Ticker, ticker) {
			return &company, nil
		}
	}

	return nil, fmt.Errorf("company with ticker %s not found", ticker)
}

// CIKString returns the company's CIK as a zero-padded
// ten-digit string, as required by SEC submissions endpoints.
func (c Company) CIKString() string {
	return fmt.Sprintf("%010d", c.CIK)
}
