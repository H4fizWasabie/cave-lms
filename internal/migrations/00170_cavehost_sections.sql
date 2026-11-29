-- +goose Up
-- A CaveHost page is one section per sheet the Learner shows (ADR 0031, amended): each sheet keeps the blocks Cave built from it,
-- drawn under its own name, so a Deployment may have several sheets ticked again. A Deployment's blocks built from one sheet are
-- built again on each sheet's first need.
ALTER TABLE cavehost_sheets ADD COLUMN config jsonb;
ALTER TABLE cavehost_deployments DROP COLUMN config;
DROP INDEX cavehost_sheets_one_ticked;

-- +goose Down
-- Back to one sheet per Deployment, which 00169's Down then drops the index for: the extra ticks go, as they did when 00169 ran.
UPDATE cavehost_sheets sh SET ticked = false
WHERE sh.ticked AND sh.id <> (SELECT t.id FROM cavehost_sheets t WHERE t.deployment_id = sh.deployment_id AND t.ticked
                              ORDER BY t.confirmed_at NULLS LAST, t.position, t.id LIMIT 1);
CREATE UNIQUE INDEX cavehost_sheets_one_ticked ON cavehost_sheets (deployment_id) WHERE ticked;
ALTER TABLE cavehost_deployments ADD COLUMN config jsonb;
ALTER TABLE cavehost_sheets DROP COLUMN config;
