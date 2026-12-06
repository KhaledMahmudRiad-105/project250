-- 003: remove the stray empty class "1" that was created by typing a class name
-- into the old free-text student form. Only deleted if nothing points at it.
DELETE FROM classes
WHERE name = '1'
  AND NOT EXISTS (SELECT 1 FROM students WHERE class_id = classes.id)
  AND NOT EXISTS (SELECT 1 FROM class_subjects WHERE class_id = classes.id)
  AND NOT EXISTS (SELECT 1 FROM class_teachers WHERE class_id = classes.id);
