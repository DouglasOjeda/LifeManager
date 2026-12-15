# 022: CSV import: upload, mapping and preview API

**Depends on:** 020
**Phase:** Budget

## Goal

Upload a bank CSV for one account, map its columns (date, amount, payee, memo), and get back a preview of parsed rows with errors and duplicates flagged. Nothing is written to `transactions` in this ticket. Saving happens in 023.

Every bank formats CSVs differently, so the mapping is saved per account and reused next time.

## Data model

Migration `00006_budget_imports.sql`:

```sql
-- +goose Up
CREATE TYPE import_status AS ENUM ('preview', 'committed', 'undone');

CREATE TABLE import_batches (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id    UUID NOT NULL REFERENCES households(id),
  account_id      UUID NOT NULL REFERENCES financial_accounts(id),
  filename        TEXT NOT NULL,
  file_sha256     TEXT NOT NULL,
  raw_csv         BYTEA NOT NULL,
  status          import_status NOT NULL DEFAULT 'preview',
  mapping         JSONB,
  row_count       INT NOT NULL DEFAULT 0,
  imported_count  INT NOT NULL DEFAULT 0,
  skipped_count   INT NOT NULL DEFAULT 0,
  created_by      UUID REFERENCES users(id),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  committed_at    TIMESTAMPTZ,
  undone_at       TIMESTAMPTZ
);
CREATE INDEX import_batches_household_idx ON import_batches(household_id, created_at DESC);

CREATE TABLE csv_import_profiles (
  account_id   UUID PRIMARY KEY REFERENCES financial_accounts(id),
  household_id UUID NOT NULL REFERENCES households(id),
  mapping      JSONB NOT NULL,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE transactions
  ADD CONSTRAINT transactions_import_batch_fk FOREIGN KEY (import_batch_id) REFERENCES import_batches(id);
CREATE UNIQUE INDEX transactions_import_hash_uniq
  ON transactions(account_id, import_hash) WHERE import_hash IS NOT NULL;

-- +goose Down
DROP INDEX transactions_import_hash_uniq;
ALTER TABLE transactions DROP CONSTRAINT transactions_import_batch_fk;
DROP TABLE csv_import_profiles;
DROP TABLE import_batches;
DROP TYPE import_status;
```

The raw CSV is kept in the DB (max 2 MB) so preview and commit can re-parse it without the client re-uploading, and so a bad import can be inspected later. This is fine at personal scale; attachments in S3 come later.

Preview batches older than 7 days are deleted by the hourly cleanup job from 007.

## Mapping JSON (Go struct `Mapping`, also the API shape)

```json
{
  "has_header": true,
  "skip_rows": 0,
  "date_column": 0,
  "date_format": "01/02/2006",
  "amount_mode": "single",
  "amount_column": 3,
  "debit_column": null,
  "credit_column": null,
  "negate": false,
  "payee_column": 2,
  "memo_column": null
}
```
- Columns are zero based indexes.
- `date_format` is one of a fixed list (Go layouts): `01/02/2006`, `1/2/2006`, `01/02/06`, `2006-01-02`, `01-02-2006`, `Jan 2, 2006`. The UI shows friendly labels.
- `amount_mode`: `single` (one signed column) or `debit_credit` (two unsigned columns: debit becomes negative, credit positive).
- `negate`: flip the sign of every row. Some credit card exports show purchases as positive.

## Shared money parser

Add `internal/platform/money/parse.go`: `ParseCents(s string) (int64, error)`. Strips `$`, commas, spaces; handles leading `-`, Unicode minus `−`, and parentheses for negatives; allows 0 to 2 decimals; rejects anything else. Works on the string, no floats. Table tests matching the TS `parseDollarsToCents` cases from 004.

## Endpoints (`/api/v1/budget/imports`)

