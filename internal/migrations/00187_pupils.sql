-- +goose Up
-- ADAM 6M's pupils (ADR 0037): a child in the programme, with no Account. Everything about one hangs off pupils and
-- goes with it. The Change history is the one other place their records reach, until erasing empties its lines.
CREATE TABLE pupils (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- the code A6M-<id> is made from it and not stored
    cohort_id bigint NOT NULL,
    track text NOT NULL GENERATED ALWAYS AS ('adam6m') STORED, -- so the foreign key below refuses an Academy Cohort
    school_id bigint NOT NULL REFERENCES schools (id),
    name text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 100),
    class text NOT NULL DEFAULT '' CHECK (char_length(class) <= 40),
    consent_on date NOT NULL,
    consent_form text NOT NULL,
    consent_research boolean NOT NULL,
    from_day int NOT NULL DEFAULT 1 CHECK (from_day BETWEEN 1 AND 90),
    left_day int CHECK (left_day BETWEEN from_day AND 90),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (cohort_id, track) REFERENCES cohorts (id, track)
);
CREATE INDEX pupils_cohort ON pupils (cohort_id, school_id);
CREATE INDEX pupils_school ON pupils (school_id);

CREATE TABLE pupil_days (
    pupil_id bigint NOT NULL REFERENCES pupils ON DELETE CASCADE,
    day int NOT NULL CHECK (day BETWEEN 1 AND 90),
    mark text NOT NULL CHECK (mark IN ('on_day', 'late', 'missed')),
    PRIMARY KEY (pupil_id, day)
);

-- The character indicators of a rubric. A later version of the rubric is new rows.
CREATE TABLE indicators (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    rubric_version int NOT NULL,
    position int NOT NULL,
    name_ms text NOT NULL,
    name_en text NOT NULL,
    UNIQUE (rubric_version, position)
);
INSERT INTO indicators (rubric_version, position, name_ms, name_en) VALUES
    (1, 1, 'Disiplin', 'Discipline'),
    (1, 2, 'Fokus', 'Focus'),
    (1, 3, 'Tanggungjawab', 'Responsibility'),
    (1, 4, 'Pengurusan masa', 'Time management'),
    (1, 5, 'Inisiatif diri', 'Self-initiative');

CREATE TABLE pupil_reports (
    pupil_id bigint NOT NULL REFERENCES pupils ON DELETE CASCADE,
    number int NOT NULL CHECK (number BETWEEN 0 AND 15), -- 0 is the character baseline
    observed_from date,
    assessed_on date,
    note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    action text NOT NULL DEFAULT '' CHECK (char_length(action) <= 2000),
    summary text NOT NULL DEFAULT '' CHECK (char_length(summary) <= 2000),
    achievements text NOT NULL DEFAULT '' CHECK (char_length(achievements) <= 2000),
    improvements text NOT NULL DEFAULT '' CHECK (char_length(improvements) <= 2000),
    suggestions text NOT NULL DEFAULT '' CHECK (char_length(suggestions) <= 2000),
    submitted_at timestamptz,
    PRIMARY KEY (pupil_id, number),
    CHECK (number = 0 OR (observed_from IS NULL AND assessed_on IS NULL)),
    CHECK (observed_from <= assessed_on),
    CHECK (number <> 0 OR submitted_at IS NULL OR (observed_from IS NOT NULL AND assessed_on IS NOT NULL))
);

CREATE TABLE pupil_report_indicators (
    pupil_id bigint NOT NULL,
    number int NOT NULL,
    indicator_id bigint NOT NULL REFERENCES indicators (id),
    cannot_assess boolean NOT NULL DEFAULT false,
    note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    PRIMARY KEY (pupil_id, number, indicator_id),
    FOREIGN KEY (pupil_id, number) REFERENCES pupil_reports ON DELETE CASCADE
);
CREATE INDEX pupil_report_indicators_indicator ON pupil_report_indicators (indicator_id);

-- The Change history stays append only, with one way through: once a pupil is deleted, a line about them may be
-- emptied. M1's trigger is per statement and cannot see the line, so UPDATE moves to a row trigger of its own.
DROP TRIGGER change_history_append_only ON change_history;
CREATE TRIGGER change_history_append_only BEFORE DELETE OR TRUNCATE ON change_history
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_history_change();

-- entity_id 0 is the line saying an erasure happened and the lines already emptied: no pupil has that id, and they are
-- never changed again.
-- +goose StatementBegin
CREATE FUNCTION refuse_history_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.entity IN ('pupil', 'pupil_day', 'pupil_report') AND OLD.entity_id <> 0
        AND NOT EXISTS (SELECT 1 FROM pupils WHERE id = OLD.entity_id)
        AND NEW.before IS NULL AND NEW.after IS NULL AND NEW.entity_id = 0
        AND to_jsonb(NEW) - '{before,after,entity_id}'::text[] = to_jsonb(OLD) - '{before,after,entity_id}'::text[]
    THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'change_history is append only';
END $$;
-- +goose StatementEnd
CREATE TRIGGER change_history_empty_only BEFORE UPDATE ON change_history
    FOR EACH ROW EXECUTE FUNCTION refuse_history_update();

-- +goose Down
DROP TRIGGER change_history_empty_only ON change_history;
DROP FUNCTION refuse_history_update();
DROP TRIGGER change_history_append_only ON change_history;
-- The pupils go with their tables, so their lines are emptied first: nothing could erase them afterwards, and a new
-- pupil could be given the same id.
UPDATE change_history SET before = NULL, after = NULL, entity_id = 0
    WHERE entity IN ('pupil', 'pupil_day', 'pupil_report') AND entity_id <> 0;
CREATE TRIGGER change_history_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON change_history
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_history_change();
DROP TABLE pupil_report_indicators;
DROP TABLE pupil_reports;
DROP TABLE indicators;
DROP TABLE pupil_days;
DROP TABLE pupils;
