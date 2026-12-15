# 023: CSV import: commit, dedupe and undo API

**Depends on:** 022
**Phase:** Budget

## Goal

Write the previewed rows into `transactions` in one database transaction, skipping duplicates, save the mapping as the account's profile, and allow undoing a whole import.

## Endpoints (`/api/v1/budget/imports`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| POST | `/{id}/commit` | write | Body below. Batch must be in `preview` status (409 otherwise). |
| POST | `/{id}/undo` | write | Batch must be `committed`. Deletes its transactions. |

Commit body:
```json
{"mapping": {...}, "exclude_rows": [5, 9], "include_possible_duplicates": [12], "save_profile": true}
```

## Commit logic (`service.Commit`)

All inside one `pgx` transaction:

1. Lock the batch row (`SELECT ... FOR UPDATE`), check household and status.
2. Re-parse `raw_csv` with the given mapping (do not trust rows sent by the client).
3. Classify rows exactly like preview.
4. Insert rows where status is `new`, plus `possible_duplicate` rows whose row number is in `include_possible_duplicates`, minus any in `exclude_rows`. Skip `duplicate` and `error` rows always. Each inserted transaction gets `import_batch_id`, `import_hash`, `category_id = NULL`, `cleared = true`, `created_by`.
5. Use `INSERT ... ON CONFLICT (account_id, import_hash) WHERE import_hash IS NOT NULL DO NOTHING` as a final safety net against races, and count what actually got inserted.
6. Use `pgx.CopyFrom` or a batch insert if simple; a loop of inserts is fine for a few hundred rows. Measure: 1,000 rows should commit in under 1 second locally.
7. Update batch: `status = committed`, `committed_at`, `mapping`, `row_count`, `imported_count`, `skipped_count`.
8. If `save_profile`, upsert `csv_import_profiles` for the account.

Response: batch summary with counts.

## Undo logic

In one transaction: delete transactions with this `import_batch_id`, set batch `status = undone`, `undone_at`. Return how many were deleted. Edited transactions (category changed after import) are deleted too; the UI warns about this (024). Undone batches can not be re-committed; upload the file again instead (the duplicate check will treat everything as new since those rows are gone).

## Out of scope

Auto categorization on import (iteration 2), partial undo.

## Tests (required)

- Commit inserts the right rows and counts; second commit → 409.
- Importing the same file twice through two batches: second batch imports 0 (all duplicates).
- Overlapping files (Dec 1 to 15, then Dec 10 to 31) import each transaction exactly once.
- `exclude_rows` and `include_possible_duplicates` behave as described.
- Profile saved and returned as `suggested_mapping` on next upload for that account.
- Undo removes exactly that batch's rows; other manual and imported rows stay.
- Failure mid commit (simulate with a bad row that violates a constraint) rolls back everything.
- Cross household and viewer checks.

## Acceptance criteria

- [ ] All tests pass.
- [ ] Account balance reflects imported transactions immediately.
