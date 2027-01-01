package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/client"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/config"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/filings"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/storage"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/submissions"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run executes SEC ingestion for every configured company.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	secClient := client.NewSECClient(cfg.SECUserAgent)

	localStore, err := storage.NewLocalStore(cfg.RawDataDir)
	if err != nil {
		return fmt.Errorf("initialise storage: %w", err)
	}

	downloader := filings.NewDownloader(secClient, localStore)

	cutoff := time.Now().AddDate(-cfg.LookbackYears, 0, 0)

	fmt.Printf("Companies configured: %d\n", len(cfg.Companies))
	fmt.Printf("Filing lookback: %d years\n", cfg.LookbackYears)
	fmt.Printf("Cutoff date: %s\n", cutoff.Format("2006-01-02"))

	var failures []string

	for _, configuredCompany := range cfg.Companies {
		fmt.Printf("\n========================================\n")
		fmt.Printf(
			"Processing %s (%s)\n",
			configuredCompany.Name,
			configuredCompany.Ticker,
		)
		fmt.Printf("========================================\n")

		if err := processCompany(
			secClient,
			downloader,
			configuredCompany,
			cutoff,
		); err != nil {
			log.Printf(
				"ERROR: %s: %v",
				configuredCompany.Ticker,
				err,
			)

			failures = append(
				failures,
				fmt.Sprintf("%s: %v", configuredCompany.Ticker, err),
			)
		}
	}

	if len(failures) > 0 {
		return fmt.Errorf(
			"ingestion completed with %d company failure(s):\n%s",
			len(failures),
			strings.Join(failures, "\n"),
		)
	}

	fmt.Println("\nAll companies processed successfully.")

	return nil
}

// processCompany ingests all supported filings for one company.
func processCompany(
	secClient *client.SECClient,
	downloader *filings.Downloader,
	configuredCompany config.Company,
	cutoff time.Time,
) error {
	company, err := submissions.FindCompanyByTicker(
		secClient,
		configuredCompany.Ticker,
	)
	if err != nil {
		return fmt.Errorf("find company: %w", err)
	}

	cik := company.CIKString()

	fmt.Printf("Company: %s\n", company.Title)
	fmt.Printf("CIK: %s\n", cik)

	history, err := submissions.FetchCompanySubmissions(
		secClient,
		cik,
	)
	if err != nil {
		return fmt.Errorf("retrieve submissions: %w", err)
	}

	companyFilings, err := history.GetFilingsSince(secClient, cutoff)
	if err != nil {
		return fmt.Errorf("retrieve historical filings: %w", err)
	}

	fmt.Printf("Eligible filings: %d\n", len(companyFilings))

	if len(companyFilings) == 0 {
		fmt.Println("No eligible filings found.")
		return nil
	}

	var (
		successful int
		failures   []string
	)

	for _, filing := range companyFilings {
		fmt.Printf(
			"\nProcessing %s | %s | %s\n",
			filing.Form,
			filing.FilingDate,
			filing.AccessionNumber,
		)

		manifest, err := downloader.DownloadFiling(cik, &filing)
		if err != nil {
			message := fmt.Sprintf(
				"%s (%s): %v",
				filing.AccessionNumber,
				filing.Form,
				err,
			)

			log.Printf("ERROR: %s", message)
			failures = append(failures, message)
			continue
		}

		successful++

		downloaded := 0
		existing := 0

		for _, document := range manifest.Documents {
			if document.Skipped {
				existing++
			} else {
				downloaded++
			}
		}

		fmt.Printf(
			"Completed: %d documents (%d downloaded, %d already existing)\n",
			len(manifest.Documents),
			downloaded,
			existing,
		)
	}

	fmt.Printf(
		"\nCompany summary: %d/%d filings processed successfully\n",
		successful,
		len(companyFilings),
	)

	if len(failures) > 0 {
		return fmt.Errorf(
			"%d of %d filings failed:\n%s",
			len(failures),
			len(companyFilings),
			strings.Join(failures, "\n"),
		)
	}

	return nil
}
