# How verification works

For auditors, buyers, lenders and anyone else asked to trust a Groundwork result. It explains what a sealed record is, how to check one, and what a passing check does and doesn't prove.

## A record is a fingerprinted statement

Each time Groundwork measures a parcel, the result is written down in a fixed text form when the measurement finishes, and the database computes a **SHA-256 fingerprint** (the *record hash*) of that text. Changing a single character, or a single digit of a single value, gives a completely different fingerprint.

A record (format v5) contains:

- **Where:** the parcel's boundary exactly as it was measured. The snapshot keeps its own frozen copy, so editing the parcel later never changes old records.
- **When:** the start and end dates of the period measured.
- **How:**
  - the methodology and its version;
  - the fingerprint of its published specification (the *manifest hash*);
  - the version of the worker code that computed it;
  - every setting used, including defaults.
- **From what:** every satellite image or daily dataset read, with the version its provider reported at the time.
- **The result:** every measured value, such as mean NDVI or rainfall as a percentage of normal, plus quality flags (for example, too few clear pixels) and the fingerprint of every file produced, such as the NDVI map image.
- **Sealing:** the exact time the record was sealed.
- **The link:** the fingerprint of the parcel's previous record.

Only finished measurements are sealed. A failed run leaves no record in the chain.

## Records form a chain

Each parcel has its own numbered chain: record #1, #2, #3 and so on. Every record includes the previous record's fingerprint, and the database remembers the chain's last position and fingerprint (the *head*). As a result:

- **Editing** a record changes its fingerprint, so it no longer matches its contents, and the next record no longer links to it.
- **Deleting** a record leaves a gap in the numbering and a broken link. Deleting the latest records leaves the head pointing past the end of the chain.
- **Inserting or reordering** records breaks the numbering and the links.

**Combined runs**, several methodologies measured for the same period (for example NDVI and rainfall for one season), are sealed once more as a set. That seal is one fingerprint over the period and every member's record, so an unfavourable member can't be dropped quietly later.

The database writes all of this itself, in triggers that run when a measurement finishes. Completed records, their values and their sources are frozen by further triggers. Neither the API nor the worker computes a fingerprint.

## How to check

On a parcel's page, the **Chain check** card has a **Recheck chain** button. It recomputes every record's fingerprint from what is stored now, follows the links from #1 to the head, and recomputes the seal of every combined run.

- **"All 12 records verify"**: nothing stored has changed since it was sealed, and no record is missing from the chain. The card also shows the head's position and fingerprint, which you can copy.
- **"N problems found"**: each problem names what failed. Click a record to open it.

| Problem | What it means |
|---|---|
| `record_hash does not match the stored contents` | Something in that record changed after it was sealed |
| `prev_record_hash does not match the parcel's previous record_hash` | The record before it was changed or removed, or records were reordered |
| `parcel_seq is X, expected Y (missing or extra record)` | A record is missing from the chain, or one was inserted |
| `parcel chain head does not match the parcel's last completed snapshot` | Records were removed from the end, or the head itself was altered |
| `group record_hash does not match its members` | A member of a combined run changed, or the run's seal was altered |

Each record's own page shows its number, fingerprint and the previous fingerprint under **Integrity**.

## What a passing check proves

**It proves:** every record is exactly as it was when sealed, and none has been removed from or added to the parcel's chain, according to the data stored now.

**It does not prove:**

- **That the measurement reflects the ground.** NDVI is a satellite estimate of vegetation, and CHIRPS rainfall describes an area of about 5.5 km around the parcel, not the parcel alone. The methodology and its sources are listed on every record so you can judge them.
- **That the boundary is the legal boundary.** Groundwork measures the boundary it was given and seals it. It doesn't check land titles.
- **That the database operator rewrote nothing.** The check runs on Groundwork's server against Groundwork's database. Someone with full control of that database could, in principle, rewrite an entire chain and recompute every fingerprint consistently, and the check would pass.

**Protecting yourself against that last case is simple: keep the head fingerprint.**
1. Copy it when you review a parcel, and put it in your report or an email.
2. Later, open that record number and compare its fingerprint with the one you kept.

If anything at or before that point was rewritten, the fingerprint won't match. You don't need to trust Groundwork for this; you only need the fingerprint you kept.

## Checking without Groundwork: the audit export

The chain check above runs on Groundwork's server. The audit export lets you run the same checks on your own computer instead.

**1. Download the export.** On the parcel's page, in the **Chain check** card, click **Download audit export**. You get one file, `groundwork-<parcel>-audit.json`, containing:
- every sealed record's exact text;
- the boundary each record was measured on;
- the specification of every methodology used;
- the chain head.

It is read in one consistent moment, so a record sealed during the download can't appear without the head moving with it.

**2. Run the checker.** Get [tools/verify_export.py](../tools/verify_export.py) from the Groundwork repository. It needs only Python 3.8 or later, with nothing to install. Read it first if you like; it is short.

```
python verify_export.py groundwork-<parcel>-audit.json
```

