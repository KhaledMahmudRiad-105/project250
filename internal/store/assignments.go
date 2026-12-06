package store

import (
	"database/sql"
	"errors"
)

// ErrNotQualified means the teacher is not registered for the subject.
// Rule: a teacher can only head or teach a subject they are assigned to.
var ErrNotQualified = errors.New("teacher does not teach this subject")

// ---------- teacher <-> subject ----------

type TeacherSubject struct {
	TeacherID   int64
	TeacherName string
	SubjectID   int64
	SubjectName string
}

func scanTeacherSubject(r scanner) (TeacherSubject, error) {
	var ts TeacherSubject
	err := r.Scan(&ts.TeacherID, &ts.TeacherName, &ts.SubjectID, &ts.SubjectName)
	return ts, err
}

// ListTeacherSubjects returns every (teacher, subject) pair.
func (s *Store) ListTeacherSubjects() ([]TeacherSubject, error) {
	rows, err := s.DB.Query(`
		SELECT t.id, t.name, sub.id, sub.name
		FROM teacher_subjects ts
		JOIN teachers t ON t.id = ts.teacher_id
		JOIN subjects sub ON sub.id = ts.subject_id
		ORDER BY t.name, sub.name`)
	return collect(rows, err, scanTeacherSubject)
}

func (s *Store) TeacherTeaches(teacherID, subjectID int64) (bool, error) {
	return s.exists("SELECT COUNT(*) FROM teacher_subjects WHERE teacher_id = ? AND subject_id = ?",
		teacherID, subjectID)
}

func (s *Store) AssignTeacherSubject(teacherID, subjectID int64) error {
	_, err := s.DB.Exec(`INSERT INTO teacher_subjects (teacher_id, subject_id) VALUES (?, ?)
		ON CONFLICT (teacher_id, subject_id) DO NOTHING`, teacherID, subjectID)
	return err
}

// RemoveTeacherSubject refuses while the pair is used as subject head or class teacher.
func (s *Store) RemoveTeacherSubject(teacherID, subjectID int64) error {
	used, err := s.exists(`
		SELECT (SELECT COUNT(*) FROM subject_heads WHERE teacher_id = ? AND subject_id = ?) +
		       (SELECT COUNT(*) FROM class_subject_teachers WHERE teacher_id = ? AND subject_id = ?)`,
		teacherID, subjectID, teacherID, subjectID)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return checkAffected(s.DB.Exec(
		"DELETE FROM teacher_subjects WHERE teacher_id = ? AND subject_id = ?", teacherID, subjectID))
}

// ---------- subject heads ----------

type SubjectHead struct {
	SubjectID   int64
	SubjectName string
	TeacherID   int64 // 0 when there is no head yet
	TeacherName string
}

func (s *Store) ListSubjectHeads() ([]SubjectHead, error) {
	rows, err := s.DB.Query(`
		SELECT sub.id, sub.name, COALESCE(sh.teacher_id, 0), COALESCE(t.name, '')
		FROM subjects sub
		LEFT JOIN subject_heads sh ON sh.subject_id = sub.id
		LEFT JOIN teachers t ON t.id = sh.teacher_id
		ORDER BY sub.name`)
	return collect(rows, err, func(r scanner) (SubjectHead, error) {
		var h SubjectHead
		err := r.Scan(&h.SubjectID, &h.SubjectName, &h.TeacherID, &h.TeacherName)
		return h, err
	})
}

// SetSubjectHead makes the teacher head of the subject (replacing any old head).
func (s *Store) SetSubjectHead(subjectID, teacherID int64) error {
	ok, err := s.TeacherTeaches(teacherID, subjectID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotQualified
	}
	_, err = s.DB.Exec(`INSERT INTO subject_heads (subject_id, teacher_id) VALUES (?, ?)
		ON CONFLICT (subject_id) DO UPDATE SET teacher_id = excluded.teacher_id`, subjectID, teacherID)
	return err
}

func (s *Store) RemoveSubjectHead(subjectID int64) error {
	return checkAffected(s.DB.Exec("DELETE FROM subject_heads WHERE subject_id = ?", subjectID))
}

// ---------- class <-> subject ----------

type ClassSubject struct {
	ID          int64
	ClassID     int64
	ClassName   string
	SubjectID   int64
	SubjectName string
	Teachers    string // comma separated
}