| Method | Path | Role | Notes |
| --- | --- | --- | --- |
| POST | `/` | write | multipart form: `file`, `account_id`. Max 2 MB (`http.MaxBytesReader`). Returns batch summary + `columns` (header names or "Column 1..N"), `sample_rows` (first 10 raw rows), `suggested_mapping`, `already_imported` (see below). |
| POST | `/{id}/preview` | write | Body: `{"mapping": {...}}`. Returns parsed rows (below). Saves the mapping on the batch. |
| GET | `/` | any | History: batches with status, counts, filename, account, dates. Excludes raw CSV. |
| GET | `/{id}` | any | One batch summary. |

**Suggested mapping:** use the account's saved profile if it exists. Otherwise auto detect from header names (case insensitive): date from `date`, `posting date`, `transaction date`, `post date`; amount from `amount`; debit/credit from `debit`, `withdrawal`, `credit`, `deposit`; payee from `description`, `payee`, `name`, `merchant`; memo from `memo`, `notes`, `category` (bank category goes into memo). Detect the date format by trying each layout on the first 10 values.

**already_imported:** if a committed (not undone) batch with the same `file_sha256` exists for the same account, return its id and date so the UI can warn.

**Preview response:**
```json
{"rows": [
  {"row_number": 2, "posted_on": "2026-12-03", "amount_cents": -4512, "payee": "H-E-B #123", "memo": "",
   "status": "new", "error": null, "match_transaction_id": null}
 ],
 "summary": {"new": 40, "duplicate": 3, "possible_duplicate": 1, "error": 0}}
```

Row `status`:
- `error`: date or amount failed to parse, or amount is zero. `error` has a human message. `row_number` is the 1 based line in the file so Douglas can find it.
- `duplicate`: a transaction with the same `import_hash` already exists in this account (re-importing overlapping date ranges is normal; this makes it safe).
- `possible_duplicate`: no hash match, but a transaction in the same account with `import_hash IS NULL` (entered by hand) has the same amount and a date within 3 days. `match_transaction_id` points at it. This catches "I typed it in at the store, then imported the statement."
- `new`: everything else.

**import_hash:** `sha256(account_id | posted_on | amount_cents | normalized_payee | n)` hex, where `normalized_payee` is lowercased with whitespace collapsed, and `n` is 1 for the first occurrence of that (date, amount, payee) in the file, 2 for the second, and so on. The `n` makes two identical coffees on the same day both import, while re-importing the same file still matches both.

## Parsing details

- `encoding/csv` with `LazyQuotes = true`, `FieldsPerRecord = -1`, `TrimLeadingSpace = true`.
- Strip a UTF-8 BOM. Skip fully blank lines. Skip `skip_rows` lines before the header.
- Rows with fewer columns than needed are `error`, not a crash.
- Package layout: `internal/modules/budget/imports/` with `parse.go` (pure functions, no DB, heavy unit tests), `detect.go`, `hash.go`, `service.go`, `handlers.go`.

## Test fixtures

Create `internal/modules/budget/imports/testdata/` with small synthetic CSVs shaped like common US bank exports (made up data only, never real statements):
- `single_amount.csv` (Date, Description, Amount)
- `debit_credit.csv` (Posting Date, Description, Debit, Credit)
- `credit_card_positive_purchases.csv` (needs `negate`)
- `messy.csv` (BOM, blank lines, quoted commas in payee, a bad date row, `$1,234.56` and `(12.00)` amounts)

## Out of scope

Committing (023), UI (024), OFX/QFX files, auto categorization.

## Tests (required)

- Parser: every fixture parses to the expected rows; error rows reported with the right line number.
- Detection picks the right columns and date format for each fixture.
- Hash: same input same hash; identical rows in one file get different `n`.
- Duplicate and possible duplicate classification against seeded transactions.
- 2 MB limit returns 400; non CSV garbage returns 400 with a clear message, not 500.
- Cross household: cannot upload to another household's account, cannot preview another household's batch.
- Viewer 403 on POST.
