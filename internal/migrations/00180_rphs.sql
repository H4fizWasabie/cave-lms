-- +goose Up
-- An RPH (spec #662, ADR 0035) belongs to a Teacher and a date, and to the Slot it was written for: slot_ref names that Slot
-- across versions of My schedule, so a Slot has at most one RPH on a date. There is no foreign key to teacher_slots, which has
-- a row per version: an RPH stays on its day when its Slot is removed. The Slot's details are copied at write time (a
-- later change to My schedule never alters a written RPH), and so are the DSKP's own words for the standards, so it reads
-- the same after the DSKP is edited or replaced. dskp_id is the DSKP it was written from, null once that is gone; sp_codes are
-- the codes of the Standard Pembelajaran it was written from, comma-separated: the Next standard follows on from the
-- furthest of them in a DSKP's order, found by code so that a new edition of the DSKP keeps it. language is the DSKP's ('ms' or
-- 'en') and each KPM heading is its own column; the reflection is the Teacher's to type after the lesson. edited_at is null
-- until the Teacher edits the RPH.
CREATE TABLE rphs (
    learner_id            bigint NOT NULL REFERENCES learners ON DELETE CASCADE,
    on_date               date NOT NULL,
    slot_ref              bigint NOT NULL,
    start_min             smallint NOT NULL,
    end_min               smallint NOT NULL,
    subject               text NOT NULL,
    year                  text NOT NULL,
    classes               text NOT NULL,
    murid                 smallint,
    dskp_id               bigint REFERENCES dskps ON DELETE SET NULL,
    language              text NOT NULL CHECK (language IN ('ms', 'en')),
    sp_codes              text NOT NULL,
    topic                 text NOT NULL,
    standard_kandungan    text NOT NULL,
    standard_pembelajaran text NOT NULL,
    objectives            text NOT NULL,
    success_criteria      text NOT NULL,
    activity_start        text NOT NULL,
    activity_development  text NOT NULL,
    activity_closing      text NOT NULL,
    bbm                   text NOT NULL,
    emk                   text NOT NULL,
    assessment            text NOT NULL,
    reflection            text NOT NULL DEFAULT '',
    written_at            timestamptz NOT NULL DEFAULT now(),
    edited_at             timestamptz,
    PRIMARY KEY (learner_id, on_date, slot_ref)
);
CREATE INDEX rphs_dskp ON rphs (dskp_id);

-- +goose Down
DROP TABLE rphs;
