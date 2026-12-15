-- +goose Up
-- One row per RPH the AI wrote or rewrote for a Teacher (the Weekly RPH limit, spec #662): the limit counts these, not rphs, so a
-- rewrite counts once more and deleting an RPH never gives a write back. week_start is the first school day of the School week,
-- Malaysia time, the write happened in, whatever date the RPH is for. A row is reserved just before the AI is asked, which is how
-- two writes at once cannot both pass the limit, and deleted again when the write fails, so a failed write counts nothing.
CREATE TABLE rph_writes (
    id         bigserial PRIMARY KEY,
    learner_id bigint NOT NULL REFERENCES learners ON DELETE CASCADE,
    week_start date NOT NULL,
    written_at timestamptz NOT NULL
);
CREATE INDEX rph_writes_learner ON rph_writes (learner_id, week_start);

-- +goose Down
DROP TABLE rph_writes;
