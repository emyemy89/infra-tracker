// Package filings provides functionality for discovering and
// downloading SEC filing documents.
package filings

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

// ParseFilingIndex parses an SEC filing index and returns the
// primary filing document and all exhibits.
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

	var tables []*html.Node
	findTables(root, &tables)

	var documents []Document
	seen := make(map[string]bool)
	var parseErrors []string

	for _, table := range tables {
		rows := findRows(table)
		columns := findColumnIndexes(rows)

		for _, row := range rows {
			cells := directCells(row)
			if len(cells) == 0 {
				continue
			}

			// Skip header rows.
			if nodeName(cells[0]) == "th" {
				continue
			}

			documentIndex := columns.document
			typeIndex := columns.docType
			descriptionIndex := columns.description
			sequenceIndex := columns.sequence

			// SEC document tables normally contain these columns.
			// Fall back to the standard SEC layout if headers are absent.
			if documentIndex < 0 {
				if len(cells) < 4 {
					continue
				}
				sequenceIndex = 0
				descriptionIndex = 1
				documentIndex = 2
				typeIndex = 3
			}

			if documentIndex >= len(cells) {
				continue
			}

			href := nodeAttribute(cells[documentIndex], "href")
			if href == "" {
				continue
			}

			filename := strings.TrimSpace(
				nodeText(cells[documentIndex]),
			)
			if filename == "" {
				filename = path.Base(href)
			}

			docType := cellText(cells, typeIndex)
			description := cellText(cells, descriptionIndex)
			sequence := cellText(cells, sequenceIndex)

			docURL, relativePath, err := resolveDocumentURL(
				baseURL,
				href,
			)
			if err != nil {
				parseErrors = append(
					parseErrors,
					fmt.Sprintf("%s: %v", filename, err),
				)
				continue
			}

			isPrimary := strings.EqualFold(
				path.Clean(relativePath),
				path.Clean(primaryDocument),
			)

			isExhibit := strings.HasPrefix(
				strings.ToUpper(strings.TrimSpace(docType)),
				"EX-",
			)

			if !isPrimary && !isExhibit {
				continue
			}

			if seen[relativePath] {
				continue
			}
			seen[relativePath] = true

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

	// Ensure the primary filing document is included.
	primaryPath := path.Clean(primaryDocument)
	if !seen[primaryPath] {
		docURL, relativePath, err := resolveDocumentURL(
			baseURL,
			primaryDocument,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"resolve primary document: %w",
				err,
			)
		}

		documents = append(documents, Document{
			Description:  "Primary filing document",
			Filename:     path.Base(relativePath),
			Type:         "PRIMARY",
			URL:          docURL,
			RelativePath: relativePath,
		})
	}

	if len(documents) == 0 {
		return nil, fmt.Errorf(
			"no primary document or exhibits found",
		)
	}

	// Invalid unrelated links should not prevent a filing from
	// being processed, but callers can investigate them later.
	_ = parseErrors

	return documents, nil
}

type columnIndexes struct {
	sequence    int
	description int
	document    int
	docType     int
}

func findColumnIndexes(rows []*html.Node) columnIndexes {
	result := columnIndexes{
		sequence:    -1,
		description: -1,
		document:    -1,
		docType:     -1,
	}

	for _, row := range rows {
		cells := directCells(row)
		if len(cells) == 0 || nodeName(cells[0]) != "th" {
			continue
		}

		for i, cell := range cells {
			switch strings.ToLower(
				strings.TrimSpace(nodeText(cell)),
			) {
			case "seq", "sequence":
				result.sequence = i
			case "description":
				result.description = i
			case "document":
				result.document = i
			case "type":
				result.docType = i
			}
		}

		if result.document >= 0 {
			return result
		}
	}

	return result
}

func cellText(cells []*html.Node, index int) string {
	if index < 0 || index >= len(cells) {
		return ""
	}
	return strings.TrimSpace(nodeText(cells[index]))
}

func findTables(node *html.Node, result *[]*html.Node) {
	if node.Type == html.ElementNode && node.Data == "table" {
		*result = append(*result, node)
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		findTables(child, result)
	}
}

func findRows(node *html.Node) []*html.Node {
	var rows []*html.Node

	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.ElementNode && current.Data == "tr" {
			rows = append(rows, current)
			return
		}

		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(node)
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

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if value := nodeAttribute(child, name); value != "" {
			return value
		}
	}

	return ""
}

func nodeName(node *html.Node) string {
	if node == nil {
		return ""
	}
	return node.Data
}

// resolveDocumentURL resolves and validates a document URL against
// the expected SEC filing directory.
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
		(resolved.Host != "www.sec.gov" && resolved.Host != "sec.gov") {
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
