-- +goose Up
CREATE TYPE category_kind AS ENUM ('expense', 'income');
CREATE TYPE plan_period AS ENUM ('monthly', 'yearly');

-- Two levels only. Parents are seeded per household and fixed (renamable,
-- never created or deleted through the API); they have a slug. Subcategories
-- belong to a parent and have no slug. Expenses and plans point at
-- subcategories.
CREATE TABLE categories (
  id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  household_id UUID NOT NULL REFERENCES households(id),
  parent_id    UUID,
  slug         TEXT,                 -- stable key for fixed parents: 'food', 'housing', ... NULL for subcategories
  name         TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 40),
  kind         category_kind NOT NULL,
  plan_period  plan_period NOT NULL DEFAULT 'monthly',  -- only meaningful on subcategories
  sort_order   INT NOT NULL DEFAULT 0,
  archived_at  TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK ((parent_id IS NULL) = (slug IS NOT NULL)),    -- parents have a slug, subcategories do not
  -- The parent must be in the same household. The composite key makes the
  -- database refuse a cross household parent, not only the service. Tables
  -- that point at a category (transactions, plans, recurring) reference
  -- (household_id, id) the same way. Its index also serves lookups by
  -- household, so there is no separate household_id index.
  UNIQUE (household_id, id),
  FOREIGN KEY (household_id, parent_id) REFERENCES categories(household_id, id)
);
CREATE UNIQUE INDEX categories_parent_slug_uniq ON categories(household_id, slug) WHERE slug IS NOT NULL;
-- Two parents with one name would show as two identical rows in the month
-- view.
CREATE UNIQUE INDEX categories_parent_name_uniq
  ON categories(household_id, lower(name)) WHERE parent_id IS NULL;
CREATE UNIQUE INDEX categories_sub_name_uniq
  ON categories(household_id, parent_id, lower(name)) WHERE parent_id IS NOT NULL AND archived_at IS NULL;

-- +goose Down
DROP TABLE categories;
DROP TYPE plan_period;
DROP TYPE category_kind;
