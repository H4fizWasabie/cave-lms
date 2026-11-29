-- +goose Up
-- A CaveHost Deployment is built from one sheet (ADR 0031), the ticked one, so at most one sheet of a Deployment is ticked.
-- A Deployment with several keeps the earliest confirmed (the first in the list when none is confirmed); the rest are unticked
-- and keep their Clean-up, as a sheet the Learner picked away from does.
UPDATE cavehost_sheets sh SET ticked = false
WHERE sh.ticked AND sh.id <> (SELECT t.id FROM cavehost_sheets t WHERE t.deployment_id = sh.deployment_id AND t.ticked
                              ORDER BY t.confirmed_at NULLS LAST, t.position, t.id LIMIT 1);
CREATE UNIQUE INDEX cavehost_sheets_one_ticked ON cavehost_sheets (deployment_id) WHERE ticked;

-- +goose Down
DROP INDEX cavehost_sheets_one_ticked;
