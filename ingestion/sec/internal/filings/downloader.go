package filings

// Package filings provides functionality for discovering and
// downloading SEC filing documents.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/client"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/storage"
	"github.com/emyemy89/infra-tracker/ingestion/sec/internal/submissions"
)

// Downloader coordinates SEC filing retrieval and storage.
type Downloader struct {
	client  *client.SECClient
	storage storage.Store
}

// Manifest describes a downloaded SEC filing and its documents.
type Manifest struct {
	CIK             string               `json:"cik"`
	AccessionNumber string               `json:"accession_number"`
	Form            string               `json:"form"`
	FilingDate      string               `json:"filing_date"`
	ReportDate      string               `json:"report_date"`
	PrimaryDocument string               `json:"primary_document"`
	RetrievedAt     time.Time            `json:"retrieved_at"`
	IndexJSON       storage.FileMetadata `json:"index_json"`
	FilingIndex     storage.FileMetadata `json:"filing_index"`
	Documents       []DocumentRecord     `json:"documents"`
}

// DocumentRecord describes an individual stored filing document.
type DocumentRecord struct {
	Filename    string `json:"filename"`
	Type        string `json:"type"`
	Description string `json:"description"`
	SourceURL   string `json:"source_url"`
	StoragePath string `json:"storage_path"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	Skipped     bool   `json:"skipped"`
}

// NewDownloader creates a filing downloader.
func NewDownloader(
	secClient *client.SECClient,
	store storage.Store,
) *Downloader {
	return &Downloader{
		client:  secClient,
		storage: store,
	}
}

// DownloadFiling downloads the filing index, primary document
// and all listed exhibits for a particular SEC filing.
func (d *Downloader) DownloadFiling(
	cik string,
	filing *submissions.Filing,
) (*Manifest, error) {
	if filing == nil {
		return nil, fmt.Errorf("filing cannot be nil")
	}

	cikNumber, err := strconv.ParseUint(cik, 10, 64)
	if err != nil || cikNumber == 0 {
		return nil, fmt.Errorf("invalid CIK: %s", cik)
	}

	accession := filing.AccessionNumber
	accessionNoDash := strings.ReplaceAll(accession, "-", "")

	if len(accessionNoDash) != 18 {
		return nil, fmt.Errorf("invalid accession number: %s", accession)
	}

	for _, character := range accessionNoDash {
		if character < '0' || character > '9' {
			return nil, fmt.Errorf("invalid accession number: %s", accession)
		}
	}

	// SEC archive URLs use an unpadded CIK and an accession number
	// without dashes in the directory name.
	baseURL := fmt.Sprintf(
		"https://www.sec.gov/Archives/edgar/data/%d/%s/",
		cikNumber,
		accessionNoDash,
	)

	prefix := path.Join(cik, accession)

	// Retrieve or reuse the machine-readable directory listing.
	_, indexMetadata, _, err := d.getOrFetch(
		path.Join(prefix, "index.json"),
		baseURL+"index.json",
	)
	if err != nil {
		return nil, fmt.Errorf("retrieve directory index: %w", err)
	}

	// Retrieve or reuse the human-readable filing index.
	filingIndex, filingIndexMetadata, _, err := d.getOrFetch(
		path.Join(prefix, "filing-index.html"),
		baseURL+accession+"-index.html",
	)
	if err != nil {
		return nil, fmt.Errorf("retrieve filing index: %w", err)
	}
	
	// Identify the primary filing document and exhibits.
	documents, err := ParseFilingIndex(
		filingIndex,
		baseURL,
		filing.PrimaryDocument,
	)
	if err != nil {
		return nil, fmt.Errorf("parse filing documents: %w", err)
	}

	manifest := &Manifest{
		CIK:             cik,
		AccessionNumber: accession,
		Form:            filing.Form,
		FilingDate:      filing.FilingDate,
		ReportDate:      filing.ReportDate,
		PrimaryDocument: filing.PrimaryDocument,
		RetrievedAt:     time.Now().UTC(),
		IndexJSON:       indexMetadata,
		FilingIndex:     filingIndexMetadata,
	}

	for _, document := range documents {
		key := path.Join(
			prefix,
			"documents",
			document.RelativePath,
		)

		metadata, skipped, err := d.downloadDocument(document, key)
		if err != nil {
			return nil, fmt.Errorf(
				"download document %s: %w",
				document.Filename,
				err,
			)
		}

		manifest.Documents = append(
			manifest.Documents,
			DocumentRecord{
				Filename:    document.Filename,
				Type:        document.Type,
				Description: document.Description,
				SourceURL:   document.URL,
				StoragePath: key,
				SHA256:      metadata.SHA256,
				SizeBytes:   metadata.SizeBytes,
				Skipped:     skipped,
			},
		)
	}

	// The manifest is replaceable metadata, unlike the original
	// filing documents.
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode filing manifest: %w", err)
	}

	if err := d.storage.WriteMetadata(
		path.Join(prefix, "manifest.json"),
		manifestJSON,
	); err != nil {
		return nil, fmt.Errorf("save filing manifest: %w", err)
	}

	return manifest, nil
}

// downloadDocument downloads a document only when it does not
// already exist in storage.
func (d *Downloader) downloadDocument(
	document Document,
	key string,
) (storage.FileMetadata, bool, error) {
	existing, err := d.storage.Inspect(key)

	if err == nil {
		return existing, true, nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return storage.FileMetadata{}, false, err
	}

	data, err := d.client.Get(document.URL)
	if err != nil {
		return storage.FileMetadata{}, false, err
	}

	metadata, err := d.storage.Save(key, data)
	if err != nil {
		// Handle the possibility that another process stored
		// the document between Inspect and Save.
		existing, inspectErr := d.storage.Inspect(key)
		if inspectErr == nil {
			return existing, true, nil
		}

		return storage.FileMetadata{}, false, err
	}

	return metadata, false, nil
}

// saveOrInspect preserves existing files and saves only missing files.
func saveOrInspect(
	store storage.Store,
	key string,
	data []byte,
) (storage.FileMetadata, bool, error) {
	existing, err := store.Inspect(key)

	if err == nil {
		return existing, true, nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return storage.FileMetadata{}, false, err
	}

	metadata, err := store.Save(key, data)
	if err != nil {
		return storage.FileMetadata{}, false, err
	}

	return metadata, false, nil
}

// getOrFetch retrieves a stored file or downloads it when missing.
func (d *Downloader) getOrFetch(
	key string,
	sourceURL string,
) ([]byte, storage.FileMetadata, bool, error) {
	existing, err := d.storage.Inspect(key)

	if err == nil {
		data, err := d.storage.Read(key)
		return data, existing, true, err
	}

	if !errors.Is(err, os.ErrNotExist) {
		return nil, storage.FileMetadata{}, false, err
	}

	data, err := d.client.Get(sourceURL)
	if err != nil {
		return nil, storage.FileMetadata{}, false, err
	}

	metadata, err := d.storage.Save(key, data)
	if err != nil {
		return nil, storage.FileMetadata{}, false, err
	}

	return data, metadata, false, nil
}
