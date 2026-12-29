// Package main initializes and executes the SEC ingestion application.
package main

import (
	"fmt"
	"log"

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

// run executes the SEC ingestion workflow.
func run() error {
	// Load application configuration.
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	// Initialise the SEC HTTP client.
	secClient := client.NewSECClient(cfg.SECUserAgent)

	// Resolve the company using its ticker.
	company, err := submissions.FindCompanyByTicker(
		secClient,
		cfg.CompanyTicker,
	)
	if err != nil {
		return fmt.Errorf("find company: %w", err)
	}

	fmt.Printf("Company: %s\n", company.Title)
	fmt.Printf("CIK: %s\n", company.CIKString())

	// Retrieve company filing history.
	history, err := submissions.FetchCompanySubmissions(
		secClient,
		company.CIKString(),
	)
	if err != nil {
		return fmt.Errorf("retrieve submissions: %w", err)
	}

	// Identify the latest annual report.
	filing, err := history.GetLatestFiling("10-K")
	if err != nil {
		return fmt.Errorf("find latest 10-K: %w", err)
	}

	fmt.Printf("\nSelected filing: %s\n", filing.AccessionNumber)
	fmt.Printf("Filing date: %s\n", filing.FilingDate)

	// Initialise local storage.
	localStore, err := storage.NewLocalStore(cfg.RawDataDir)
	if err != nil {
		return fmt.Errorf("initialise storage: %w", err)
	}

	// Download the filing and its exhibits.
	downloader := filings.NewDownloader(secClient, localStore)

	manifest, err := downloader.DownloadFiling(
		company.CIKString(),
		filing,
	)
	if err != nil {
		return fmt.Errorf("download filing: %w", err)
	}

	fmt.Println("\nDownload completed.")
	fmt.Printf("Documents: %d\n", len(manifest.Documents))

	for _, document := range manifest.Documents {
		status := "Downloaded"
		if document.Skipped {
			status = "Already exists"
		}

		fmt.Printf(
			"  %-16s %s\n",
			status,
			document.Filename,
		)
	}

	return nil
}
