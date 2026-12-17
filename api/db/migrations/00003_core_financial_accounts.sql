-- +goose Up
CREATE TYPE financial_account_type AS ENUM ('checking', 'savings', 'credit_card', 'cash', 'other');

-- Accounts are labels only in iteration 1: no balance columns on purpose.
-- Iteration 2 adds opening_balance_cents and transfers in a new migration.
-- Never store a full account number; last4 only tells two cards apart.
CREATE TABLE financial_accounts (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id UUID NOT NULL REFERENCES households(id),
  name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
  type         financial_account_type NOT NULL,
  last4        TEXT CHECK (last4 ~ '^[0-9]{4}$'),
  currency     CHAR(3) NOT NULL DEFAULT 'USD',
  sort_order   INT NOT NULL DEFAULT 0,
  archived_at  TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX financial_accounts_household_idx ON financial_accounts(household_id);
CREATE UNIQUE INDEX financial_accounts_name_uniq
  ON financial_accounts(household_id, lower(name)) WHERE archived_at IS NULL;

-- +goose Down
DROP TABLE financial_accounts;
DROP TYPE financial_account_type;
