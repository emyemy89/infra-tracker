"""Build a structured Parquet catalog from ingested SEC filing manifests.

The catalog connects raw SEC ingestion data with document classification,
file validation and metadata tracking.
"""
import hashlib
import json
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq
import yaml

from infra_tracker.processing.classification.sec_documents import (
    classify_document,
)


def load_company_lookup(config_path: Path) -> dict[str, dict[str, str]]:
    """Load company metadata indexed by CIK."""
    with config_path.open("r", encoding="utf-8") as file:
        config = yaml.safe_load(file)

    companies = config.get("companies", [])
    lookup = {}

    for company in companies:
        cik = str(company["cik"]).strip().zfill(10)

        lookup[cik] = {
            "ticker": str(company["ticker"]),
            "company_name": str(company["name"]),
        }

    return lookup


def _safe_document_path(raw_root: Path, relative_path: str) -> Path:
    """Resolve a manifest path without allowing access outside raw_root."""
    root = raw_root.resolve()
    candidate = (root / relative_path).resolve()

    try:
        candidate.relative_to(root)
    except ValueError as exc:
        raise ValueError(
            f"Document path escapes SEC data directory: {relative_path}"
        ) from exc

    return candidate


def _calculate_file_metadata(path: Path) -> tuple[str, int]:
    """Calculate SHA-256 and file size."""
    digest = hashlib.sha256()

    with path.open("rb") as file:
        for chunk in iter(lambda: file.read(1024 * 1024), b""):
            digest.update(chunk)

    return digest.hexdigest(), path.stat().st_size


def build_document_catalog(
    raw_data_dir: Path,
    companies_config: Path,
) -> list[dict[str, Any]]:
    """Build one catalog record for every document in every SEC manifest."""
    company_lookup = load_company_lookup(companies_config)
    records = []

    for manifest_path in sorted(raw_data_dir.rglob("manifest.json")):
        with manifest_path.open("r", encoding="utf-8") as file:
            manifest = json.load(file)

        cik = str(manifest["cik"]).zfill(10)
        company = company_lookup.get(cik, {})

        accession_number = manifest["accession_number"]
        primary_document = manifest.get("primary_document", "")

        for document in manifest.get("documents", []):
            filename = document.get("filename", "")
            document_type = document.get("type", "")
            description = document.get("description", "")

            is_primary = filename.lower() == primary_document.lower()

            classification = classify_document(
                filename=filename,
                document_type=document_type,
                description=description,
                is_primary=is_primary,
            )

            relative_path = document.get("storage_path") or (
                f"{cik}/{accession_number}/documents/{filename}"
            )

            file_error = None
            file_exists = False
            actual_sha256 = None
            actual_size_bytes = None

            try:
                document_path = _safe_document_path(
                    raw_data_dir,
                    relative_path,
                )

                file_exists = document_path.is_file()

                if file_exists:
                    actual_sha256, actual_size_bytes = (
                        _calculate_file_metadata(document_path)
                    )

            except ValueError as exc:
                file_error = str(exc)

            manifest_sha256 = document.get("sha256")
            manifest_size_bytes = document.get("size_bytes")

            if file_error:
                processing_status = "invalid_path"
                should_process = False
            elif not file_exists:
                processing_status = "missing_file"
                should_process = False
            else:
                processing_status = classification["processing_status"]
                should_process = classification["should_process"]

            sha256_matches_manifest = None

            if file_exists and manifest_sha256:
                sha256_matches_manifest = (
                    actual_sha256 == manifest_sha256
                )

            records.append({
                "ticker": company.get("ticker"),
                "company_name": company.get("company_name"),
                "cik": cik,
                "accession_number": accession_number,
                "form": manifest.get("form"),
                "filing_date": manifest.get("filing_date"),
                "report_date": manifest.get("report_date"),
                "retrieved_at": manifest.get("retrieved_at"),
                "manifest_path": str(
                    manifest_path.relative_to(raw_data_dir)
                ),
                "filename": filename,
                "document_type": document_type,
                "description": description,
                "source_url": document.get("source_url"),
                "storage_path": relative_path,
                "is_primary": is_primary,
                "skipped": document.get("skipped", False),
                "file_exists": file_exists,
                "file_error": file_error,
                "sha256": actual_sha256 or manifest_sha256,
                "manifest_sha256": manifest_sha256,
                "sha256_matches_manifest": sha256_matches_manifest,
                "size_bytes": actual_size_bytes or manifest_size_bytes,
                "manifest_size_bytes": manifest_size_bytes,
                "actual_size_bytes": actual_size_bytes,
                "relevance_category": classification[
                    "relevance_category"
                ],
                "processing_status": processing_status,
                "should_process": should_process,
                "classification_reason": classification[
                    "classification_reason"
                ],
            })

    return records


def write_document_catalog(
    records: list[dict[str, Any]],
    output_path: Path,
) -> None:
    """Write catalog records to a Parquet file."""
    if not records:
        raise ValueError(
            "No SEC documents found. Catalog was not written."
        )

    output_path.parent.mkdir(parents=True, exist_ok=True)

    table = pa.Table.from_pylist(records)
    pq.write_table(table, output_path, compression="snappy")
