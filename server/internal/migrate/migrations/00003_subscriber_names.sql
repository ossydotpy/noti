-- +goose Up
ALTER TABLE subscribers ADD COLUMN first_name TEXT;
ALTER TABLE subscribers ADD COLUMN last_name TEXT;

-- +goose Down
ALTER TABLE subscribers DROP COLUMN last_name;
ALTER TABLE subscribers DROP COLUMN first_name;
