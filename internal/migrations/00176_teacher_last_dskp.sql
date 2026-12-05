-- +goose Up
-- The DSKP a Teacher last made an RPH prompt from (spec #638), kept on their Teacher profile beside the last lesson details so
-- the RPH prompt page opens on it. Null means none yet, or that DSKP is gone: a deleted DSKP clears it. One since unpublished,
-- or an upload that is no longer the Teacher's to open, stays here and is skipped when the page chooses.
ALTER TABLE teacher_profiles ADD COLUMN last_dskp_id bigint REFERENCES dskps ON DELETE SET NULL;
CREATE INDEX teacher_profiles_last_dskp ON teacher_profiles (last_dskp_id);

-- +goose Down
DROP INDEX teacher_profiles_last_dskp;
ALTER TABLE teacher_profiles DROP COLUMN last_dskp_id;