// ListClassSubjects lists the subjects of one class, or of all classes when classID is 0.
func (s *Store) ListClassSubjects(classID int64) ([]ClassSubject, error) {
	rows, err := s.DB.Query(`
		SELECT cs.id, c.id, c.name, sub.id, sub.name,
		       COALESCE((SELECT GROUP_CONCAT(t.name, ', ')
		                 FROM class_subject_teachers cst JOIN teachers t ON t.id = cst.teacher_id
		                 WHERE cst.class_subject_id = cs.id), '')
		FROM class_subjects cs
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects sub ON sub.id = cs.subject_id
		WHERE ? = 0 OR cs.class_id = ?
		ORDER BY c.id, sub.name`, classID, classID)
	return collect(rows, err, func(r scanner) (ClassSubject, error) {
		var cs ClassSubject
		err := r.Scan(&cs.ID, &cs.ClassID, &cs.ClassName, &cs.SubjectID, &cs.SubjectName, &cs.Teachers)
		return cs, err
	})
}

func (s *Store) AssignClassSubject(classID, subjectID int64) error {
	_, err := s.DB.Exec(`INSERT INTO class_subjects (class_id, subject_id) VALUES (?, ?)
		ON CONFLICT (class_id, subject_id) DO NOTHING`, classID, subjectID)
	return err
}

// RemoveClassSubject refuses while teachers are assigned to it.
func (s *Store) RemoveClassSubject(id int64) error {
	used, err := s.exists("SELECT COUNT(*) FROM class_subject_teachers WHERE class_subject_id = ?", id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return checkAffected(s.DB.Exec("DELETE FROM class_subjects WHERE id = ?", id))
}

// ---------- who teaches a subject in a class ----------

type ClassSubjectTeacher struct {
	ClassSubjectID int64
	ClassName      string
	SubjectName    string
	TeacherID      int64
	TeacherName    string
}

func (s *Store) ListClassSubjectTeachers() ([]ClassSubjectTeacher, error) {
	rows, err := s.DB.Query(`
		SELECT cst.class_subject_id, c.name, sub.name, t.id, t.name
		FROM class_subject_teachers cst
		JOIN class_subjects cs ON cs.id = cst.class_subject_id
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects sub ON sub.id = cst.subject_id
		JOIN teachers t ON t.id = cst.teacher_id
		ORDER BY c.id, sub.name, t.name`)
	return collect(rows, err, func(r scanner) (ClassSubjectTeacher, error) {
		var a ClassSubjectTeacher
		err := r.Scan(&a.ClassSubjectID, &a.ClassName, &a.SubjectName, &a.TeacherID, &a.TeacherName)
		return a, err
	})
}

// AssignClassSubjectTeacher checks the rule "the teacher must teach the subject".
func (s *Store) AssignClassSubjectTeacher(classSubjectID, teacherID int64) error {
	var subjectID int64
	err := s.DB.QueryRow("SELECT subject_id FROM class_subjects WHERE id = ?", classSubjectID).Scan(&subjectID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	ok, err := s.TeacherTeaches(teacherID, subjectID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotQualified
	}

	_, err = s.DB.Exec(`
		INSERT INTO class_subject_teachers (class_subject_id, teacher_id, subject_id) VALUES (?, ?, ?)
		ON CONFLICT (class_subject_id, teacher_id) DO NOTHING`, classSubjectID, teacherID, subjectID)
	return err
}

func (s *Store) RemoveClassSubjectTeacher(classSubjectID, teacherID int64) error {
	return checkAffected(s.DB.Exec(
		"DELETE FROM class_subject_teachers WHERE class_subject_id = ? AND teacher_id = ?",
		classSubjectID, teacherID))
}

// GetClassSubject returns one class-subject row.
func (s *Store) GetClassSubject(id int64) (ClassSubject, error) {
	var cs ClassSubject
	err := s.DB.QueryRow(`
		SELECT cs.id, c.id, c.name, sub.id, sub.name FROM class_subjects cs
		JOIN classes c ON c.id = cs.class_id JOIN subjects sub ON sub.id = cs.subject_id
		WHERE cs.id = ?`, id).Scan(&cs.ID, &cs.ClassID, &cs.ClassName, &cs.SubjectID, &cs.SubjectName)
	if errors.Is(err, sql.ErrNoRows) {
		return cs, ErrNotFound
	}
	return cs, err
}
