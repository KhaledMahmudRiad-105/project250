package db

import (
	"path/filepath"
	"testing"
)

func TestForeignKeysAreEnforced(t *testing.T) {
	database, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	// Use several connections at once: every one of them must reject the insert.
	database.SetMaxOpenConns(3)
	for i := 0; i < 3; i++ {
		_, err := database.Exec(
			"INSERT INTO students (name, roll_number, class_id) VALUES ('Ghost', '1', 9999)")
		if err == nil {
			t.Fatal("insert with a missing class_id should be rejected by the foreign key")
		}
	}
}

func TestMigrationsOnEmptyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fresh.db")
	database, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"classes", "teachers", "students", "attendance", "exams", "marks",
		"subjects", "teacher_subjects", "subject_heads", "class_subjects",
		"class_subject_teachers", "class_teachers", "school_roles",
	}
	for _, table := range want {
		var n int
		err := database.QueryRow(
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
		).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("table %s missing after migrations", table)
		}
	}
	database.Close()

	// Running again must be a no-op (each file is recorded in schema_migrations).
	database, err = Open(path)
	if err != nil {
		t.Fatalf("second open failed: %v", err)
	}
	defer database.Close()
}
