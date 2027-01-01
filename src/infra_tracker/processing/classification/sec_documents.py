import re


ADMINISTRATIVE_EXHIBITS = {
    "EX-21",
    "EX-23",
    "EX-24",
    "EX-31",
    "EX-32",
}

PRESS_RELEASE_TERMS = (
    "press release",
    "pressrelease",
    "earnings release",
    "earningsrelease",
    "investor presentation",
    "investorpresentation",
)

PROJECT_TERMS = (
    "construction",
    "generation",
    "nuclear",
    "solar",
    "wind",
    "battery",
    "transmission",
    "pipeline",
    "lng",
    "capital investment",
    "capital expenditure",
    "renewable",
    "storage",
    "grid",
    "power plant",
    "generating station",
    "project",
    "facility",
    "infrastructure",
)

AGREEMENT_TERMS = (
    "agreement",
    "credit agreement",
    "purchase agreement",
    "construction agreement",
    "lease agreement",
    "contract",
)

ADMINISTRATIVE_TERMS = (
    "certification",
    "auditor",
    "consent",
    "power of attorney",
    "signature",
    "subsidiaries",
)


def _normalize(value: str | None) -> str:
    """Normalize metadata for case-insensitive classification."""
    return re.sub(r"\s+", " ", (value or "").lower()).strip()


def _contains_term(text: str, terms: tuple[str, ...]) -> bool:
    """Match terms without accidentally matching unrelated substrings."""
    for term in terms:
        normalized_term = _normalize(term)

        # Allow spaces, hyphens and underscores between words.
        pattern = re.escape(normalized_term)
        pattern = pattern.replace(r"\ ", r"[\s_-]+")

        if re.search(rf"(?<![a-z0-9]){pattern}(?![a-z0-9])", text):
            return True

    return False

def _contains_compact_term(text: str, terms: tuple[str, ...]) -> bool:
    compact_text = re.sub(r"[^a-z0-9]", "", text)

    return any(
        re.sub(r"[^a-z0-9]", "", term) in compact_text
        for term in terms
    )


def classify_document(
    filename: str,
    document_type: str = "",
    description: str = "",
    is_primary: bool = False,
) -> dict:
    """
    Classify an SEC filing document using its metadata.

    Returns:
        relevance_category
        processing_status
        should_process
        classification_reason
    """

    filename_normalized = _normalize(filename)
    document_type_normalized = _normalize(document_type).upper()
    base_document_type = document_type_normalized.split(".")[0]
    description_normalized = _normalize(description)

    combined_text = " ".join(
        (
            filename_normalized,
            description_normalized,
        )
    )

    # Primary filing documents should always be processed.
    if is_primary:
        return {
            "relevance_category": "primary_report",
            "processing_status": "pending",
            "should_process": True,
            "classification_reason": "Primary filing document",
        }

    # Administrative exhibits are excluded from project extraction.
    if base_document_type in ADMINISTRATIVE_EXHIBITS:
        return {
            "relevance_category": "administrative",
            "processing_status": "excluded",
            "should_process": False,
            "classification_reason": "Administrative SEC exhibit",
        }

    if base_document_type == "EX-10" or _contains_term(
            combined_text, AGREEMENT_TERMS
    ):
        return {
            "relevance_category": "administrative",
            "processing_status": "excluded",
            "should_process": False,
            "classification_reason": "Administrative document metadata",
        }

    # Material agreements require review before extraction.
    if document_type_normalized == "EX-10" or _contains_term(
        combined_text, AGREEMENT_TERMS
    ):
        return {
            "relevance_category": "material_agreement",
            "processing_status": "review",
            "should_process": False,
            "classification_reason": "Potentially material agreement or contract",
        }

    # Earnings releases and investor presentations are useful sources.
    if (
            _contains_term(combined_text, PRESS_RELEASE_TERMS)
            or _contains_compact_term(combined_text, PRESS_RELEASE_TERMS)
    ):
        return {
            "relevance_category": "press_release",
            "processing_status": "pending",
            "should_process": True,
            "classification_reason": "Press release or investor presentation",
        }

    # Infrastructure-related documents are candidates for extraction.
    if _contains_term(combined_text, PROJECT_TERMS):
        return {
            "relevance_category": "project_related",
            "processing_status": "pending",
            "should_process": True,
            "classification_reason": "Infrastructure-related metadata",
        }

    return {
        "relevance_category": "other",
        "processing_status": "review",
        "should_process": False,
        "classification_reason": "No matching classification terms",
    }