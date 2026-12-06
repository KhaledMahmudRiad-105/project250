-- 008: student profile details and photo.
ALTER TABLE students ADD COLUMN date_of_birth TEXT;   -- YYYY-MM-DD
ALTER TABLE students ADD COLUMN gender TEXT CHECK (gender IN ('male', 'female', 'other'));
ALTER TABLE students ADD COLUMN address TEXT;
ALTER TABLE students ADD COLUMN guardian_name TEXT;
ALTER TABLE students ADD COLUMN guardian_phone TEXT;
ALTER TABLE students ADD COLUMN photo TEXT;           -- file name inside UPLOAD_DIR/students
