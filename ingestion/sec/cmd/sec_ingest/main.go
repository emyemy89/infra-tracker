package main

import (
	"fmt"
	"log"

	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/client"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/submissions"
)

func main() {
	secClient := client.NewSECClient(
		"InfraTracker emiparaschiv345@gmail.com",
	)

	company, err := submissions.FindCompanyByTicker(
		secClient,
		"DUK",
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Company:", company.Title)
	fmt.Println("Ticker:", company.Ticker)
	fmt.Println("CIK:", company.CIKString())
}
