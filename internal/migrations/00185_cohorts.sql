-- +goose Up
-- The shared base of the two 90-day tracks (ADR 0036): Schools, Cohorts, the roles Accounts hold on them, and the
-- Change history. None of the foreign keys cascades but the Account's: what is still referred to is not deleted.
CREATE TABLE schools (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    state text NOT NULL, -- a key of internal/takwim/states.go
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX schools_name_state ON schools (lower(name), state);

CREATE TABLE cohorts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    track text NOT NULL CHECK (track IN ('academy', 'adam6m')),
    name text NOT NULL CHECK (btrim(name) <> ''),
    starts_on date NOT NULL,
    organisation_id bigint REFERENCES organisations (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((track = 'academy') = (organisation_id IS NOT NULL)),
    UNIQUE (id, track) -- for cohort_roles to name
);
CREATE INDEX cohorts_organisation ON cohorts (organisation_id);

CREATE TABLE cohort_roles (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    learner_id bigint NOT NULL REFERENCES learners ON DELETE CASCADE,
    role text NOT NULL,
    cohort_id bigint REFERENCES cohorts (id),
    school_id bigint REFERENCES schools (id),
    organisation_id bigint REFERENCES organisations (id),
    -- The track a role belongs to, so the foreign key below refuses it on a Cohort of the other.
    track text GENERATED ALWAYS AS (CASE role WHEN 'trainer' THEN 'academy' WHEN 'monitoring_teacher' THEN 'adam6m' END) STORED,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (cohort_id, track) REFERENCES cohorts (id, track),
    CHECK (CASE role
        WHEN 'trainer' THEN cohort_id IS NOT NULL AND school_id IS NULL AND organisation_id IS NULL
        WHEN 'monitoring_teacher' THEN cohort_id IS NOT NULL AND school_id IS NOT NULL AND organisation_id IS NULL
        WHEN 'organisation_rep' THEN cohort_id IS NULL AND school_id IS NULL AND organisation_id IS NOT NULL
        ELSE false END),
    UNIQUE NULLS NOT DISTINCT (learner_id, role, cohort_id, school_id, organisation_id)
);
CREATE INDEX cohort_roles_cohort ON cohort_roles (cohort_id);
CREATE INDEX cohort_roles_school ON cohort_roles (school_id);
CREATE INDEX cohort_roles_organisation ON cohort_roles (organisation_id);

-- actor_id has no foreign key, as a line outlives the Account. before and after hold ids and codes, never a person's
-- name or email, so an Account can be deleted without editing a line (ADR 0036 says what pupils will need).
CREATE TABLE change_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at timestamptz NOT NULL DEFAULT now(),
    actor_id bigint NOT NULL,
    action text NOT NULL CHECK (action IN ('create', 'update', 'delete')),
    entity text NOT NULL,
    entity_id bigint NOT NULL,
    before jsonb,
    after jsonb
);
CREATE INDEX change_history_entity ON change_history (entity, id);

-- +goose StatementBegin
CREATE FUNCTION refuse_history_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'change_history is append only';
END $$;
-- +goose StatementEnd
CREATE TRIGGER change_history_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON change_history
    FOR EACH STATEMENT EXECUTE FUNCTION refuse_history_change();

-- +goose Down
DROP TABLE change_history;
DROP FUNCTION refuse_history_change();
DROP TABLE cohort_roles;
DROP TABLE cohorts;
DROP TABLE schools;
