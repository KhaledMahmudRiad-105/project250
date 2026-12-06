// Package store holds all SQL. Handlers call these small functions instead of
// writing queries themselves, so each query lives in exactly one place.
package store

import (
	"database/sql"
	"errors"
	"strings"
)

// Store wraps the database connection pool.
type Store struct {
	DB *sql.DB
}

func New(database *sql.DB) *Store {
	return &Store{DB: database}
}

// ErrNotFound is returned when a row with the given ID does not exist.
var ErrNotFound = errors.New("not found")

// ErrInUse is returned by delete functions when other rows still depend on the row.
var ErrInUse = errors.New("still in use")

// Option is one entry of a <select> dropdown.
type Option struct {
	ID   int64
	Name string
}

// scanner is the Scan method shared by *sql.Row and *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

// collect turns query rows into a slice using scan for each row.
func collect[T any](rows *sql.Rows, err error, scan func(scanner) (T, error)) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []T
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanOption(r scanner) (Option, error) {
	var o Option
	err := r.Scan(&o.ID, &o.Name)
	return o, err
}

// options runs a "SELECT id, name ..." query and returns dropdown options.
func (s *Store) options(query string, args ...any) ([]Option, error) {
	rows, err := s.DB.Query(query, args...)
	return collect(rows, err, scanOption)
}

// count runs a "SELECT COUNT(*) ..." style query.
func (s *Store) count(query string, args ...any) (int, error) {
	var n int
	err := s.DB.QueryRow(query, args...).Scan(&n)
	return n, err
}

// exists reports whether a query returns a positive count.
func (s *Store) exists(query string, args ...any) (bool, error) {
	n, err := s.count(query, args...)
	return n > 0, err
}

// checkAffected turns "0 rows changed" into ErrNotFound.
func checkAffected(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// IsUnique reports whether err is a UNIQUE constraint violation.
func IsUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

// IsForeignKey reports whether err is a FOREIGN KEY constraint violation.
func IsForeignKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}

// Page describes one page of a paginated list.
type Page struct {
	Number  int // 1-based
	PerPage int
	Total   int
}

func (p Page) Offset() int { return (p.Number - 1) * p.PerPage }

func (p Page) Pages() int {
	if p.Total == 0 {
		return 1
	}
	return (p.Total + p.PerPage - 1) / p.PerPage
}

func (p Page) HasPrev() bool { return p.Number > 1 }
func (p Page) HasNext() bool { return p.Number < p.Pages() }
func (p Page) Prev() int     { return p.Number - 1 }
func (p Page) Next() int     { return p.Number + 1 }

// like wraps a search term for a LIKE query.
func like(q string) string {
	return "%" + strings.TrimSpace(q) + "%"
}

// nullInt converts 0 to SQL NULL.
func nullInt(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// nullStr converts "" to SQL NULL.
func nullStr(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}
