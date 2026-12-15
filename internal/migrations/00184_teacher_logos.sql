-- +goose Up
-- A Teacher's School logo (spec #662): one image per account, kept in the store (ADR 0008) under storage_key with the
-- content_type it was validated as, served only through the app to its owner. It is kept with the Teacher's Folder files and
-- does not count against the Storage allowance. A row has no profile behind it, as the Admin has none. Replacing or removing
-- the logo, or deleting the account, queues its file for deletion from the store.
CREATE TABLE teacher_logos (
	learner_id   bigint PRIMARY KEY REFERENCES learners ON DELETE CASCADE,
	storage_key  text NOT NULL UNIQUE,
	content_type text NOT NULL
);
CREATE TRIGGER teacher_logos_deleted AFTER DELETE ON teacher_logos
	FOR EACH ROW EXECUTE FUNCTION queue_stored_file_deletion();

-- +goose Down
DROP TABLE teacher_logos;
