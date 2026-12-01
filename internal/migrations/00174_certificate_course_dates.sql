-- +goose Up
-- A Certificate copies the Live Course's dates at issue, as it copies the title and PCC Level, so a Design that prints
-- them prints the dates it was given for. A self-paced Course has no end date and prints none.
ALTER TABLE certificates ADD COLUMN course_start date, ADD COLUMN course_end date;
UPDATE certificates SET course_start = c.start_date, course_end = c.end_date
    FROM courses c WHERE c.id = certificates.course_id AND c.end_date IS NOT NULL;

-- +goose Down
ALTER TABLE certificates DROP COLUMN course_end, DROP COLUMN course_start;
