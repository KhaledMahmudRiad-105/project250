package store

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
}
