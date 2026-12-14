-- +goose Up
-- A Day off (spec #662): a school day a Teacher marks as having no classes, for a reason they keep to themselves, so none is
-- stored. Its Slots need no RPH. Kept per Teacher, private; the date is a calendar date, never week-numbered, so a Takwim
-- corrected later moves nothing.
CREATE TABLE teacher_days_off (
    learner_id bigint NOT NULL REFERENCES learners ON DELETE CASCADE,
    day        date NOT NULL,
    PRIMARY KEY (learner_id, day)
);

-- +goose Down
DROP TABLE teacher_days_off;
