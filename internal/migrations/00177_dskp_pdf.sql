-- +goose Up
-- A Teacher's uploaded DSKP PDF is kept in their Folder as a backup (spec #644), in the store (ADR 0008) under storage_key and
-- served only through the app to the Teacher and the Admin. Null means none is kept: the Admin's own uploads, the library's, and
-- every DSKP uploaded before this. Kept PDFs do not count against the Storage allowance. Deleting the DSKP, by hand or by
-- cascade, queues its file for deletion from the store.
ALTER TABLE dskps ADD COLUMN storage_key text UNIQUE;
CREATE TRIGGER dskps_deleted AFTER DELETE ON dskps
	FOR EACH ROW WHEN (OLD.storage_key IS NOT NULL) EXECUTE FUNCTION queue_stored_file_deletion();

-- +goose Down
DROP TRIGGER dskps_deleted ON dskps;
ALTER TABLE dskps DROP COLUMN storage_key;
