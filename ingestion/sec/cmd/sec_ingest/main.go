package main

import (
	"fmt"
	"log"

	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/client"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/config"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/submissions"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	secClient := client.NewSECClient(cfg.SECUserAgent)

	company, err := submissions.FindCompanyByTicker(secClient, "DUK")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Company:", company.Title)
	fmt.Println("Ticker:", company.Ticker)
	fmt.Println("CIK:", company.CIKString())
}
