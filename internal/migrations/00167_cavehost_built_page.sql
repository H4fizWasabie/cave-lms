-- +goose Up
-- A CaveHost Deployment's page is built by Cave (ADR 0031), as a Lab Dashboard's is: theme is the key of one of lab.Themes,
-- every Deployment starting in Corporate Executive, and config the builder's blocks for the picked sheet's columns. config is
-- NULL until built: at the picked sheet's first Clean-up confirm, or on first need for a Deployment made before this.
ALTER TABLE cavehost_deployments
    ADD COLUMN theme text NOT NULL DEFAULT 'corporate',
    ADD COLUMN config jsonb;

-- +goose Down
ALTER TABLE cavehost_deployments
    DROP COLUMN config,
    DROP COLUMN theme;
