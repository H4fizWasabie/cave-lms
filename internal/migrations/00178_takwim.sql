-- +goose Up
-- A Takwim is KPM's calendar of one school year for one state group, A or B, which the Admin enters (spec #662). Its terms and
-- school holidays are date ranges, from which its School weeks are counted; its public holidays are single days, each with the
-- states it applies to as a JSON list of state keys. The Admin edits a Takwim in place: its rows are replaced as it is saved.
CREATE TABLE takwims (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    year        integer NOT NULL CHECK (year BETWEEN 2000 AND 2100),
    state_group text NOT NULL CHECK (state_group IN ('A', 'B')),
    UNIQUE (year, state_group)
);
CREATE TABLE takwim_terms (
    takwim_id bigint NOT NULL REFERENCES takwims ON DELETE CASCADE,
    position  integer NOT NULL,
    starts_on date NOT NULL,
    ends_on   date NOT NULL CHECK (ends_on >= starts_on),
    PRIMARY KEY (takwim_id, position)
);
CREATE TABLE takwim_holidays (
    takwim_id bigint NOT NULL REFERENCES takwims ON DELETE CASCADE,
    position  integer NOT NULL,
    starts_on date NOT NULL,
    ends_on   date NOT NULL CHECK (ends_on >= starts_on),
    PRIMARY KEY (takwim_id, position)
);
CREATE TABLE takwim_public_holidays (
    takwim_id bigint NOT NULL REFERENCES takwims ON DELETE CASCADE,
    position  integer NOT NULL,
    on_date   date NOT NULL,
    name      text NOT NULL CHECK (name <> ''),
    states    jsonb NOT NULL CHECK (jsonb_typeof(states) = 'array' AND jsonb_array_length(states) > 0),
    PRIMARY KEY (takwim_id, position)
);

-- +goose Down
DROP TABLE takwim_public_holidays;
DROP TABLE takwim_holidays;
DROP TABLE takwim_terms;
DROP TABLE takwims;
