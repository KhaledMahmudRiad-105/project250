package store

import (
	"database/sql"
	"errors"
)

type Subject struct {
	ID   int64
	Name string
	Head string // name of the subject head, if any
}

func (s *Store) ListSubjects() ([]Subject, error) {
	rows, err := s.DB.Query(`
		SELECT sub.id, sub.name, COALESCE(t.name, '')
		FROM subjects sub
		LEFT JOIN subject_heads sh ON sh.subject_id = sub.id
		LEFT JOIN teachers t ON t.id = sh.teacher_id
		ORDER BY sub.name`)
	return collect(rows, err, func(r scanner) (Subject, error) {
		var sub Subject
		err := r.Scan(&sub.ID, &sub.Name, &sub.Head)
		return sub, err
	})
}

func (s *Store) SubjectOptions() ([]Option, error) {
	return s.options("SELECT id, name FROM subjects ORDER BY name")
}

func (s *Store) GetSubject(id int64) (Subject, error) {
	var sub Subject
	err := s.DB.QueryRow("SELECT id, name FROM subjects WHERE id = ?", id).Scan(&sub.ID, &sub.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return sub, ErrNotFound
	}
	return sub, err
}

func (s *Store) CreateSubject(name string) (int64, error) {
	res, err := s.DB.Exec("INSERT INTO subjects (name) VALUES (?)", name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateSubject(id int64, name string) error {
	return checkAffected(s.DB.Exec("UPDATE subjects SET name = ? WHERE id = ?", name, id))
}

// DeleteSubject refuses while the subject is taught, headed or used anywhere.
func (s *Store) DeleteSubject(id int64) error {
	used, err := s.exists(`
		SELECT (SELECT COUNT(*) FROM teacher_subjects WHERE subject_id = ?) +
		       (SELECT COUNT(*) FROM subject_heads WHERE subject_id = ?) +
		       (SELECT COUNT(*) FROM class_subjects WHERE subject_id = ?) +
		       (SELECT COUNT(*) FROM marks WHERE subject_id = ?)`, id, id, id, id)
	if err != nil {
		return err
	}
	if used {
		return ErrInUse
	}
	return checkAffected(s.DB.Exec("DELETE FROM subjects WHERE id = ?", id))
}
