-- +goose Up
-- Deleting an Account takes its cohort roles with it. Each leaves a delete line in the Change history, as when the Admin
-- removes it, with actor 0: the runbook deletes Accounts in the database, where nobody is logged in.
-- +goose StatementBegin
CREATE FUNCTION record_roles_of_deleted_account() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO change_history (actor_id, action, entity, entity_id, before)
        SELECT 0, 'delete', 'cohort_role', id, jsonb_strip_nulls(jsonb_build_object('learner_id', learner_id, 'role', role,
            'cohort_id', cohort_id, 'school_id', school_id, 'organisation_id', organisation_id))
        FROM cohort_roles WHERE learner_id = OLD.id ORDER BY id;
    RETURN OLD;
END $$;
-- +goose StatementEnd
CREATE TRIGGER learners_record_roles BEFORE DELETE ON learners
    FOR EACH ROW EXECUTE FUNCTION record_roles_of_deleted_account();

-- +goose Down
DROP TRIGGER learners_record_roles ON learners;
DROP FUNCTION record_roles_of_deleted_account();
