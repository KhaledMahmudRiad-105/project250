package store_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/KhaledMahmudRiad-105/project250/internal/db"
	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// newStore opens a fresh, fully migrated database for one test.
func newStore(t *testing.T) *store.Store {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return store.New(database)
}

func mustExec(t *testing.T, database *sql.DB, query string, args ...any) int64 {
	t.Helper()
	res, err := database.Exec(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	id, _ := res.LastInsertId()
	return id
}

// seed creates one class, two subjects and two teachers. Teacher 1 teaches maths only.
func seed(t *testing.T, s *store.Store) (classID, maths, bangla, alice, bob int64) {
	classID = mustExec(t, s.DB, "INSERT INTO classes (name) VALUES ('Class 1')")
	maths = mustExec(t, s.DB, "INSERT INTO subjects (name) VALUES ('Mathematics')")
	bangla = mustExec(t, s.DB, "INSERT INTO subjects (name) VALUES ('Bangla')")
	alice = mustExec(t, s.DB, "INSERT INTO teachers (name) VALUES ('Alice')")
	bob = mustExec(t, s.DB, "INSERT INTO teachers (name) VALUES ('Bob')")
	if err := s.AssignTeacherSubject(alice, maths); err != nil {
		t.Fatal(err)
	}
	return
}

func TestTeacherMustTeachSubjectToBeAssigned(t *testing.T) {
	s := newStore(t)
	classID, maths, bangla, alice, bob := seed(t, s)

	if err := s.AssignClassSubject(classID, maths); err != nil {
		t.Fatal(err)
	}
	cs, _ := s.ListClassSubjects(classID)
	mathsInClass := cs[0].ID

	// Bob does not teach maths: refused.
	if err := s.AssignClassSubjectTeacher(mathsInClass, bob); !errors.Is(err, store.ErrNotQualified) {
		t.Fatalf("want ErrNotQualified, got %v", err)
	}
	// Alice teaches maths: allowed.
	if err := s.AssignClassSubjectTeacher(mathsInClass, alice); err != nil {
		t.Fatalf("alice should be assignable: %v", err)
	}
	// Alice cannot head Bangla, which she does not teach.
	if err := s.SetSubjectHead(bangla, alice); !errors.Is(err, store.ErrNotQualified) {
		t.Fatalf("want ErrNotQualified for subject head, got %v", err)
	}
	// Even raw SQL cannot break the rule: the composite foreign key rejects it.
	_, err := s.DB.Exec(
		"INSERT INTO class_subject_teachers (class_subject_id, teacher_id, subject_id) VALUES (?, ?, ?)",
		mathsInClass, bob, maths)
	if err == nil {
		t.Fatal("database should reject an unqualified teacher")
	}
}

func TestDeleteGuards(t *testing.T) {
	s := newStore(t)
	classID, maths, _, alice, _ := seed(t, s)

	// A teacher with subjects cannot be deleted.
	if err := s.DeleteTeacher(alice); !errors.Is(err, store.ErrInUse) {
		t.Fatalf("teacher delete: want ErrInUse, got %v", err)
	}
	// A subject that is taught cannot be deleted.
	if err := s.DeleteSubject(maths); !errors.Is(err, store.ErrInUse) {
		t.Fatalf("subject delete: want ErrInUse, got %v", err)
	}
	// A teacher-subject pair used by a subject head cannot be removed.
	if err := s.SetSubjectHead(maths, alice); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveTeacherSubject(alice, maths); !errors.Is(err, store.ErrInUse) {
		t.Fatalf("remove teacher subject: want ErrInUse, got %v", err)
	}
	// A student with attendance cannot be deleted; one without can.
	kid, err := s.CreateStudent(store.Student{Name: "Kid", RollNumber: "1", ClassID: classID})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.CreateStudent(store.Student{Name: "Other", RollNumber: "2", ClassID: classID})
	mustExec(t, s.DB, "INSERT INTO attendance (student_id, attendance_date, status) VALUES (?, '2026-01-01', 'present')", kid)
	if err := s.DeleteStudent(kid); !errors.Is(err, store.ErrInUse) {
		t.Fatalf("student delete: want ErrInUse, got %v", err)
	}
	if err := s.DeleteStudent(other); err != nil {
		t.Fatalf("student without records should be deletable: %v", err)
	}
	// Deleting something that does not exist reports ErrNotFound.
	if err := s.DeleteStudent(99999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestDuplicateRollNumberIsDetected(t *testing.T) {
	s := newStore(t)
	classID, _, _, _, _ := seed(t, s)
	id, err := s.CreateStudent(store.Student{Name: "A", RollNumber: "7", ClassID: classID})
	if err != nil {
		t.Fatal(err)
	}
	taken, _ := s.RollTaken(classID, "7", 0)
	if !taken {
		t.Fatal("roll 7 should be taken")
	}
	taken, _ = s.RollTaken(classID, "7", id) // editing the same student is fine
	if taken {
		t.Fatal("a student's own roll should not count as taken")
	}
	if _, err := s.CreateStudent(store.Student{Name: "B", RollNumber: "7", ClassID: classID}); !store.IsUnique(err) {
		t.Fatalf("database should reject duplicate roll, got %v", err)
	}
}

func TestStudentSearchAndPagination(t *testing.T) {
	s := newStore(t)
	classID, _, _, _, _ := seed(t, s)
	for i := 1; i <= 30; i++ {
		mustExec(t, s.DB, "INSERT INTO students (name, roll_number, class_id) VALUES (?, ?, ?)",
			"Student", i, classID)
	}
	mustExec(t, s.DB, "INSERT INTO students (name, roll_number, class_id) VALUES ('Rahim', '99', ?)", classID)

	list, page, err := s.ListStudents(store.StudentFilter{Page: 2, PerPage: 25})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 31 || page.Pages() != 2 || len(list) != 6 {
		t.Fatalf("got total=%d pages=%d rows=%d", page.Total, page.Pages(), len(list))
	}
	list, _, _ = s.ListStudents(store.StudentFilter{Query: "rah", PerPage: 25})
	if len(list) != 1 || list[0].Name != "Rahim" {
		t.Fatalf("search by name failed: %+v", list)
	}
	list, _, _ = s.ListStudents(store.StudentFilter{Query: "99", PerPage: 25})
	if len(list) != 1 {
		t.Fatalf("search by roll failed: %+v", list)
	}
}

func TestGradesGPAAndRank(t *testing.T) {
	s := newStore(t)
	classID, maths, bangla, _, _ := seed(t, s)
	s.AssignClassSubject(classID, maths)
	s.AssignClassSubject(classID, bangla)
	examID, _ := s.CreateExam("Final", "2026-12-01")
	if n, err := s.AddPapers(examID, classID, []int64{maths, bangla}, 100, 33); err != nil || n != 2 {
		t.Fatalf("papers: n=%d err=%v", n, err)
	}
	a, _ := s.CreateStudent(store.Student{Name: "A", RollNumber: "1", ClassID: classID})
	b, _ := s.CreateStudent(store.Student{Name: "B", RollNumber: "2", ClassID: classID})
	c, _ := s.CreateStudent(store.Student{Name: "C", RollNumber: "3", ClassID: classID})
	papers, _ := s.ListPapers(examID)
	score := func(v float64) *float64 { return &v }
	for _, p := range papers {
		s.SaveMarks(p, map[int64]*float64{a: score(85), b: score(72), c: score(20)})
	}

	results, err := s.ClassResults(examID, classID)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]store.StudentResult{}
	for _, r := range results {
		byName[r.Name] = r
	}
	if r := byName["A"]; r.Grade != "A+" || r.GPA != 5 || r.Rank != 1 {
		t.Errorf("A: got grade %s gpa %.2f rank %d", r.Grade, r.GPA, r.Rank)
	}
	if r := byName["B"]; r.Grade != "A" || r.GPA != 4 || r.Rank != 2 {
		t.Errorf("B: got grade %s gpa %.2f rank %d", r.Grade, r.GPA, r.Rank)
	}
	if r := byName["C"]; r.Passed || r.Grade != "F" || r.GPA != 0 || r.Rank != 3 {
		t.Errorf("C should fail: %+v", r)
	}

	// Publishing locks the marks.
	s.SetPublished(examID, true)
	if err := s.SaveMarks(papers[0], map[int64]*float64{a: score(10)}); !errors.Is(err, store.ErrPublished) {
		t.Fatalf("want ErrPublished, got %v", err)
	}
}

func TestGradeFor(t *testing.T) {
	grades := []store.Grade{{MinPercent: 80, Grade: "A+", GPA: 5}, {MinPercent: 33, Grade: "D", GPA: 1}, {MinPercent: 0, Grade: "F"}}
	cases := map[float64]string{100: "A+", 80: "A+", 79.9: "D", 33: "D", 32.5: "F", 0: "F"}
	for pct, want := range cases {
		if got, _ := store.GradeFor(pct, grades); got != want {
			t.Errorf("GradeFor(%v) = %s, want %s", pct, got, want)
		}
	}
}
