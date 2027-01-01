// Package submissions provides functionality for retrieving and
// interpreting SEC company submission records.
package submissions

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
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

// RecentFilings contains filing metadata stored as parallel arrays.
type RecentFilings struct {
	AccessionNumber []string `json:"accessionNumber"`
	FilingDate      []string `json:"filingDate"`
	ReportDate      []string `json:"reportDate"`
	Form            []string `json:"form"`
	PrimaryDocument []string `json:"primaryDocument"`
}

// HistoricalFile identifies an additional SEC submissions file.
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

	for _, digit := range cik {
		if digit < '0' || digit > '9' {
			return nil, fmt.Errorf("invalid CIK %q: expected digits", cik)
		}
	}

	endpoint := fmt.Sprintf("%s/CIK%s.json", submissionsBaseURL, cik)

	data, err := secClient.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("fetch company submissions: %w", err)
	}

	var result CompanySubmissions
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode company submissions: %w", err)
	}

	return &result, nil
}

// historicalSubmissions is the structure used by SEC historical
// submissions JSON files.
type historicalSubmissions struct {
	AccessionNumber []string `json:"accessionNumber"`
	FilingDate      []string `json:"filingDate"`
	ReportDate      []string `json:"reportDate"`
	Form            []string `json:"form"`
	PrimaryDocument []string `json:"primaryDocument"`
}

// GetFilingsSince returns supported filings submitted on or after
// the supplied date. It retrieves historical SEC submission files
// only when their filing date ranges overlap the requested period.
func (s *CompanySubmissions) GetFilingsSince(
	secClient *client.SECClient,
	cutoff time.Time,
) ([]Filing, error) {
	if s == nil {
		return nil, fmt.Errorf("company submissions cannot be nil")
	}

	var all []Filing

	recent, err := filingsFromArrays(s.Filings.Recent)
	if err != nil {
		return nil, fmt.Errorf("parse recent filings: %w", err)
	}
	all = append(all, recent...)

	for _, historical := range s.Filings.Files {
		from, err := time.Parse(
			"2006-01-02",
			historical.FilingFrom,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid historical filing start date %q: %w",
				historical.FilingFrom,
				err,
			)
		}

		to, err := time.Parse(
			"2006-01-02",
			historical.FilingTo,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid historical filing end date %q: %w",
				historical.FilingTo,
				err,
			)
		}

		if from.After(to) {
			return nil, fmt.Errorf(
				"invalid historical filing date range: %s is after %s",
				historical.FilingFrom,
				historical.FilingTo,
			)
		}

		// Ignore historical files whose entire date range
		// falls before the requested cutoff.
		if to.Before(cutoff) {
			continue
		}

		if !validHistoricalFilename(historical.Name) {
			return nil, fmt.Errorf(
				"invalid SEC historical submissions filename %q",
				historical.Name,
			)
		}

		endpoint := submissionsBaseURL + "/" + historical.Name

		data, err := secClient.Get(endpoint)
		if err != nil {
			return nil, fmt.Errorf(
				"fetch historical submissions %s: %w",
				historical.Name,
				err,
			)
		}

		var historicalData historicalSubmissions
		if err := json.Unmarshal(data, &historicalData); err != nil {
			return nil, fmt.Errorf(
				"decode historical submissions %s: %w",
				historical.Name,
				err,
			)
		}

		records, err := filingsFromHistoricalArrays(historicalData)
		if err != nil {
			return nil, fmt.Errorf(
				"parse historical submissions %s: %w",
				historical.Name,
				err,
			)
		}

		all = append(all, records...)
	}

	supportedForms := map[string]bool{
		"10-K": true,
		"10-Q": true,
		"8-K":  true,
	}

	unique := make(map[string]Filing)

	for _, filing := range all {
		if !supportedForms[filing.Form] {
			continue
		}

		filingDate, err := time.Parse("2006-01-02", filing.FilingDate)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid filing date %q for accession %s: %w",
				filing.FilingDate,
				filing.AccessionNumber,
				err,
			)
		}

		if filingDate.Before(cutoff) {
			continue
		}

		if filing.AccessionNumber == "" ||
			filing.PrimaryDocument == "" {
			return nil, fmt.Errorf(
				"incomplete filing metadata for accession %q",
				filing.AccessionNumber,
			)
		}

		unique[filing.AccessionNumber] = filing
	}

	result := make([]Filing, 0, len(unique))
	for _, filing := range unique {
		result = append(result, filing)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].FilingDate == result[j].FilingDate {
			return result[i].AccessionNumber < result[j].AccessionNumber
		}
		return result[i].FilingDate < result[j].FilingDate
	})

	return result, nil
}

func validHistoricalFilename(name string) bool {
	return name != "" &&
		path.Base(name) == name &&
		strings.HasSuffix(strings.ToLower(name), ".json")
}

func filingsFromArrays(records RecentFilings) ([]Filing, error) {
	return buildFilings(
		records.AccessionNumber,
		records.FilingDate,
		records.ReportDate,
		records.Form,
		records.PrimaryDocument,
	)
}

func filingsFromHistoricalArrays(
	records historicalSubmissions,
) ([]Filing, error) {
	return buildFilings(
		records.AccessionNumber,
		records.FilingDate,
		records.ReportDate,
		records.Form,
		records.PrimaryDocument,
	)
}

func buildFilings(
	accessions []string,
	dates []string,
	reportDates []string,
	forms []string,
	primaryDocuments []string,
) ([]Filing, error) {
	length := len(accessions)

	if len(dates) != length ||
		len(forms) != length ||
		len(primaryDocuments) != length {
		return nil, fmt.Errorf("inconsistent filing metadata arrays")
	}

	// SEC reportDate may be absent in some historical datasets.
	if len(reportDates) != 0 && len(reportDates) != length {
		return nil, fmt.Errorf("inconsistent reportDate array")
	}

	result := make([]Filing, 0, length)

	for i := 0; i < length; i++ {
		reportDate := ""
		if len(reportDates) != 0 {
			reportDate = reportDates[i]
		}

		result = append(result, Filing{
			AccessionNumber: accessions[i],
			Form:            forms[i],
			FilingDate:      dates[i],
			ReportDate:      reportDate,
			PrimaryDocument: primaryDocuments[i],
		})
	}

	return result, nil
}

// GetLatestFiling returns the most recent filing matching the form type.
func (s *CompanySubmissions) GetLatestFiling(
	formType string,
) (*Filing, error) {
	if s == nil {
		return nil, fmt.Errorf("company submissions cannot be nil")
	}

	recent, err := filingsFromArrays(s.Filings.Recent)
	if err != nil {
		return nil, err
	}

	var latest *Filing
	var latestDate time.Time

	for i := range recent {
		if recent[i].Form != formType {
			continue
		}

		filingDate, err := time.Parse(
			"2006-01-02",
			recent[i].FilingDate,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid filing date %q: %w",
				recent[i].FilingDate,
				err,
			)
		}

		if latest == nil || filingDate.After(latestDate) {
			latestDate = filingDate
			copy := recent[i]
			latest = &copy
		}
	}

	if latest == nil {
		return nil, fmt.Errorf("no recent filings found for form %s", formType)
	}

	return latest, nil
}
