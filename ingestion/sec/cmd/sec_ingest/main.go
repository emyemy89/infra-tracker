package main

import (
	"fmt"
	"log"

	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/client"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/config"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/submissions"
)

func main() {
	// Load application configuration.
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	// Initialise the SEC HTTP client.
	secClient := client.NewSECClient(cfg.SECUserAgent)

	// Resolve Duke Energy's CIK from its ticker.
	company, err := submissions.FindCompanyByTicker(secClient, "DUK")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Company: %s\n", company.Title)
	fmt.Printf("CIK: %s\n\n", company.CIKString())

	// Retrieve the company's filing history.
	history, err := submissions.FetchCompanySubmissions(
		secClient,
		company.CIKString(),
	)
	if err != nil {
		log.Fatal(err)
	}

	// Identify the latest annual report.
	filing, err := history.GetLatestFiling("10-K")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Latest 10-K:")
	fmt.Println("------------------------------")
	fmt.Println("Form:", filing.Form)
	fmt.Println("Filing date:", filing.FilingDate)
	fmt.Println("Report date:", filing.ReportDate)
	fmt.Println("Accession number:", filing.AccessionNumber)
	fmt.Println("Primary document:", filing.PrimaryDocument)
}
