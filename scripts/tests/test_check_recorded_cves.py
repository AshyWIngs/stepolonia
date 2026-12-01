import importlib.util
import io
import json
import unittest
from datetime import UTC, datetime
from pathlib import Path
from unittest.mock import patch

SPEC = importlib.util.spec_from_file_location(
    "check_recorded_cves", Path(__file__).resolve().parents[1] / "check_recorded_cves.py"
)
cves = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(cves)

IMAGE = "sp-postgres:stage0"
NOW = datetime(2026, 12, 1, 12, tzinfo=UTC)
THRESHOLD_ERROR = "[0003] ERROR discovered vulnerabilities at or above the severity threshold"


class RecordedCVEExceptionTest(unittest.TestCase):
    def setUp(self):
        self.finding = {
            "vulnerability": {
                "id": "CVE-2026-107493", "namespace": "alpine:distro:alpine:3.24",
                "severity": "High", "fix": {"state": "not-fixed", "versions": []},
            },
            "artifact": {
                "type": "apk", "name": "libssl3", "version": "3.5.9-r2",
                "purl": "pkg:apk/alpine/libssl3@3.5.9-r2",
                "locations": [{"path": "/lib/libssl.so.3", "accessPath": "/lib/libssl.so.3"}],
            },
        }
        self.report = {
            "matches": [self.finding],
            "descriptor": {"db": {"status": {"valid": True, "built": "2026-12-01T06:28:10Z"}}},
            "source": {"target": {"tags": [IMAGE], "os": "linux", "architecture": "amd64"}},
        }
        # Standalone fixture digest. The actual five reports are identified separately in production.
        fixture_digest = "4afb281cd7681ab9c72b9f0700ca387e37360ca58e54bb288873f6fd1d8a15b8"
        digest_patch = patch.dict(cves.ACCEPTED_BY_IMAGE, {IMAGE: fixture_digest})
        digest_patch.start()
        self.addCleanup(digest_patch.stop)

    def accepted(self, *, now=NOW, diagnostics=THRESHOLD_ERROR):
        return cves.accepted_report(image=IMAGE, report_stream=io.StringIO(json.dumps(self.report)),
                                    diagnostic_stream=io.StringIO(diagnostics), now=now)

    def test_matching_report_requires_valid_database_and_clean_threshold_exit(self):
        self.assertTrue(self.accepted())
        self.assertFalse(self.accepted(diagnostics=f"{THRESHOLD_ERROR}\nERROR database update failed"))
        for built in ("2026-11-28T11:59:59Z", "2026-12-01T12:00:01Z"):
            with self.subTest(built=built):
                self.report["descriptor"]["db"]["status"]["built"] = built
                self.assertFalse(self.accepted())

    def test_a_new_or_changed_blocking_finding_rejects_the_report(self):
        for severity in ("High", "Critical", "Hgh", None):
            with self.subTest(severity=severity):
                self.report["matches"] = [self.finding, {
                    **self.finding, "vulnerability": {"id": "CVE-2026-999999", "severity": severity,
                                                       "namespace": "other", "fix": {}},
                }]
                self.assertFalse(self.accepted())
        self.report["matches"] = [self.finding]
        self.finding["artifact"]["version"] = "3.5.9-r3"
        self.assertFalse(self.accepted())

    def test_wrong_image_platform_or_expired_exception_is_rejected(self):
        target = self.report["source"]["target"]
        target["architecture"] = "arm64"
        self.assertFalse(self.accepted())
        target.update(architecture="amd64", tags=["sp-quality-python:verify"])
        self.assertFalse(self.accepted())
        target["tags"] = [IMAGE]
        self.report["descriptor"]["db"]["status"]["built"] = "2026-12-07T12:00:00Z"
        self.assertTrue(self.accepted(now=datetime(2026, 12, 7, 18, 59, 59, tzinfo=UTC)))
        self.assertFalse(self.accepted(now=datetime(2026, 12, 7, 19, tzinfo=UTC)))

    def test_only_the_scoped_pr_context_is_authorized(self):
        approved = {
            "VERIFY_ACCEPT_RECORDED_FINDINGS": "1", "GITHUB_EVENT_NAME": "pull_request",
            "GITHUB_REPOSITORY": "AshyWIngs/stepolonia", "GITHUB_BASE_REF": "main",
            "GITHUB_REF": "refs/pull/64/merge",
        }
        self.assertTrue(cves.authorized_pr(approved))
        for field in approved:
            with self.subTest(field=field):
                self.assertFalse(cves.authorized_pr({**approved, field: ""}))
