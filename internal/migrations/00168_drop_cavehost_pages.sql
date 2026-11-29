-- +goose Up
-- CaveHost builds its page itself (ADR 0031), so a Deployment has no uploaded pages. Their files in the Disk store go at start-up,
-- found by their cavehost-page- key prefix rather than by this table.
DROP TABLE cavehost_pages;

-- +goose Down
CREATE TABLE cavehost_pages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    deployment_id bigint NOT NULL REFERENCES cavehost_deployments ON DELETE CASCADE,
    storage_key text NOT NULL UNIQUE,
    size bigint NOT NULL CHECK (size > 0),
    current boolean NOT NULL,
    uploaded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX cavehost_pages_deployment ON cavehost_pages (deployment_id);
CREATE UNIQUE INDEX cavehost_pages_one_current ON cavehost_pages (deployment_id) WHERE current;
