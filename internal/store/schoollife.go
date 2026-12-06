package store

import (
	"database/sql"
	"errors"
	"strings"
)

// ======================= timetable =======================

// Days of the school week in display order (0 = Sunday ... 6 = Saturday).
var SchoolDays = []struct {
	Num  int
	Name string
}{{6, "Saturday"}, {0, "Sunday"}, {1, "Monday"}, {2, "Tuesday"}, {3, "Wednesday"}, {4, "Thursday"}}

const Periods = 8

type Lesson struct {
	ID          int64
	ClassID     int64
	ClassName   string
	Day         int
	Period      int
	SubjectID   int64
	SubjectName string
	TeacherID   int64
	TeacherName string
	Room        string
}

const lessonSelect = `
	SELECT tt.id, tt.class_id, c.name, tt.day, tt.period, tt.subject_id, sub.name,
	       tt.teacher_id, t.name, COALESCE(tt.room, '')
	FROM timetable tt
	JOIN classes c ON c.id = tt.class_id
	JOIN subjects sub ON sub.id = tt.subject_id
	JOIN teachers t ON t.id = tt.teacher_id`

func scanLesson(r scanner) (Lesson, error) {
	var l Lesson
	err := r.Scan(&l.ID, &l.ClassID, &l.ClassName, &l.Day, &l.Period, &l.SubjectID, &l.SubjectName,
		&l.TeacherID, &l.TeacherName, &l.Room)
	return l, err
}

// Lessons returns the timetable of one class or one teacher.
func (s *Store) Lessons(classID, teacherID int64) ([]Lesson, error) {
	rows, err := s.DB.Query(lessonSelect+`
		WHERE (? = 0 OR tt.class_id = ?) AND (? = 0 OR tt.teacher_id = ?)
		ORDER BY tt.day, tt.period`, classID, classID, teacherID, teacherID)
	return collect(rows, err, scanLesson)
}

// ErrDoubleBooked means the class or the teacher already has a lesson then.
var ErrDoubleBooked = errors.New("double booked")

// AddLesson adds a period. The database refuses double-booking (UNIQUE rules)
// and teachers who do not teach the subject (foreign key to teacher_subjects).
func (s *Store) AddLesson(l Lesson) error {
	_, err := s.DB.Exec(`
		INSERT INTO timetable (class_id, day, period, subject_id, teacher_id, room)
		VALUES (?, ?, ?, ?, ?, ?)`,
		l.ClassID, l.Day, l.Period, l.SubjectID, l.TeacherID, nullStr(l.Room))
	if IsUnique(err) {
		return ErrDoubleBooked
	}
	if IsForeignKey(err) {
		return ErrNotQualified
	}
	return err
}

func (s *Store) DeleteLesson(id int64) error {
	return checkAffected(s.DB.Exec("DELETE FROM timetable WHERE id = ?", id))
}

// ======================= homework =======================

type Homework struct {
	ID          int64
	ClassID     int64
	ClassName   string
	SubjectID   int64
	SubjectName string
	Title       string
	Description string
	DueDate     string
	PostedBy    int64
	PostedName  string
	CreatedAt   string
}

// ListHomework returns homework for the given classes (nil = all), newest due date first.
func (s *Store) ListHomework(classIDs []int64, fromDue string) ([]Homework, error) {
	rows, err := s.DB.Query(`
		SELECT h.id, h.class_id, c.name, h.subject_id, sub.name, h.title, h.description, h.due_date,
		       COALESCE(h.posted_by, 0), COALESCE(t.name, u.username, ''), h.created_at
		FROM homework h
		JOIN classes c ON c.id = h.class_id
		JOIN subjects sub ON sub.id = h.subject_id
		LEFT JOIN users u ON u.id = h.posted_by
		LEFT JOIN teachers t ON t.id = u.teacher_id
		WHERE h.due_date >= ?
		ORDER BY h.due_date, c.id`, fromDue)
	list, err := collect(rows, err, func(r scanner) (Homework, error) {
		var h Homework
		err := r.Scan(&h.ID, &h.ClassID, &h.ClassName, &h.SubjectID, &h.SubjectName, &h.Title,
			&h.Description, &h.DueDate, &h.PostedBy, &h.PostedName, &h.CreatedAt)
		return h, err
	})
	if err != nil || classIDs == nil {
		return list, err
	}
	return filterByClass(list, classIDs, func(h Homework) int64 { return h.ClassID }), nil
}

