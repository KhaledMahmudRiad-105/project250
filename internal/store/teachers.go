package store

import (
	"database/sql"
	"errors"
)

type Teacher struct {
	ID       int64
	Name     string
	Email    string
	Subjects string // comma separated subject names (for lists)
}

type TeacherFilter struct {
	Query     string
	SubjectID int64
	Page      int
	PerPage   int
}

// ListTeachers returns one page of teachers matching the filter.
func (s *Store) ListTeachers(f TeacherFilter) ([]Teacher, Page, error) {
	where := ` WHERE (? = '' OR t.name LIKE ? OR t.email LIKE ?)
		AND (? = 0 OR t.id IN (SELECT teacher_id FROM teacher_subjects WHERE subject_id = ?))`
	args := []any{f.Query, like(f.Query), like(f.Query), f.SubjectID, f.SubjectID}

	page := Page{Number: max(f.Page, 1), PerPage: f.PerPage}
	total, err := s.count("SELECT COUNT(*) FROM teachers t"+where, args...)
	if err != nil {
		return nil, page, err
	}
	page.Total = total
	if page.Number > page.Pages() {
		page.Number = page.Pages()
	}

	rows, err := s.DB.Query(`
		SELECT t.id, t.name, COALESCE(t.email, ''),
		       COALESCE((SELECT GROUP_CONCAT(sub.name, ', ')
		                 FROM teacher_subjects ts JOIN subjects sub ON sub.id = ts.subject_id
		                 WHERE ts.teacher_id = t.id), '')
		FROM teachers t`+where+` ORDER BY t.name LIMIT ? OFFSET ?`,
		append(args, page.PerPage, page.Offset())...)
	list, err := collect(rows, err, func(r scanner) (Teacher, error) {
		var t Teacher
		err := r.Scan(&t.ID, &t.Name, &t.Email, &t.Subjects)
		return t, err
	})
	return list, page, err
}

func (s *Store) TeacherOptions() ([]Option, error) {
	return s.options("SELECT id, name FROM teachers ORDER BY name")
}

func (s *Store) GetTeacher(id int64) (Teacher, error) {
	var t Teacher
	err := s.DB.QueryRow("SELECT id, name, COALESCE(email, '') FROM teachers WHERE id = ?", id).
		Scan(&t.ID, &t.Name, &t.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func (s *Store) CreateTeacher(t Teacher) (int64, error) {
	res, err := s.DB.Exec("INSERT INTO teachers (name, email) VALUES (?, ?)", t.Name, nullStr(t.Email))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateTeacher(t Teacher) error {
	return checkAffected(s.DB.Exec(
		"UPDATE teachers SET name = ?, email = ? WHERE id = ?", t.Name, nullStr(t.Email), t.ID))
}

// DeleteTeacher refuses while the teacher still has any assignment.
func (s *Store) DeleteTeacher(id int64) error {
	used, err := s.exists(`
		SELECT (SELECT COUNT(*) FROM school_roles WHERE teacher_id = ?) +
		       (SELECT COUNT(*) FROM teacher_subjects WHERE teacher_id = ?) +
		       (SELECT COUNT(*) FROM subject_heads WHERE teacher_id = ?) +
		       (SELECT COUNT(*) FROM class_teachers WHERE teacher_id = ?) +
		       (SELECT COUNT(*) FROM class_subject_teachers WHERE teacher_id = ?)`,
		id, id, id, id, id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return s.deleteWithAccount("teacher_id", "DELETE FROM teachers WHERE id = ?", id)
}

func (s *Store) EmailTaken(email string, exceptID int64) (bool, error) {
	if email == "" {
		return false, nil
	}
	return s.exists("SELECT COUNT(*) FROM teachers WHERE email = ? AND id <> ?", email, exceptID)
}
