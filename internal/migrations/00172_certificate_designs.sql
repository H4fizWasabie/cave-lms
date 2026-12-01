-- +goose Up
-- A Certificate Design (ADR 0034) is an Organisation's own blank artwork with where the Certificate's details print on it.
-- placements is JSON keyed by detail, each with its centre point in mm on the A4 page. is_default and retired are for
-- the Design pages that come after the first. A Course picks a Design of its own Organisation, which the app checks.
-- A null design_id on a Course or a Certificate means CAVELMS's own design.
CREATE TABLE certificate_designs (
    id              bigserial PRIMARY KEY,
    organisation_id bigint NOT NULL REFERENCES organisations (id),
    name            text NOT NULL,
    artwork_key     text NOT NULL,
    date_language   text NOT NULL DEFAULT 'ms' CHECK (date_language IN ('ms', 'en')),
    is_default      boolean NOT NULL DEFAULT false,
    retired         boolean NOT NULL DEFAULT false,
    placements      jsonb NOT NULL DEFAULT '{}'
);
CREATE UNIQUE INDEX certificate_designs_one_default ON certificate_designs (organisation_id) WHERE is_default;
CREATE INDEX certificate_designs_organisation_id ON certificate_designs (organisation_id);
ALTER TABLE courses ADD COLUMN design_id bigint REFERENCES certificate_designs (id);
CREATE INDEX courses_design_id ON courses (design_id);
ALTER TABLE certificates ADD COLUMN design_id bigint REFERENCES certificate_designs (id);
CREATE INDEX certificates_design_id ON certificates (design_id);

-- +goose Down
ALTER TABLE certificates DROP COLUMN design_id;
ALTER TABLE courses DROP COLUMN design_id;
DROP TABLE certificate_designs;