func filterByClass[T any](list []T, classIDs []int64, classOf func(T) int64) []T {
	var out []T
	for _, item := range list {
		for _, id := range classIDs {
			if classOf(item) == id {
				out = append(out, item)
				break
			}
		}
	}
	return out
}

func (s *Store) CreateHomework(h Homework) (int64, error) {
	res, err := s.DB.Exec(`
		INSERT INTO homework (class_id, subject_id, title, description, due_date, posted_by)
		SELECT class_id, subject_id, ?, ?, ?, ? FROM class_subjects WHERE class_id = ? AND subject_id = ?`,
		h.Title, h.Description, h.DueDate, nullInt(h.PostedBy), h.ClassID, h.SubjectID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNotFound // the class does not study that subject
	}
	return res.LastInsertId()
}

func (s *Store) GetHomework(id int64) (Homework, error) {
	var h Homework
	err := s.DB.QueryRow("SELECT id, class_id, subject_id, COALESCE(posted_by, 0) FROM homework WHERE id = ?", id).
		Scan(&h.ID, &h.ClassID, &h.SubjectID, &h.PostedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	return h, err
}

func (s *Store) DeleteHomework(id int64) error {
	return checkAffected(s.DB.Exec("DELETE FROM homework WHERE id = ?", id))
}

// ======================= notices =======================

type Notice struct {
	ID         int64
	Title      string
	Body       string
	Audience   string
	ClassID    int64
	ClassName  string
	Pinned     bool
	ExpiresOn  string
	PostedBy   int64
	PostedName string
	CreatedAt  string
}

// NoticeFilter describes who is reading. Admins see everything.
type NoticeFilter struct {
	Role     string  // admin, teacher, student, parent
	ClassIDs []int64 // the reader's classes (teacher's classes, student's/children's classes)
	Today    string
	OnlyPin  bool
}

func (s *Store) ListNotices(f NoticeFilter) ([]Notice, error) {
	rows, err := s.DB.Query(`
		SELECT n.id, n.title, n.body, n.audience, COALESCE(n.class_id, 0), COALESCE(c.name, ''),
		       n.pinned, COALESCE(n.expires_on, ''), COALESCE(n.posted_by, 0),
		       COALESCE(t.name, u.username, ''), n.created_at
		FROM notices n
		LEFT JOIN classes c ON c.id = n.class_id
		LEFT JOIN users u ON u.id = n.posted_by
		LEFT JOIN teachers t ON t.id = u.teacher_id
		WHERE (n.expires_on IS NULL OR n.expires_on >= ? OR ? = 'admin')
		  AND (? = 0 OR n.pinned = 1)
		ORDER BY n.pinned DESC, n.created_at DESC`, f.Today, f.Role, f.OnlyPin)
	list, err := collect(rows, err, func(r scanner) (Notice, error) {
		var n Notice
		err := r.Scan(&n.ID, &n.Title, &n.Body, &n.Audience, &n.ClassID, &n.ClassName, &n.Pinned,
			&n.ExpiresOn, &n.PostedBy, &n.PostedName, &n.CreatedAt)
		return n, err
	})
	if err != nil || f.Role == "admin" {
		return list, err
	}

	// Keep only notices meant for this reader.
	var out []Notice
	for _, n := range list {
		visible := false
		switch n.Audience {
		case "all":
			visible = true
		case "teachers":
			visible = f.Role == "teacher"
		case "students":
			visible = f.Role == "student" || f.Role == "parent"
		case "class":
			for _, id := range f.ClassIDs {
				if id == n.ClassID {
					visible = true
				}
			}
		}
		if visible {
			out = append(out, n)
		}
	}
	return out, nil
}

func (s *Store) CreateNotice(n Notice) (int64, error) {
	res, err := s.DB.Exec(`
		INSERT INTO notices (title, body, audience, class_id, pinned, expires_on, posted_by)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		n.Title, n.Body, n.Audience, nullInt(n.ClassID), n.Pinned, nullStr(n.ExpiresOn), nullInt(n.PostedBy))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) GetNoticeAuthor(id int64) (int64, error) {
	var by int64
	err := s.DB.QueryRow("SELECT COALESCE(posted_by, 0) FROM notices WHERE id = ?", id).Scan(&by)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return by, err
}

func (s *Store) DeleteNotice(id int64) error {
	return checkAffected(s.DB.Exec("DELETE FROM notices WHERE id = ?", id))
}

// ======================= calendar =======================

type Event struct {
	ID          int64
	Title       string
	Date        string
	EndDate     string
	Kind        string // holiday, exam, event
	Description string
	FromExams   bool // generated from the exams table, not editable here
}

// Events lists calendar events (and exam dates) between from and to.
func (s *Store) Events(from, to string) ([]Event, error) {
	rows, err := s.DB.Query(`
		SELECT id, title, event_date, COALESCE(end_date, ''), kind, description, 0
		FROM events WHERE COALESCE(end_date, event_date) >= ? AND event_date <= ?
		UNION ALL
		SELECT id, name, exam_date, '', 'exam', '', 1
		FROM exams WHERE exam_date BETWEEN ? AND ?
		ORDER BY 3, 2`, from, to, from, to)
	return collect(rows, err, func(r scanner) (Event, error) {
		var e Event
		err := r.Scan(&e.ID, &e.Title, &e.Date, &e.EndDate, &e.Kind, &e.Description, &e.FromExams)
		return e, err
	})
}

func (s *Store) CreateEvent(e Event, userID int64) (int64, error) {
	res, err := s.DB.Exec(`
		INSERT INTO events (title, event_date, end_date, kind, description, created_by)
		VALUES (?, ?, ?, ?, ?, ?)`,
		e.Title, e.Date, nullStr(e.EndDate), e.Kind, e.Description, nullInt(userID))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteEvent(id int64) error {
	return checkAffected(s.DB.Exec("DELETE FROM events WHERE id = ?", id))
}

// ======================= messages =======================

type Message struct {
	ID            int64
	SenderID      int64
	SenderName    string
	RecipientID   int64
	RecipientName string
	Subject       string
	Body          string
	CreatedAt     string
	ReadAt        string
}

const messageSelect = `
	SELECT m.id, m.sender_id, COALESCE(ts.name, ss.name, ps.name, us.username),
	       m.recipient_id, COALESCE(tr.name, sr.name, pr.name, ur.username),
	       m.subject, m.body, m.created_at, COALESCE(m.read_at, '')
	FROM messages m
	JOIN users us ON us.id = m.sender_id
	LEFT JOIN teachers ts ON ts.id = us.teacher_id
	LEFT JOIN students ss ON ss.id = us.student_id
	LEFT JOIN parents ps ON ps.id = us.parent_id
	JOIN users ur ON ur.id = m.recipient_id
	LEFT JOIN teachers tr ON tr.id = ur.teacher_id
	LEFT JOIN students sr ON sr.id = ur.student_id
	LEFT JOIN parents pr ON pr.id = ur.parent_id`

func scanMessage(r scanner) (Message, error) {
	var m Message
	err := r.Scan(&m.ID, &m.SenderID, &m.SenderName, &m.RecipientID, &m.RecipientName,
		&m.Subject, &m.Body, &m.CreatedAt, &m.ReadAt)
	return m, err
}

// Inbox (sent = false) or sent box (sent = true) of a user.
func (s *Store) Messages(userID int64, sent bool) ([]Message, error) {
	column := "m.recipient_id"
	if sent {
		column = "m.sender_id"
	}
	rows, err := s.DB.Query(messageSelect+" WHERE "+column+" = ? ORDER BY m.id DESC LIMIT 200", userID)
	return collect(rows, err, scanMessage)
}

func (s *Store) GetMessage(id int64) (Message, error) {
	m, err := scanMessage(s.DB.QueryRow(messageSelect+" WHERE m.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

func (s *Store) SendMessage(from, to int64, subject, body string) (int64, error) {
	res, err := s.DB.Exec("INSERT INTO messages (sender_id, recipient_id, subject, body) VALUES (?, ?, ?, ?)",
		from, to, subject, body)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) MarkRead(id, recipientID int64) error {
	_, err := s.DB.Exec("UPDATE messages SET read_at = ? WHERE id = ? AND recipient_id = ? AND read_at IS NULL",
		Now(), id, recipientID)
	return err
}

// UnreadCount is shown next to the envelope in the nav bar.
func (s *Store) UnreadCount(userID int64) (int, error) {
	return s.count("SELECT COUNT(*) FROM messages WHERE recipient_id = ? AND read_at IS NULL", userID)
}

// Contact is someone a user may write to.
type Contact struct {
	UserID int64
	Name   string // display name with role / class
}

// Contacts returns who a user may message:
//   - admin: every active account
//   - teacher: admins, plus students of their classes and those students' parents
//   - student/parent: admins, plus the teachers of their (children's) classes
func (s *Store) Contacts(u User, classIDs []int64) ([]Contact, error) {
	var query string
	var args []any
	switch u.Role {
	case "admin":
		query = `SELECT u.id, COALESCE(t.name, st.name, p.name, u.username) || ' (' || u.role || ')'
			FROM users u LEFT JOIN teachers t ON t.id = u.teacher_id
			LEFT JOIN students st ON st.id = u.student_id LEFT JOIN parents p ON p.id = u.parent_id
			WHERE u.active = 1 AND u.id <> ? ORDER BY u.role, 2`
		args = []any{u.ID}
	default:
		// classIDs are the user's classes; build "?, ?, ?" for them.
		if len(classIDs) == 0 {
			classIDs = []int64{0}
		}
		marks := "?" + strings.Repeat(", ?", len(classIDs)-1)
		ids := make([]any, len(classIDs))
		for i, id := range classIDs {
			ids[i] = id
		}
		if u.Role == "teacher" {
			query = `
				SELECT u.id, u.username || ' (admin)' FROM users u WHERE u.role = 'admin' AND u.active = 1
				UNION
				SELECT u.id, st.name || ' (student, ' || c.name || ')' FROM users u
				JOIN students st ON st.id = u.student_id JOIN classes c ON c.id = st.class_id
				WHERE u.active = 1 AND st.class_id IN (` + marks + `)
				UNION
				SELECT u.id, p.name || ' (parent of ' || st.name || ')' FROM users u
				JOIN parents p ON p.id = u.parent_id
				JOIN parent_students ps ON ps.parent_id = p.id JOIN students st ON st.id = ps.student_id
				WHERE u.active = 1 AND st.class_id IN (` + marks + `)
				ORDER BY 2`
			args = append(ids, ids...)
		} else {
			query = `
				SELECT u.id, u.username || ' (admin)' FROM users u WHERE u.role = 'admin' AND u.active = 1
				UNION
				SELECT u.id, t.name || ' (teacher)' FROM users u JOIN teachers t ON t.id = u.teacher_id
				WHERE u.active = 1 AND (
					t.id IN (SELECT teacher_id FROM class_teachers WHERE class_id IN (` + marks + `))
					OR t.id IN (SELECT cst.teacher_id FROM class_subject_teachers cst
					            JOIN class_subjects cs ON cs.id = cst.class_subject_id
					            WHERE cs.class_id IN (` + marks + `)))
				ORDER BY 2`
			args = append(ids, ids...)
		}
	}
	rows, err := s.DB.Query(query, args...)
	return collect(rows, err, func(r scanner) (Contact, error) {
		var c Contact
		err := r.Scan(&c.UserID, &c.Name)
		return c, err
	})
}
