---
status: accepted
---

# How pupil data leaves the Change history

A Pupil's records are kept in tables that hang off `pupils` and are deleted with it. Every change to them also writes a line of the Change history (ADR 0036), with the old and new values and the Pupil's id, never their name or class: a change of those is recorded as `name_changed` or `class_changed`, so a correction of a name cannot be read back. Notes are kept, old and new, since a correction must show what it replaced.

When a guardian withdraws consent the Admin erases the Pupil, in one transaction and in this order: lock the Pupil, delete the Pupil, empty every history line about them (`before` and `after` NULL, `entity_id` 0), and add one line saying only that a Pupil was erased and when consent was withdrawn.

The database allows that one change and no other. A row trigger accepts an UPDATE of a history line only when the line is of a pupil kind with an id, no Pupil has that id, and nothing but those three columns changes, to exactly those values. Every other UPDATE, and every DELETE and TRUNCATE, is still refused. So a line cannot be emptied while its Pupil is there, and an emptied line cannot be touched again. Rolling the migration back empties the pupil lines first, as nothing could erase them afterwards.

The one other trace of a Pupil's id was the path of a request in the System log and journald, so both write `/pupils/{pupil}` in its place.

Erasing does not reach what is outside the database: backups until they expire, and anything printed.
