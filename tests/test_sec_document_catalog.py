import unittest

from infra_tracker.processing.classification.sec_documents import classify_document


class TestSECDocumentClassification(unittest.TestCase):

    def test_primary_document(self):
        result = classify_document(
            filename="duke-2025-10k.htm",
            is_primary=True,
        )
        self.assertEqual(result["relevance_category"], "primary_report")
        self.assertTrue(result["should_process"])

    def test_press_release(self):
        result = classify_document(
            filename="ex9901-pressreleaseq42025.htm",
            document_type="EX-99.1",
        )
        self.assertEqual(result["relevance_category"], "press_release")
        self.assertTrue(result["should_process"])

    def test_project_related(self):
        result = classify_document(
            filename="solar_generation_projects.htm",
            description="New solar generation facilities",
        )
        self.assertEqual(result["relevance_category"], "project_related")
        self.assertTrue(result["should_process"])

    def test_material_agreement(self):
        result = classify_document(
            filename="construction_contract.htm",
            document_type="EX-10.1",
        )
        self.assertEqual(result["relevance_category"], "material_agreement")
        self.assertFalse(result["should_process"])

    def test_administrative_exhibit(self):
        result = classify_document(
            filename="certification.htm",
            document_type="EX-31.1",
        )
        self.assertEqual(result["relevance_category"], "administrative")
        self.assertFalse(result["should_process"])

    def test_unclassified_document(self):
        result = classify_document(
            filename="miscellaneous_document.htm",
            document_type="EX-99.2",
        )
        self.assertEqual(result["relevance_category"], "other")
        self.assertFalse(result["should_process"])


if __name__ == "__main__":
    unittest.main()