-- +goose Up
-- A Manual Certificate (ADR 0033) belongs to a Live Course and holds a typed name and IC, with no Learner: its learner_id is
-- null. certificates_one_valid keeps one valid Certificate per Learner and Course, and a null learner_id never matches in it,
-- so this index does the same for an IC: one valid Manual Certificate per IC and Course.
ALTER TABLE certificates ALTER COLUMN learner_id DROP NOT NULL;
CREATE UNIQUE INDEX certificates_one_valid_manual ON certificates (course_id, learner_ic)
    WHERE revoked_at IS NULL AND learner_id IS NULL;

-- +goose Down
DROP INDEX certificates_one_valid_manual;
DELETE FROM certificates WHERE learner_id IS NULL;
ALTER TABLE certificates ALTER COLUMN learner_id SET NOT NULL;
