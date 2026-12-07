-- +goose Up
ALTER TABLE templates ADD COLUMN description TEXT;

-- +goose Down
ALTER TABLE templates DROP COLUMN description;
