-- +goose Up
-- A Teacher's state (spec #667) picks their Takwim's group; null until they choose one. It is a state key of the takwim package.
ALTER TABLE teacher_profiles ADD COLUMN state text;

-- My schedule is versioned by the date of the first school day of the School week a change takes effect from: a row here is
-- one version, and its Slots below it. A version may have no Slots (a Teacher removed the last one), which is why it has a
-- row of its own. The Slots of a week are those of the latest version at or before it.
CREATE TABLE teacher_schedules (
    learner_id bigint NOT NULL REFERENCES learners ON DELETE CASCADE,
    from_date  date NOT NULL,
    PRIMARY KEY (learner_id, from_date)
);

-- A Slot is one lesson: a weekday (0 is Sunday), a start and end in minutes after midnight, a subject and a year from the
-- Teacher profile, its classes as typed names joined by ", " and optionally a number of murid. ref names a Slot across
-- versions, so a page opened before another change still finds it.
CREATE SEQUENCE teacher_slot_refs;
CREATE TABLE teacher_slots (
    learner_id bigint NOT NULL,
    from_date  date NOT NULL,
    ref        bigint NOT NULL,
    weekday    smallint NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    start_min  smallint NOT NULL CHECK (start_min BETWEEN 0 AND 1439),
    end_min    smallint NOT NULL CHECK (end_min BETWEEN 1 AND 1439),
    subject    text NOT NULL CHECK (subject <> ''),
    year       text NOT NULL CHECK (year <> ''),
    classes    text NOT NULL CHECK (classes <> ''),
    murid      smallint CHECK (murid > 0),
    PRIMARY KEY (learner_id, from_date, ref),
    FOREIGN KEY (learner_id, from_date) REFERENCES teacher_schedules ON DELETE CASCADE,
    CHECK (end_min > start_min)
);

-- +goose Down
DROP TABLE teacher_slots;
DROP SEQUENCE teacher_slot_refs;
DROP TABLE teacher_schedules;
ALTER TABLE teacher_profiles DROP COLUMN state;
