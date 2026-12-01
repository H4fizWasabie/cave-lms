-- +goose Up
-- The site-wide Certificate background is gone (ADR 0034): every Certificate with no Design draws CAVELMS's own design.
-- The stored image stays in the object store, in case the coach's artwork is wanted for a Design.
ALTER TABLE certificate_settings DROP COLUMN background_key;

-- +goose Down
ALTER TABLE certificate_settings ADD COLUMN background_key text;
