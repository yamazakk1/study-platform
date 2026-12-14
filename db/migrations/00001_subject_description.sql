-- +goose Up
SET LOCAL lock_timeout = '3s';
SET LOCAL statement_timeout = '15s';
ALTER TABLE public.subjects ADD COLUMN IF NOT EXISTS description text;

-- +goose Down
ALTER TABLE public.subjects DROP COLUMN description;
