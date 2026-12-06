package store

import (
	"database/sql"
	"errors"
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
