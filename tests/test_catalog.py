import hashlib
import json
import tempfile
import unittest
from pathlib import Path

import pyarrow.parquet as pq

from infra_tracker.processing.catalog import (
    build_document_catalog,
    write_document_catalog,
)


class TestSECDocumentCatalog(unittest.TestCase):
    """Tests for building and writing the SEC document catalog."""

    def setUp(self):
        self.temp_dir = tempfile.TemporaryDirectory()
        self.root = Path(self.temp_dir.name)

        self.raw_dir = self.root / "data" / "raw" / "sec"
        self.config_path = self.root / "config" / "companies.yaml"

        self.cik = "0000092122"
        self.accession = "0000092122-22-000003"

        self.filing_dir = self.raw_dir / self.cik / self.accession
        self.documents_dir = self.filing_dir / "documents"
        self.documents_dir.mkdir(parents=True)

        self.config_path.parent.mkdir(parents=True)
        self.config_path.write_text(
            """
companies:
  - ticker: SO
    name: The Southern Company
    cik: "0000092122"
""",
            encoding="utf-8",
        )

        self.primary_content = b"<html>Southern Company 10-K</html>"
        self.primary_path = self.documents_dir / "so-20211231.htm"
        self.primary_path.write_bytes(self.primary_content)

        self.primary_hash = hashlib.sha256(
            self.primary_content
        ).hexdigest()

        manifest = {
            "cik": self.cik,
            "accession_number": self.accession,
            "form": "10-K",
            "filing_date": "2022-02-17",
            "report_date": "2021-12-31",
            "primary_document": "so-20211231.htm",
            "retrieved_at": "2027-01-01T12:35:19Z",
            "documents": [
                {
                    "filename": "so-20211231.htm",
                    "type": "10-K",
                    "description": "10-K",
                    "source_url": "https://www.sec.gov/example",
                    "storage_path": (
                        f"{self.cik}/{self.accession}/documents/"
                        "so-20211231.htm"
                    ),
                    "sha256": self.primary_hash,
                    "size_bytes": len(self.primary_content),
                    "skipped": True,
                },
                {
                    "filename": "x31a1.htm",
                    "type": "EX-31.1",
                    "description": "Certification",
                    "storage_path": (
                        f"{self.cik}/{self.accession}/documents/x31a1.htm"
                    ),
                    "sha256": "abc123",
                    "size_bytes": 100,
                    "skipped": True,
                },
                {
                    "filename": "unsafe.htm",
                    "type": "EX-99.2",
                    "description": "Other document",
                    "storage_path": "../../outside.htm",
                    "skipped": False,
                },
            ],
        }

        manifest_path = self.filing_dir / "manifest.json"
        manifest_path.write_text(
            json.dumps(manifest),
            encoding="utf-8",
        )

    def tearDown(self):
        self.temp_dir.cleanup()

    def build_catalog(self):
        return build_document_catalog(
            raw_data_dir=self.raw_dir,
            companies_config=self.config_path,
        )

    def test_reads_manifest_and_matches_company(self):
        records = self.build_catalog()

        self.assertEqual(len(records), 3)
        self.assertEqual(records[0]["ticker"], "SO")
        self.assertEqual(
            records[0]["company_name"],
            "The Southern Company",
        )
        self.assertEqual(records[0]["cik"], self.cik)
        self.assertEqual(
            records[0]["accession_number"],
            self.accession,
        )

    def test_detects_existing_file_and_verifies_hash(self):
        records = self.build_catalog()
        primary = records[0]

        self.assertTrue(primary["file_exists"])
        self.assertEqual(primary["sha256"], self.primary_hash)
        self.assertTrue(primary["sha256_matches_manifest"])
        self.assertTrue(primary["should_process"])

    def test_detects_missing_file(self):
        records = self.build_catalog()
        missing = records[1]

        self.assertFalse(missing["file_exists"])
        self.assertEqual(
            missing["processing_status"],
            "missing_file",
        )
        self.assertFalse(missing["should_process"])

    def test_rejects_path_outside_raw_directory(self):
        records = self.build_catalog()
        unsafe = records[2]

        self.assertEqual(
            unsafe["processing_status"],
            "invalid_path",
        )
        self.assertFalse(unsafe["file_exists"])
        self.assertFalse(unsafe["should_process"])

    def test_writes_parquet_catalog(self):
        records = self.build_catalog()
        output_path = self.root / "processed" / "catalog.parquet"

        write_document_catalog(records, output_path)

        self.assertTrue(output_path.exists())

        table = pq.read_table(output_path)

        self.assertEqual(table.num_rows, 3)
        self.assertIn("ticker", table.column_names)
        self.assertIn("relevance_category", table.column_names)

    def test_rejects_empty_catalog(self):
        output_path = self.root / "processed" / "empty.parquet"

        with self.assertRaises(ValueError):
            write_document_catalog([], output_path)


if __name__ == "__main__":
    unittest.main()
