-- +goose Up
-- Composite foreign keys need a unique key on (household_id, id) in the
-- table they point at. categories has one since 00004; accounts get theirs
-- here.
ALTER TABLE financial_accounts
  ADD CONSTRAINT financial_accounts_household_id_id_key UNIQUE (household_id, id);

-- Expenses and income. amount_cents is signed: negative is money out
-- (expenses), positive is money in (income, and refunds on an expense
-- category). The API sets the sign from the category's kind.
--
-- household_id has no ON DELETE CASCADE on purpose: deleting a household
-- must fail rather than wipe its financial history. The composite foreign
-- keys make the database refuse a category or account from another
-- household, not only the service.
CREATE TABLE transactions (
  id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id            UUID NOT NULL REFERENCES households(id),
  occurred_on             DATE NOT NULL,
  amount_cents            BIGINT NOT NULL CHECK (amount_cents <> 0),
  category_id             UUID NOT NULL,
  account_id              UUID NOT NULL,
  description             TEXT NOT NULL DEFAULT '' CHECK (length(description) <= 120),
  notes                   TEXT NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
  original_cents          BIGINT CHECK (original_cents > 0),   -- optional price before discount, positive
  recurring_occurrence_id UUID,      -- FK added in 026
  created_by              UUID REFERENCES users(id),
  created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
  FOREIGN KEY (household_id, category_id) REFERENCES categories(household_id, id),
  FOREIGN KEY (household_id, account_id) REFERENCES financial_accounts(household_id, id)
);
CREATE INDEX transactions_household_date_idx ON transactions(household_id, occurred_on DESC, id DESC);
CREATE INDEX transactions_category_date_idx  ON transactions(household_id, category_id, occurred_on);

-- +goose Down
DROP TABLE transactions;
ALTER TABLE financial_accounts DROP CONSTRAINT financial_accounts_household_id_id_key;
