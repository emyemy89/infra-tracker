package filings

// Package filings provides functionality for discovering and
// downloading SEC filing documents.

import (
	"fmt"
	"net/url"
	"path"
	"strings"

	"golang.org/x/net/html"
)

// Document represents a document listed in an SEC filing index.
type Document struct {
	Sequence     string
	Description  string
	Filename     string
	Type         string
	URL          string
	RelativePath string
}

// ParseFilingIndex extracts the primary document and relevant exhibits.
func ParseFilingIndex(
	data []byte,
	baseURL string,
	primaryDocument string,
) ([]Document, error) {
	if strings.TrimSpace(primaryDocument) == "" {
		return nil, fmt.Errorf("primary document is empty")
	}

	root, err := html.Parse(strings.NewReader(string(data)))
	if err != nil {
		return nil, fmt.Errorf("parse filing index HTML: %w", err)
	}

	primaryName := path.Base(primaryDocument)
	var documents []Document
	seen := make(map[string]bool)

	var tables []*html.Node
	findTables(root, &tables)

	for _, table := range tables {
		for _, row := range findRows(table) {
			cells := directCells(row)
			if len(cells) < 3 {
				continue
			}

			// Find the cell containing the document link.
			documentIndex := -1
			var href string
			var filename string

			for i, cell := range cells {
				anchor := findAnchor(cell)
				if anchor == nil {
					continue
				}

				candidate := nodeAttribute(anchor, "href")
				if candidate == "" {
					continue
				}

				documentIndex = i
				href = candidate
				filename = strings.TrimSpace(nodeText(anchor))
				break
			}

			if documentIndex < 0 {
				continue
			}

			// Find the document type, normally in the cell
			// immediately following the document link.
			docType := ""
			for i := documentIndex + 1; i < len(cells); i++ {
				value := strings.ToUpper(cellText(cells, i))
				if strings.HasPrefix(value, "EX-") ||
					isFilingForm(value) {
					docType = value
					break
				}
			}

			docURL, relativePath, err := resolveDocumentURL(
				baseURL,
				href,
			)
			if err != nil {
				return nil, fmt.Errorf(
					"resolve document link %q: %w",
					href,
					err,
				)
			}

			// Use the URL path as the authoritative filename.
			filename = path.Base(relativePath)

			isPrimary := strings.EqualFold(filename, primaryName)
			isExhibit := strings.HasPrefix(docType, "EX-")

			// XBRL taxonomy/linkbase files are handled separately.
			if strings.HasPrefix(docType, "EX-101.") {
				continue
			}

			if !isPrimary && !isExhibit {
				continue
			}

			if seen[relativePath] {
				continue
			}
			seen[relativePath] = true

			description := ""
			if documentIndex > 0 {
				description = cellText(cells, documentIndex-1)
			}

			sequence := ""
			if len(cells) > 0 {
				sequence = cellText(cells, 0)
			}

			if isPrimary {
				docType = "PRIMARY"
				if description == "" {
					description = "Primary filing document"
				}
			}

			documents = append(documents, Document{
				Sequence:     sequence,
				Description:  description,
				Filename:     filename,
				Type:         docType,
				URL:          docURL,
				RelativePath: relativePath,
			})
		}
	}

	if !seen[primaryName] {
		// The primary document must be present even if its row
		// could not be identified in the index.
		docURL, relativePath, err := resolveDocumentURL(
			baseURL,
			primaryDocument,
		)
		if err != nil {
			return nil, fmt.Errorf("resolve primary document: %w", err)
		}

		documents = append(documents, Document{
			Description:  "Primary filing document",
			Filename:     primaryName,
			Type:         "PRIMARY",
			URL:          docURL,
			RelativePath: relativePath,
		})
	}

	if len(documents) == 0 {
		return nil, fmt.Errorf("no primary document or exhibits found")
	}

	return documents, nil
}

func isFilingForm(value string) bool {
	switch value {
	case "10-K", "10-Q", "8-K", "20-F", "6-K":
		return true
	default:
		return false
	}
}

func findTables(node *html.Node, result *[]*html.Node) {
	if node.Type == html.ElementNode && node.Data == "table" {
		*result = append(*result, node)
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		findTables(child, result)
	}
}

// findRows returns rows belonging to this table, excluding nested tables.
func findRows(table *html.Node) []*html.Node {
	var rows []*html.Node

	var walk func(*html.Node)
	walk = func(current *html.Node) {
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode {
				continue
			}

			if child.Data == "table" {
				continue
			}

			if child.Data == "tr" {
				rows = append(rows, child)
				continue
			}

			walk(child)
		}
	}

	walk(table)
	return rows
}

func directCells(row *html.Node) []*html.Node {
	var cells []*html.Node

	for child := row.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode &&
			(child.Data == "td" || child.Data == "th") {
			cells = append(cells, child)
		}
	}

	return cells
}

func findAnchor(node *html.Node) *html.Node {
	if node == nil {
		return nil
	}

	if node.Type == html.ElementNode && node.Data == "a" {
		return node
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if anchor := findAnchor(child); anchor != nil {
			return anchor
		}
	}

	return nil
}

func cellText(cells []*html.Node, index int) string {
	if index < 0 || index >= len(cells) {
		return ""
	}
	return strings.TrimSpace(nodeText(cells[index]))
}

func nodeText(node *html.Node) string {
	var result strings.Builder

	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.TextNode {
			result.WriteString(current.Data)
		}

		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(node)
	return result.String()
}

func nodeAttribute(node *html.Node, name string) string {
	if node == nil {
		return ""
	}

	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}

	return ""
}

// resolveDocumentURL validates that a document belongs to the expected
// SEC filing directory.
func resolveDocumentURL(
	baseURL string,
	href string,
) (string, string, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", "", fmt.Errorf("parse base URL: %w", err)
	}

	reference, err := url.Parse(href)
	if err != nil {
		return "", "", fmt.Errorf("parse document URL: %w", err)
	}

	resolved := base.ResolveReference(reference)

	if resolved.Scheme != "https" ||
		!strings.EqualFold(resolved.Hostname(), "www.sec.gov") &&
			!strings.EqualFold(resolved.Hostname(), "sec.gov") ||
		resolved.Port() != "" {
		return "", "", fmt.Errorf("untrusted document URL")
	}

	basePath := strings.TrimSuffix(base.Path, "/")
	if !strings.HasPrefix(resolved.Path, basePath+"/") {
		return "", "", fmt.Errorf("document outside filing directory")
	}

	relativePath := strings.TrimPrefix(
		resolved.Path,
		basePath+"/",
	)

	clean := path.Clean(relativePath)
	if clean == "." || clean == ".." ||
		strings.HasPrefix(clean, "../") ||
		strings.HasPrefix(clean, "/") {
		return "", "", fmt.Errorf("invalid document path")
	}

	return resolved.String(), clean, nil
}