For every record it recomputes the fingerprint from the record's text, and checks the boundary and methodology specification against the fingerprints sealed in that text. It then follows the chain from #1 to the head. It prints one line per record and ends with `RESULT: intact` or the problems it found, with exit code 0 if everything passed and 1 if not.

**3. Compare with a fingerprint you kept.** This is the step that doesn't depend on trusting Groundwork:

```
python verify_export.py groundwork-<parcel>-audit.json --kept <fingerprint>
```

The script confirms that the fingerprint is still in the chain and says at which record. If anything at or before that point had been rewritten, even consistently, the fingerprint wouldn't be found.

**What the export doesn't contain:**
- **Files produced with a record**, such as the NDVI map image. Their fingerprints are sealed in the record, but the files themselves aren't in the export.
- **Links of records sealed before per-parcel chains.** These link into other parcels' records, so the script checks their contents but not their links.

The script reports both cases when they apply.

## The parcel report

The **Report** button on a parcel's page opens a printable page for a lender or reviewer. Print it, or save it as a PDF from the browser.

- **What it shows:** a plain sentence for each kind of analysis, the boundary, the vegetation and rainfall chart, and every sealed record with its fingerprint and the chain head.
- **Only sealed records:** the chain is checked first. The report won't render if the check fails, or if the number of records it lists differs from the number the check covered, so a record can't be silently left out.
- **To check a report:** ask the owner for the audit export, run the checker on it as described above, and confirm it reports the same chain head as the report. Keep that fingerprint to use with `--kept` later.
- **What it doesn't prove:** who owns the land, that the satellite and dataset readings are right on the ground, or anything about periods the owner didn't measure.

**Sharing it.** Under **Share with a lender** on the report page, **Create link** makes a public address (`/r/<token>`) that anyone can open without signing in. The link is pinned to the chain head at that moment:
- it shows only the records up to that head, so records sealed later don't change what the lender was shown;
- every time it opens, it rechecks the parcel's whole chain and confirms the pinned head is still in place, and says so at the top: **Verified: unchanged since it was shared**, or a warning;
- the printed page carries a QR code back to the link, so a paper copy can be rechecked in seconds;
- the owner can turn the link off; it then says so instead of showing the report.

The link's token is 24 random characters and is the only thing guarding it, so share it like a password-protected document. Shared pages ask search engines not to index them.

## For engineers: recomputing a record

- **Record text:** `snapshot_record_text(snapshot_id, completed_at, prev_record_hash)` in [migrations/016_artifacts.sql](../backend/go-api/migrations/016_artifacts.sql) defines the text, one `key=value` per line in a fixed order. Lists are sorted bytewise and numbers are rounded to 9 decimal places. The record hash is the lowercase hex SHA-256 of that text in UTF-8.
- **Older formats:** records keep the format they were sealed with (`record_format`), and the same function handles formats 1 to 5.
- **Group seals:** these are defined by `group_record_text` in [migrations/019_snapshot_groups.sql](../backend/go-api/migrations/019_snapshot_groups.sql).
- **Checks:**
  - `verify_parcel_chain(parcel_id)` checks one parcel's chain, and `verify_snapshot_group(group_id)` checks one group. `GET /parcels/{id}/verify` runs both, read-only.
  - `verify_snapshot_chain()` checks every parcel at once, for operators.
  - `GET /parcels/{id}/export` returns the audit export (format `groundwork-audit-export-v1`). [tools/verify_export.py](../tools/verify_export.py) repeats `verify_parcel_chain` on it, except for group seals, plus the boundary and manifest checks.
- **Records sealed before per-parcel chains** (migration 015) were linked in one global chain across all parcels. The parcel check still recomputes their contents, but their links are checked by `verify_snapshot_chain()`.

## Reviewing a claim

On the parcel page, grant access by auditor username and submit a statement. Each claim records the current chain sequence and hash. An auditor should compare that hash with the corresponding record in the audit download and consider only evidence through that position. Later snapshots remain visible. Each auditor can record one final verdict with reasons. The API rechecks the chain and pinned record before accepting it. Claims and verdicts are human judgments stored separately from sealed measurements. They are outside the chain and the public report.

## Keeping checkpoints outside the database

From backend/go-api with DATABASE_URL set, run these commands at successive intervals, changing the filenames each time.

    go run ./cmd/checkpoint -out first.json
    go run ./cmd/checkpoint -previous first.json -out second.json

Keep each file in restricted storage independent of the database. Retain the printed SHA-256 digest separately and verify the previous file against that trusted digest before using it. The manifest includes parcel UUIDs, sequence numbers and hashes. Publish only the digest if identifiers must remain private.

The command rechecks permanent parcel chains in a consistent database snapshot. It detects missing parcels, shorter histories and replaced records at saved positions while accepting later additions. Empty parcels are included. Expiring demo parcels are excluded. Run it from an external scheduler and alert on nonzero exit. Scheduling, publication and independent timestamping are deployment responsibilities.
