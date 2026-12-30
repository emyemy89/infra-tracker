// Package main initializes and executes the SEC ingestion application.
package main

import (
	"fmt"
	"log"
	"strings"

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

	var failures []string

	fmt.Printf("Companies configured: %d\n", len(cfg.Companies))

	for _, configuredCompany := range cfg.Companies {
		fmt.Printf("\n========================================\n")
		fmt.Printf("Processing %s (%s)\n", configuredCompany.Name, configuredCompany.Ticker)
		fmt.Printf("========================================\n")

		if err := processCompany(
			secClient,
			downloader,
			configuredCompany,
		); err != nil {
			log.Printf("ERROR: %s: %v", configuredCompany.Ticker, err)
			failures = append(
				failures,
				fmt.Sprintf("%s: %v", configuredCompany.Ticker, err),
			)
		}
	}

	if len(failures) > 0 {
		return fmt.Errorf(
			"ingestion completed with %d failure(s):\n%s",
			len(failures),
			strings.Join(failures, "\n"),
		)
	}

	fmt.Println("\nAll companies processed successfully.")

	return nil
}

// processCompany executes the SEC ingestion workflow for one company.
func processCompany(
	secClient *client.SECClient,
	downloader *filings.Downloader,
	configuredCompany config.Company,
) error {
	company, err := submissions.FindCompanyByTicker(
		secClient,
		configuredCompany.Ticker,
	)
	if err != nil {
		return fmt.Errorf("find company: %w", err)
	}

	fmt.Printf("Company: %s\n", company.Title)
	fmt.Printf("CIK: %s\n", company.CIKString())

	history, err := submissions.FetchCompanySubmissions(
		secClient,
		company.CIKString(),
	)
	if err != nil {
		return fmt.Errorf("retrieve submissions: %w", err)
	}

	filing, err := history.GetLatestFiling("10-K")
	if err != nil {
		return fmt.Errorf("find latest 10-K: %w", err)
	}

	fmt.Printf("\nSelected filing: %s\n", filing.AccessionNumber)
	fmt.Printf("Filing date: %s\n", filing.FilingDate)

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

		fmt.Printf("  %-16s %s\n", status, document.Filename)
	}

	return nil
}
