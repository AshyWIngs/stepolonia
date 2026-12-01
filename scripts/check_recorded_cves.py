"""Check the temporary PR 64 exception against Verify run 46661266997."""

import hashlib
import json
import os
import re
import sys
from datetime import UTC, datetime, timedelta

# These digests cover CVE-2026-107493, CVE-2026-107494, CVE-2026-121482,
# CVE-2026-124709 and CVE-2026-84786 for both libcrypto3 and libssl3.
ALPINE_FINDINGS = "c0e9ce5bd42cd5a5642c348b6dbd20ff0f92a44c55db9657f7594b5a406f12dd"
DHI_FINDINGS = "f817890024d653b6e633c645ba54c7fb863e6d1dbd8c9981bbbc14dbbc7bdcc8"
ACCEPTED_BY_IMAGE = {
    "sp-postgres:stage0": ALPINE_FINDINGS,
    "sp-postgres-init:stage0": ALPINE_FINDINGS,
    "sp-quality-go:verify": ALPINE_FINDINGS,
    "sp-quality-npm:verify": DHI_FINDINGS,
    "sp-quality-web:verify": DHI_FINDINGS,
}
# December 8 at 00:00 in Asia/Almaty.
EXPIRES_AT = datetime(2026, 12, 7, 19, tzinfo=UTC)


def finding_identity(match):
    vulnerability = match["vulnerability"]
    package = match["artifact"]
    paths = sorted((location["path"], location["accessPath"]) for location in package["locations"])
    fields = [
        vulnerability["id"], vulnerability["namespace"], vulnerability["severity"], vulnerability["fix"],
        package["type"], package["name"], package["version"], package["purl"], paths,
    ]
    return json.dumps(fields, sort_keys=True, separators=(",", ":"))


def accepted_report(image, report_stream, diagnostic_stream, now):
    if now >= EXPIRES_AT or image not in ACCEPTED_BY_IMAGE:
        return False
    if not re.fullmatch(r"\[\d+\] ERROR discovered vulnerabilities at or above the severity threshold",
                        diagnostic_stream.read().strip()):
        return False
    report = json.load(report_stream)
    database = report["descriptor"]["db"]["status"]
    target = report["source"]["target"]
    if database["valid"] is not True or target["tags"] != [image]:
        return False
    if (target["os"], target["architecture"]) != ("linux", "amd64"):
        return False
    age = now - datetime.fromisoformat(database["built"])
    if not timedelta(0) <= age <= timedelta(hours=72):
        return False
    selected = []
    for match in report["matches"]:
        severity = match["vulnerability"]["severity"]
        if severity == "High":
            selected.append(finding_identity(match))
        elif severity not in ("Unknown", "Negligible", "Low", "Medium"):
            return False
    digest = hashlib.sha256("\n".join(sorted(selected)).encode()).hexdigest()
    return digest == ACCEPTED_BY_IMAGE[image]


def authorized_pr(environment):
    return (
        environment.get("VERIFY_ACCEPT_RECORDED_FINDINGS") == "1"
        and environment.get("GITHUB_EVENT_NAME") == "pull_request"
        and environment.get("GITHUB_REPOSITORY") == "AshyWIngs/stepolonia"
        and environment.get("GITHUB_BASE_REF") == "main"
        and environment.get("GITHUB_REF") == "refs/pull/64/merge"
    )


def main():
    if len(sys.argv) != 2 or not authorized_pr(os.environ):
        return 1
    try:
        with os.fdopen(3, encoding="utf-8") as diagnostics:
            accepted = accepted_report(sys.argv[1], sys.stdin, diagnostics, datetime.now(UTC))
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(f"Cannot validate the recorded CVE report: {error}", file=sys.stderr)
        return 1
    return 0 if accepted else 1


if __name__ == "__main__":
    sys.exit(main())
