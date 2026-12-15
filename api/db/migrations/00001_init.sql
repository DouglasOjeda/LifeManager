-- +goose Up
-- citext goes in public so every schema can use it, including the
-- per test schemas that testutil creates (and drops) in parallel.
CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA public;

-- +goose Down
DROP EXTENSION IF EXISTS citext;
