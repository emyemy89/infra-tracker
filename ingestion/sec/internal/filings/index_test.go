// Package filings_test verifies SEC filing index parsing.
package filings

import (
	"strings"
	"testing"
)

func TestParseFilingIndex(t *testing.T) {
	html := `
	<html>
	<body>
	<table class="tableFile">
		<tr>
			<th>Seq</th>
			<th>Description</th>
			<th>Document</th>
			<th>Type</th>
			<th>Size</th>
		</tr>
		<tr>
			<td>1</td>
			<td>ANNUAL REPORT</td>
			<td><a href="duke-10k.htm">duke-10k.htm</a></td>
			<td>10-K</td>
			<td>1000</td>
		</tr>
		<tr>
			<td>2</td>
			<td>Material Contract</td>
			<td><a href="ex10.htm">ex10.htm</a></td>
			<td>EX-10.1</td>
			<td>500</td>
		</tr>
		<tr>
			<td>3</td>
			<td>Financial Data</td>
			<td><a href="financial.xml">financial.xml</a></td>
			<td>XML</td>
			<td>200</td>
		</tr>
	</table>
	</body>
	</html>
	`

	baseURL := "https://www.sec.gov/Archives/edgar/data/1326160/000132616025000001/"

	documents, err := ParseFilingIndex(
		[]byte(strings.TrimSpace(html)),
		baseURL,
		"duke-10k.htm",
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(documents) != 2 {
		t.Fatalf("expected 2 documents, got %d", len(documents))
	}

	if documents[0].Type != "10-K" {
		t.Errorf("expected primary document type 10-K, got %s", documents[0].Type)
	}

	if documents[1].Type != "EX-10.1" {
		t.Errorf("expected exhibit type EX-10.1, got %s", documents[1].Type)
	}
}
