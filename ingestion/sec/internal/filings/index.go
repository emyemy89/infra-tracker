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

// ParseFilingIndex parses an SEC filing index page and returns
// its primary document and exhibits.
func ParseFilingIndex(
	data []byte,
	baseURL string,
	primaryDocument string,
) ([]Document, error) {
	root, err := html.Parse(strings.NewReader(string(data)))
	if err != nil {
		return nil, fmt.Errorf("parse filing index HTML: %w", err)
	}

	var tables []*html.Node
	findTables(root, &tables)

	var documents []Document
	seen := make(map[string]bool)

	for _, table := range tables {
		for _, row := range findRows(table) {
			cells := directCells(row)

			if len(cells) < 4 {
				continue
			}

			filename := strings.TrimSpace(nodeText(cells[2]))
			href := nodeAttribute(cells[2], "href")
			docType := strings.TrimSpace(nodeText(cells[3]))

			if filename == "" || href == "" {
				continue
			}

			docURL, relativePath, err := resolveDocumentURL(
				baseURL,
				href,
			)
			if err != nil {
				continue
			}

			document := Document{
				Sequence:     strings.TrimSpace(nodeText(cells[0])),
				Description:  strings.TrimSpace(nodeText(cells[1])),
				Filename:     filename,
				Type:         docType,
				URL:          docURL,
				RelativePath: relativePath,
			}

			isPrimary := path.Clean(relativePath) ==
				path.Clean(primaryDocument)

			isExhibit := strings.HasPrefix(
				strings.ToUpper(docType),
				"EX-",
			)

			if !isPrimary && !isExhibit {
				continue
			}

			if seen[relativePath] {
				continue
			}

			seen[relativePath] = true
			documents = append(documents, document)
		}
	}

	// Ensure the primary document is included even if its row
	// was not found in the filing index.
	if !seen[path.Clean(primaryDocument)] {
		docURL, relativePath, err := resolveDocumentURL(
			baseURL,
			primaryDocument,
		)
		if err != nil {
			return nil, fmt.Errorf("resolve primary document: %w", err)
		}

		documents = append(documents, Document{
			Description:  "Primary filing document",
			Filename:     path.Base(relativePath),
			Type:         "PRIMARY",
			URL:          docURL,
			RelativePath: relativePath,
		})
	}

	return documents, nil
}

// findTables locates SEC document tables in the HTML tree.
func findTables(node *html.Node, result *[]*html.Node) {
	if node.Type == html.ElementNode && node.Data == "table" {
		class := nodeAttribute(node, "class")

		for _, value := range strings.Fields(class) {
			if value == "tableFile" {
				*result = append(*result, node)
				break
			}
		}
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		findTables(child, result)
	}
}

// findRows returns all table rows within a table.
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

// directCells returns the direct table cells of a row.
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

// nodeText extracts all text from an HTML node.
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

// nodeAttribute returns an HTML attribute value.
func nodeAttribute(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		value := nodeAttribute(child, name)
		if value != "" {
			return value
		}
	}

	return ""
}

// resolveDocumentURL resolves and validates a document URL
// against the expected SEC filing directory.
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
