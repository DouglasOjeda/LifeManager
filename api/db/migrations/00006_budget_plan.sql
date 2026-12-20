-- +goose Up
-- The yearly plan: a planned amount per subcategory per month, or one
-- yearly amount (month NULL) for subcategories planned yearly. Which rows
-- count depends on the subcategory's current plan_period; rows of the other
-- shape stay harmlessly until the next PUT for that subcategory replaces
-- them. Amounts are always positive: for income subcategories they mean
-- expected income.
--
-- household_id has no ON DELETE CASCADE on purpose (see ARCHITECTURE.md
-- "Household foreign keys"). The composite foreign key makes the database
-- refuse a subcategory from another household. Parents are never planned;
-- the service refuses them.
CREATE TABLE plan_amounts (
  household_id  UUID NOT NULL REFERENCES households(id),
  year          SMALLINT NOT NULL CHECK (year BETWEEN 2000 AND 2100),
  category_id   UUID NOT NULL,
  month         SMALLINT CHECK (month BETWEEN 1 AND 12),   -- NULL = yearly amount
  planned_cents BIGINT NOT NULL CHECK (planned_cents >= 0),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  FOREIGN KEY (household_id, category_id) REFERENCES categories(household_id, id)
);
-- Also the index for reading a household's year.
CREATE UNIQUE INDEX plan_amounts_uniq
  ON plan_amounts(household_id, year, category_id, COALESCE(month, 0));

-- +goose Down
DROP TABLE plan_amounts;
