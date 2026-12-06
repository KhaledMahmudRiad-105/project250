package store

import (
	"database/sql"
	"errors"
	"time"
)

// User is a login account. Exactly one of TeacherID/StudentID/ParentID is set
// for teacher/student/parent accounts; admins have none.
type User struct {
	ID              int64
	Username        string
	Role            string // admin, teacher, student, parent
	TeacherID       int64
	StudentID       int64
	ParentID        int64
	Active          bool
	MustChange      bool
	LastLoginAt     string
	PreviousLoginAt string
	DisplayName     string
	LockedUntil     string
	FailedLogins    int
	PasswordHash    string
}

// Locked reports whether the account is temporarily locked after failed logins.
func (u User) Locked() bool {
	return u.LockedUntil != "" && u.LockedUntil > Now()
}

// Now is the current UTC time in the format stored in the database.
func Now() string { return time.Now().UTC().Format("2006-01-02 15:04:05") }

// After returns now + d in the database time format.
func After(d time.Duration) string { return time.Now().UTC().Add(d).Format("2006-01-02 15:04:05") }

const userSelect = `
	SELECT u.id, u.username, u.role, COALESCE(u.teacher_id, 0), COALESCE(u.student_id, 0),
	       COALESCE(u.parent_id, 0), u.active, u.must_change_password,
	       COALESCE(u.last_login_at, ''), COALESCE(u.previous_login_at, ''),
	       COALESCE(t.name, st.name, p.name, u.username),
	       COALESCE(u.locked_until, ''), u.failed_logins, u.password_hash
	FROM users u
	LEFT JOIN teachers t ON t.id = u.teacher_id
	LEFT JOIN students st ON st.id = u.student_id
	LEFT JOIN parents p ON p.id = u.parent_id`

