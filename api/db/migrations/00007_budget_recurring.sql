-- +goose Up
-- Recurring expenses (and income): a rule says what to add and when, and
-- each due date gets one occurrence row. An auto rule's occurrence is
-- confirmed at once with its transaction; a confirm rule's waits as
-- pending until someone confirms or skips it.
--
-- household_id has no ON DELETE CASCADE on purpose (see ARCHITECTURE.md
-- "Household foreign keys"). Every reference to another user data row is a
-- composite foreign key, so the database refuses one into another
-- household.
CREATE TYPE recurring_cadence AS ENUM ('monthly', 'yearly');
CREATE TYPE recurring_mode AS ENUM ('auto', 'confirm');
CREATE TYPE occurrence_status AS ENUM ('pending', 'confirmed', 'skipped');

CREATE TABLE recurring_rules (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id  UUID NOT NULL REFERENCES households(id),
  name          TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 60),  -- becomes the description
  amount_cents  BIGINT NOT NULL CHECK (amount_cents > 0),            -- positive; sign from category kind
  category_id   UUID NOT NULL,
  account_id    UUID NOT NULL,
  cadence       recurring_cadence NOT NULL,
  day_of_month  SMALLINT NOT NULL CHECK (day_of_month BETWEEN 1 AND 31),  -- past the month end clamps
  month_of_year SMALLINT CHECK (month_of_year BETWEEN 1 AND 12),     -- required when yearly
  mode          recurring_mode NOT NULL DEFAULT 'confirm',
  starts_on     DATE NOT NULL,
  ends_on       DATE,
  paused_at     TIMESTAMPTZ,
  -- Set by an edit: the schedule adds nothing before this date, so moving
  -- the day (or month, or cadence) never adds a second entry to a month or
  -- year that already has one.
  schedule_from DATE,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK ((cadence = 'yearly') = (month_of_year IS NOT NULL)),
  CHECK (ends_on IS NULL OR ends_on >= starts_on),
  UNIQUE (household_id, id),
  FOREIGN KEY (household_id, category_id) REFERENCES categories(household_id, id),
  FOREIGN KEY (household_id, account_id) REFERENCES financial_accounts(household_id, id)
);

-- transactions needs a unique key on (household_id, id) so occurrences can
-- point at their transaction with a composite foreign key.
ALTER TABLE transactions
  ADD CONSTRAINT transactions_household_id_id_key UNIQUE (household_id, id);

-- One row per rule and due date; the unique key is what makes generation
-- safe to run twice or at the same time. Deleting a rule deletes its
-- occurrences; the transactions they created stay, unlinked.
CREATE TABLE recurring_occurrences (
  id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id   UUID NOT NULL REFERENCES households(id),
  rule_id        UUID NOT NULL,
  due_on         DATE NOT NULL,
  status         occurrence_status NOT NULL,
  transaction_id UUID,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  resolved_at    TIMESTAMPTZ,
  UNIQUE (rule_id, due_on),
  UNIQUE (household_id, id),
  FOREIGN KEY (household_id, rule_id) REFERENCES recurring_rules(household_id, id) ON DELETE CASCADE,
  -- The column list keeps household_id when the transaction is deleted.
  FOREIGN KEY (household_id, transaction_id) REFERENCES transactions(household_id, id)
    ON DELETE SET NULL (transaction_id)
);
CREATE INDEX recurring_occurrences_pending_idx ON recurring_occurrences(household_id, status) WHERE status = 'pending';

ALTER TABLE transactions ADD CONSTRAINT transactions_recurring_occurrence_fk
  FOREIGN KEY (household_id, recurring_occurrence_id) REFERENCES recurring_occurrences(household_id, id)
  ON DELETE SET NULL (recurring_occurrence_id);

-- +goose Down
ALTER TABLE transactions DROP CONSTRAINT transactions_recurring_occurrence_fk;
DROP TABLE recurring_occurrences;
ALTER TABLE transactions DROP CONSTRAINT transactions_household_id_id_key;
DROP TABLE recurring_rules;
DROP TYPE occurrence_status;
DROP TYPE recurring_mode;
DROP TYPE recurring_cadence;
