#!/usr/bin/env python3
"""Check a Groundwork audit export on your own computer, without the Groundwork server.

    python verify_export.py groundwork-<parcel>-audit.json
    python verify_export.py groundwork-<parcel>-audit.json --kept <fingerprint you saved earlier>

For every sealed record it recomputes the SHA-256 fingerprint of the record's exact text,
checks the record's frozen boundary and methodology manifest against the fingerprints sealed
in that text, and follows the chain from record #1 to the head. With --kept it also confirms
that a fingerprint you saved earlier is still in the chain, which catches a history rewritten
by whoever controls the database.

Needs only Python 3.8 or later; no packages to install. Exit code 0 means every check passed,
1 means problems were found, 2 means the file could not be read as an audit export.
"""

import argparse
import hashlib
import json
import re
import sys

EXPORT_FORMAT = "groundwork-audit-export-v1"
GENESIS = "0" * 64
HEX64 = re.compile(r"^[0-9a-f]{64}$")


def sha256_hex(data):
    return hashlib.sha256(data).hexdigest()


def parse_record_text(text):
    lines = text.split("\n")
    fields = {}
    for line in lines[1:]:
        key, sep, value = line.partition("=")
        if sep:
            fields.setdefault(key, []).append(value)
    return lines[0], fields


def one(fields, key):
    values = fields.get(key)
    return values[0] if values and len(values) == 1 else None


def manifest_slug(manifest):
    for line in (manifest or "").split("\n"):
        if line.startswith("slug="):
            return line[len("slug="):]
    return "?"


def check_record(record, parcel_id, manifests):
    problems = []
    text = record["record_text"]
    if not isinstance(text, str) or not text:
        return ["the record text is missing"], {}

    if not HEX64.match(record.get("record_hash") or ""):
        problems.append("the record fingerprint is not a 64-character hex SHA-256")
    elif sha256_hex(text.encode("utf-8")) != record["record_hash"]:
        problems.append("the record text does not match its fingerprint (changed after sealing)")

    header, fields = parse_record_text(text)
    if header != "groundwork-snapshot-v%d" % record["record_format"]:
        problems.append("the record text's format line (%r) does not match record_format %d"
                        % (header, record["record_format"]))
    if one(fields, "parcel_id") != parcel_id:
        problems.append("the record names a different parcel")
    if one(fields, "methodology_id") != record["methodology_id"]:
        problems.append("the record names a different methodology than the export lists")
    if one(fields, "prev") != record["prev_record_hash"]:
        problems.append("the link sealed in the record text differs from prev_record_hash")

    sealed_geometry = one(fields, "geometry_ewkb_sha256")
    try:
        geometry = bytes.fromhex(record.get("geometry_ewkb_hex") or "")
    except ValueError:
        geometry = None
    if sealed_geometry is None:
        problems.append("the record text has no boundary fingerprint")
    elif not geometry or sha256_hex(geometry) != sealed_geometry:
        problems.append("the boundary in the export does not match the one sealed in the record")

    sealed_manifest = one(fields, "manifest_sha256")
    if sealed_manifest is not None:
        manifest = manifests.get(record["methodology_id"])
        if manifest is None:
            problems.append("the methodology manifest is missing from the export")
        elif sha256_hex(manifest.encode("utf-8")) != sealed_manifest:
            problems.append("the methodology manifest does not match the one sealed in the record")

    return problems, fields


def verify(export, kept):
    if export.get("format") != EXPORT_FORMAT:
        raise ValueError("not a %s file (format is %r)" % (EXPORT_FORMAT, export.get("format")))

    parcel = export["parcel"]
    manifests = export.get("manifests") or {}
    records = export.get("records") or []
    head = export.get("chain_head")

    print("Parcel:    %s (%s)" % (parcel["name"], parcel["short_id"]))
    print("Exported:  %s" % export["exported_at"])
    print("Records:   %d" % len(records))
    print()

    problems = 0
    expected_seq = 0
    expected_prev = GENESIS
    legacy = 0
    artifacts = 0
    positions = {}

    for record in records:
        expected_seq += 1
        number = record["parcel_seq"] if record["parcel_seq"] is not None else expected_seq
        found, fields = check_record(record, parcel["id"], manifests)

        if record["parcel_seq"] is None:
            legacy += 1
        else:
            if record["parcel_seq"] != expected_seq:
                found.append("numbered #%d where #%d was expected (a record is missing or extra)"
                             % (record["parcel_seq"], expected_seq))
                expected_seq = record["parcel_seq"]
            if record["prev_record_hash"] != expected_prev:
                found.append("does not link to the record before it")

        expected_prev = record["record_hash"]
        positions.setdefault(record["record_hash"], number)
        artifacts += len(fields.get("artifact", []))

        slug = manifest_slug(manifests.get(record["methodology_id"]))
        period = "%s to %s" % (one(fields, "date_start") or "?", one(fields, "date_end") or "?")
        status = "ok" if not found else "PROBLEM"
        print("  #%-4d %-10s %-22s %-25s %s" % (number, record["short_id"], slug, period, status))
        for problem in found:
            print("          - %s" % problem)
        problems += len(found)

    print()
    if head is None:
        if records:
            print("Chain head: missing from the export")
            problems += 1
        else:
            print("Chain head: none (nothing sealed yet)")
    elif head["seq"] != expected_seq or head["hash"] != expected_prev:
        print("Chain head: #%d %s" % (head["seq"], head["hash"]))
        print("          - does not match the last record (records removed from the end, "
              "or the head was altered)")
        problems += 1
    else:
        print("Chain head: #%d %s" % (head["seq"], head["hash"]))

    if kept:
        kept = kept.strip().lower()
        if kept in positions:
            print("Kept fingerprint: found at record #%d" % positions[kept])
        else:
            print("Kept fingerprint: NOT in this chain. Either the history up to it was "
                  "rewritten, or it belongs to another parcel.")
            problems += 1

    print()
    if legacy:
        print("Note: %d record(s) were sealed before per-parcel chains. Their contents are "
              "checked here; their links point across parcels, so only the server's "
              "full-chain check covers those." % legacy)
    if artifacts:
        print("Note: %d file fingerprint(s) (e.g. map images) are sealed in the records. The "
              "files themselves aren't in this export, so they aren't rechecked here." % artifacts)
    if legacy or artifacts:
        print()

    if problems:
        print("RESULT: %d problem(s) found" % problems)
        return False
    print("RESULT: intact. All %d record(s) verify and the chain is unbroken." % len(records))
    return True


def main():
    parser = argparse.ArgumentParser(description="Check a Groundwork audit export offline.")
    parser.add_argument("export", help="the downloaded audit export (.json)")
    parser.add_argument("--kept", metavar="FINGERPRINT",
                        help="a record or head fingerprint you saved earlier, to confirm it is "
                             "still in the chain")
    args = parser.parse_args()

    try:
        with open(args.export, encoding="utf-8") as f:
            export = json.load(f)
        ok = verify(export, args.kept)
    except KeyError as err:
        print("Could not check %s: the field %s is missing" % (args.export, err), file=sys.stderr)
        sys.exit(2)
    except (OSError, ValueError, TypeError) as err:
        print("Could not check %s: %s" % (args.export, err), file=sys.stderr)
        sys.exit(2)
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