func scanUser(r scanner) (User, error) {
	var u User
	err := r.Scan(&u.ID, &u.Username, &u.Role, &u.TeacherID, &u.StudentID, &u.ParentID,
		&u.Active, &u.MustChange, &u.LastLoginAt, &u.PreviousLoginAt, &u.DisplayName,
		&u.LockedUntil, &u.FailedLogins, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *Store) GetUser(id int64) (User, error) {
	return scanUser(s.DB.QueryRow(userSelect+" WHERE u.id = ?", id))
}

// FindLoginUser finds the account for a login name. Teachers may also use their
// email; students may also type "class-roll", e.g. "5-12" for Class 5, roll 12.
func (s *Store) FindLoginUser(login string) (User, error) {
	u, err := scanUser(s.DB.QueryRow(userSelect+" WHERE u.username = ?", login))
	if !errors.Is(err, ErrNotFound) {
		return u, err
	}
	u, err = scanUser(s.DB.QueryRow(userSelect+" WHERE u.role = 'teacher' AND t.email = ? COLLATE NOCASE", login))
	if !errors.Is(err, ErrNotFound) {
		return u, err
	}
	return scanUser(s.DB.QueryRow(userSelect+`
		JOIN classes c ON c.id = st.class_id
		WHERE u.role = 'student' AND ? = REPLACE(c.name, 'Class ', '') || '-' || st.roll_number`, login))
}

// RecordLoginFailure counts a wrong password and locks the account for
// lockFor after maxAttempts failures in a row.
func (s *Store) RecordLoginFailure(userID int64, maxAttempts int, lockFor time.Duration) (locked bool, err error) {
	_, err = s.DB.Exec(`
		UPDATE users SET
			failed_logins = CASE WHEN failed_logins + 1 >= ? THEN 0 ELSE failed_logins + 1 END,
			locked_until  = CASE WHEN failed_logins + 1 >= ? THEN ? ELSE locked_until END
		WHERE id = ?`, maxAttempts, maxAttempts, After(lockFor), userID)
	if err != nil {
		return false, err
	}
	u, err := s.GetUser(userID)
	return u.Locked(), err
}

// RecordLoginSuccess resets the failure counter and remembers the sign-in time.
func (s *Store) RecordLoginSuccess(userID int64) error {
	_, err := s.DB.Exec(`
		UPDATE users SET failed_logins = 0, locked_until = NULL,
			previous_login_at = last_login_at, last_login_at = ?
		WHERE id = ?`, Now(), userID)
	return err
}

// CreateUser inserts an account. The person IDs must match the role.
func (s *Store) CreateUser(u User, passwordHash string) (int64, error) {
	res, err := s.DB.Exec(`
		INSERT INTO users (username, password_hash, role, teacher_id, student_id, parent_id, must_change_password)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.Username, passwordHash, u.Role, nullInt(u.TeacherID), nullInt(u.StudentID),
		nullInt(u.ParentID), u.MustChange)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SetPassword stores a new hash. Resetting (by admin) sets mustChange = true.
func (s *Store) SetPassword(userID int64, passwordHash string, mustChange bool) error {
	return checkAffected(s.DB.Exec(`
		UPDATE users SET password_hash = ?, must_change_password = ?, failed_logins = 0, locked_until = NULL
		WHERE id = ?`, passwordHash, mustChange, userID))
}

// SetActive enables or disables an account. Disabling also signs it out everywhere.
func (s *Store) SetActive(userID int64, active bool) error {
	if err := checkAffected(s.DB.Exec("UPDATE users SET active = ? WHERE id = ?", active, userID)); err != nil {
		return err
	}
	if !active {
		return s.DeleteUserSessions(userID)
	}
	return nil
}

func (s *Store) CountActiveAdmins() (int, error) {
	return s.count("SELECT COUNT(*) FROM users WHERE role = 'admin' AND active = 1")
}

func (s *Store) CountAdmins() (int, error) {
	return s.count("SELECT COUNT(*) FROM users WHERE role = 'admin'")
}

func (s *Store) UsernameTaken(username string) (bool, error) {
	return s.exists("SELECT COUNT(*) FROM users WHERE username = ?", username)
}

type UserFilter struct {
	Query   string
	Role    string
	Page    int
	PerPage int
}

func (s *Store) ListUsers(f UserFilter) ([]User, Page, error) {
	where := ` WHERE (? = '' OR u.role = ?)
		AND (? = '' OR u.username LIKE ? OR COALESCE(t.name, st.name, p.name, '') LIKE ?)`
	args := []any{f.Role, f.Role, f.Query, like(f.Query), like(f.Query)}
	from := ` FROM users u
		LEFT JOIN teachers t ON t.id = u.teacher_id
		LEFT JOIN students st ON st.id = u.student_id
		LEFT JOIN parents p ON p.id = u.parent_id`
	page := Page{Number: max(f.Page, 1), PerPage: f.PerPage}
	total, err := s.count("SELECT COUNT(*)"+from+where, args...)
	if err != nil {
		return nil, page, err
	}
	page.Total = total
	rows, err := s.DB.Query(userSelect+where+" ORDER BY u.role, u.username LIMIT ? OFFSET ?",
		append(args, page.PerPage, page.Offset())...)
	list, err := collect(rows, err, scanUser)
	return list, page, err
}

// TeachersWithoutAccount lists teachers who cannot log in yet.
func (s *Store) TeachersWithoutAccount() ([]Option, error) {
	return s.options(`SELECT id, name FROM teachers
		WHERE id NOT IN (SELECT teacher_id FROM users WHERE teacher_id IS NOT NULL) ORDER BY name`)
}

// StudentsWithoutAccount lists students who cannot log in yet.
func (s *Store) StudentsWithoutAccount() ([]Student, error) {
	rows, err := s.DB.Query("SELECT" + studentColumns + `
		WHERE s.id NOT IN (SELECT student_id FROM users WHERE student_id IS NOT NULL)
		ORDER BY c.id, CAST(s.roll_number AS INTEGER)`)
	return collect(rows, err, scanStudent)
}

// ---------- sessions ----------

func (s *Store) CreateSession(tokenHash string, userID int64, expiresAt string) error {
	_, err := s.DB.Exec("INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)",
		tokenHash, userID, expiresAt)
	return err
}

// UserBySession returns the active user of a valid, unexpired session.
func (s *Store) UserBySession(tokenHash string) (User, error) {
	return scanUser(s.DB.QueryRow(userSelect+`
		JOIN sessions se ON se.user_id = u.id
		WHERE se.token_hash = ? AND se.expires_at > ? AND u.active = 1`, tokenHash, Now()))
}

func (s *Store) DeleteSession(tokenHash string) error {
	_, err := s.DB.Exec("DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}

func (s *Store) DeleteUserSessions(userID int64) error {
	_, err := s.DB.Exec("DELETE FROM sessions WHERE user_id = ?", userID)
	return err
}

func (s *Store) DeleteExpiredSessions() error {
	_, err := s.DB.Exec("DELETE FROM sessions WHERE expires_at <= ?", Now())
	return err
}
