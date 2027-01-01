// Package submissions provides functionality for retrieving and
// interpreting SEC company submission records.
package submissions

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/client"
)

const submissionsBaseURL = "https://data.sec.gov/submissions"

// CompanySubmissions represents the SEC submissions API response.
type CompanySubmissions struct {
	CIK     string        `json:"cik"`
	Name    string        `json:"name"`
	Filings FilingHistory `json:"filings"`
}

// FilingHistory contains recent filing records and references
// to additional historical filing files.
type FilingHistory struct {
	Recent RecentFilings    `json:"recent"`
	Files  []HistoricalFile `json:"files"`
}

// RecentFilings contains filing metadata stored as parallel arrays
// in the SEC submissions response.
type RecentFilings struct {
	AccessionNumber []string `json:"accessionNumber"`
	FilingDate      []string `json:"filingDate"`
	ReportDate      []string `json:"reportDate"`
	Form            []string `json:"form"`
	PrimaryDocument []string `json:"primaryDocument"`
}

// HistoricalFile identifies an additional SEC submissions file
// containing older filing records.
type HistoricalFile struct {
	Name       string `json:"name"`
	FilingFrom string `json:"filingFrom"`
	FilingTo   string `json:"filingTo"`
}

// Filing represents an individual SEC filing.
type Filing struct {
	AccessionNumber string
	Form            string
	FilingDate      string
	ReportDate      string
	PrimaryDocument string
}

// FetchCompanySubmissions retrieves filing history for a company
// identified by its ten-digit CIK.
func FetchCompanySubmissions(
	secClient *client.SECClient,
	cik string,
) (*CompanySubmissions, error) {

	if len(cik) != 10 {
		return nil, fmt.Errorf("invalid CIK %q: expected 10 digits", cik)
	}

	url := fmt.Sprintf("%s/CIK%s.json", submissionsBaseURL, cik)

	data, err := secClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch company submissions: %w", err)
	}

	var submissions CompanySubmissions

	if err := json.Unmarshal(data, &submissions); err != nil {
		return nil, fmt.Errorf("decode company submissions: %w", err)
	}

	return &submissions, nil
}

// GetLatestFiling returns the most recent filing matching the requested
// form type. It compares filing dates rather than relying on array order.
func (s *CompanySubmissions) GetLatestFiling(
	formType string,
) (*Filing, error) {

	recent := s.Filings.Recent

	length := len(recent.AccessionNumber)

	if len(recent.Form) != length ||
		len(recent.FilingDate) != length ||
		len(recent.ReportDate) != length ||
		len(recent.PrimaryDocument) != length {
		return nil, fmt.Errorf("inconsistent filing metadata arrays")
	}

	var latest *Filing
	var latestDate time.Time

	for i, form := range recent.Form {
		if form != formType {
			continue
		}

		filingDate, err := time.Parse(
			"2006-01-02",
			recent.FilingDate[i],
		)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid filing date %q: %w",
				recent.FilingDate[i],
				err,
			)
		}

		if latest == nil || filingDate.After(latestDate) {
			latestDate = filingDate

			latest = &Filing{
				AccessionNumber: recent.AccessionNumber[i],
				Form:            form,
				FilingDate:      recent.FilingDate[i],
				ReportDate:      recent.ReportDate[i],
				PrimaryDocument: recent.PrimaryDocument[i],
			}
		}
	}

	if latest == nil {
		return nil, fmt.Errorf("no filings found for form %s", formType)
	}

	return latest, nil
}
