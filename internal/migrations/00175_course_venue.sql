-- +goose Up
-- A Live Course has a Venue, the place it is held, and a Certificate copies it at issue, as it copies the dates, so a
-- Design that prints it prints the one the Certificate was issued with. A self-paced Course has none.
ALTER TABLE courses ADD COLUMN venue text;
ALTER TABLE certificates ADD COLUMN venue text;
UPDATE certificates SET venue = c.venue FROM courses c WHERE c.id = certificates.course_id AND c.venue IS NOT NULL;

-- +goose Down
ALTER TABLE certificates DROP COLUMN venue;
ALTER TABLE courses DROP COLUMN venue;
