package handlers

import (
	"net/http"
)

// Who may open a route.
var (
	adminOnly = []string{"admin"}
	staff     = []string{"admin", "teacher"}
	everyone  = []string{"admin", "teacher", "student", "parent"}
)

// Routes lists every URL of the application in one place and wraps them in
// the middleware: security headers -> load user -> CSRF -> require login.
func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, roles []string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, a.only(roles, h))
	}

	// Public
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /health", a.Health)
	mux.HandleFunc("GET /lang", a.SetLanguage)
	mux.HandleFunc("GET /login", a.LoginChoose)
	mux.HandleFunc("GET /login/{role}", a.LoginForm)
	mux.HandleFunc("POST /login/{role}", a.Login)

	// Every signed-in user
	handle("GET /{$}", everyone, a.Dashboard)
	handle("POST /logout", everyone, a.Logout)
	handle("GET /password", everyone, a.PasswordForm)
	handle("POST /password", everyone, a.PasswordChange)
	handle("GET /settings", everyone, a.Settings)

	// People (admin)
	handle("GET /students", adminOnly, a.StudentsList)
	handle("POST /students", adminOnly, a.StudentCreate)
	handle("GET /students/edit", adminOnly, a.StudentEditForm)
	handle("POST /students/edit", adminOnly, a.StudentUpdate)
	handle("POST /students/delete", adminOnly, a.StudentDelete)
	handle("GET /students/view", adminOnly, a.StudentView)
	handle("POST /students/photo", adminOnly, a.StudentPhotoUpload)
	handle("GET /uploads/students/{file}", everyone, a.Photo)

	handle("GET /parents", adminOnly, a.ParentsList)
	handle("POST /parents", adminOnly, a.ParentCreate)
	handle("GET /parents/edit", adminOnly, a.ParentEditForm)
	handle("POST /parents/edit", adminOnly, a.ParentUpdate)
	handle("POST /parents/delete", adminOnly, a.ParentDelete)
	handle("POST /parents/link", adminOnly, a.ParentLinkChild)
	handle("POST /parents/unlink", adminOnly, a.ParentUnlinkChild)
	handle("GET /directory", adminOnly, a.Directory)
	handle("GET /birthdays", adminOnly, a.Birthdays)

	// Students and parents: their own pages
	family := []string{"student", "parent"}
	handle("GET /me", family, a.MyProfile)
	handle("GET /me/attendance", family, a.MyAttendance)
	handle("GET /me/results", family, a.MyResults)
	handle("GET /me/fees", family, a.MyFees)

	// Teachers: their own classes and subjects
	handle("GET /my/classes", []string{"teacher"}, a.MyClasses)
	handle("GET /my/subjects", []string{"teacher"}, a.MySubjects)

	// Attendance (teachers only for their own classes; past dates admin only)
	handle("GET /attendance/take", staff, a.AttendanceTake)
	handle("POST /attendance/take", staff, a.AttendanceSave)
	handle("GET /attendance/report", staff, a.AttendanceReport)

	handle("GET /teachers", adminOnly, a.TeachersList)
	handle("POST /teachers", adminOnly, a.TeacherCreate)
	handle("GET /teachers/edit", adminOnly, a.TeacherEditForm)
	handle("POST /teachers/edit", adminOnly, a.TeacherUpdate)
	handle("POST /teachers/delete", adminOnly, a.TeacherDelete)

	// Academic structure (admin)
	handle("GET /classes", adminOnly, a.ClassesPage)
	handle("POST /classes", adminOnly, a.ClassCreate)
	handle("POST /classes/rename", adminOnly, a.ClassRename)
	handle("POST /classes/delete", adminOnly, a.ClassDelete)
	handle("POST /classes/teacher", adminOnly, a.ClassTeacherSet)
	handle("POST /classes/teacher/remove", adminOnly, a.ClassTeacherRemove)
	handle("POST /sections", adminOnly, a.SectionCreate)
	handle("POST /sections/delete", adminOnly, a.SectionDelete)
	handle("POST /school-roles", adminOnly, a.SchoolRoleSet)
	handle("POST /school-roles/remove", adminOnly, a.SchoolRoleRemove)

	handle("GET /subjects", adminOnly, a.SubjectsList)
	handle("POST /subjects", adminOnly, a.SubjectCreate)
	handle("GET /subjects/edit", adminOnly, a.SubjectEditForm)
	handle("POST /subjects/edit", adminOnly, a.SubjectUpdate)
	handle("POST /subjects/delete", adminOnly, a.SubjectDelete)

	handle("GET /teacher-subjects", adminOnly, a.TeacherSubjectsList)
	handle("POST /teacher-subjects/assign", adminOnly, a.TeacherSubjectAssign)
	handle("POST /teacher-subjects/remove", adminOnly, a.TeacherSubjectRemove)

	handle("GET /subject-heads", adminOnly, a.SubjectHeadsList)
	handle("POST /subject-heads/assign", adminOnly, a.SubjectHeadAssign)
	handle("POST /subject-heads/remove", adminOnly, a.SubjectHeadRemove)

	handle("GET /class-subjects", adminOnly, a.ClassSubjectsList)
	handle("POST /class-subjects/assign", adminOnly, a.ClassSubjectAssign)
	handle("POST /class-subjects/remove", adminOnly, a.ClassSubjectRemove)

	handle("GET /class-subject-teachers", adminOnly, a.ClassSubjectTeachersList)
	handle("POST /class-subject-teachers/assign", adminOnly, a.ClassSubjectTeacherAssign)
	handle("POST /class-subject-teachers/remove", adminOnly, a.ClassSubjectTeacherRemove)

	// Exams, marks and results
	handle("GET /exams", adminOnly, a.ExamsPage)
	handle("POST /exams", adminOnly, a.ExamCreate)
	handle("GET /exams/view", adminOnly, a.ExamView)
	handle("POST /exams/papers", adminOnly, a.PaperAdd)
	handle("POST /exams/papers/delete", adminOnly, a.PaperDelete)
	handle("POST /exams/publish", adminOnly, a.ExamPublish)
	handle("POST /exams/delete", adminOnly, a.ExamDelete)
	handle("GET /marks", staff, a.MarksPage)
	handle("POST /marks", staff, a.MarksSave)
	handle("GET /grading", adminOnly, a.GradingPage)
	handle("POST /grading", adminOnly, a.GradeAdd)
	handle("POST /grading/delete", adminOnly, a.GradeDelete)
	handle("GET /remarks", staff, a.RemarksPage)
	handle("POST /remarks", staff, a.RemarksSave)
	handle("GET /results", staff, a.ResultsPage)
	handle("GET /results/card", everyone, a.ReportCard)

	// Daily school life
	handle("GET /timetable", everyone, a.Timetable)
	handle("POST /timetable", adminOnly, a.LessonAdd)
	handle("POST /timetable/delete", adminOnly, a.LessonDelete)
	handle("GET /homework", everyone, a.HomeworkPage)
	handle("POST /homework", staff, a.HomeworkCreate)
	handle("POST /homework/delete", staff, a.HomeworkDelete)
	handle("GET /notices", everyone, a.NoticesPage)
	handle("POST /notices", staff, a.NoticeCreate)
	handle("POST /notices/delete", staff, a.NoticeDelete)
	handle("GET /calendar", everyone, a.CalendarPage)
	handle("POST /calendar", adminOnly, a.EventCreate)
	handle("POST /calendar/delete", adminOnly, a.EventDelete)
	handle("GET /messages", everyone, a.MessagesPage)
	handle("GET /messages/view", everyone, a.MessageView)
	handle("GET /messages/new", everyone, a.MessageNew)
	handle("POST /messages", everyone, a.MessageSend)

	// Fees
	handle("GET /fees", adminOnly, a.FeesPage)
	handle("POST /fees/types", adminOnly, a.FeeTypeCreate)
	handle("POST /fees/types/delete", adminOnly, a.FeeTypeDelete)
	handle("POST /fees/bill", adminOnly, a.FeeBill)
	handle("GET /fees/student", adminOnly, a.FeeStudent)
	handle("POST /fees/pay", adminOnly, a.FeePay)
	handle("GET /fees/receipt", everyone, a.FeeReceipt)
	handle("GET /dues", adminOnly, a.DuesReport)

	// Admin tools
	handle("GET /id-cards", adminOnly, a.IDCards)
	handle("GET /import", adminOnly, a.ImportPage)
	handle("POST /import/preview", adminOnly, a.ImportPreview)
	handle("POST /import", adminOnly, a.ImportConfirm)
	handle("GET /audit", adminOnly, a.AuditLog)
	handle("GET /backup", adminOnly, a.BackupPage)
	handle("POST /backup", adminOnly, a.BackupDownload)

	// Accounts (admin)
	handle("GET /accounts", adminOnly, a.AccountsList)
	handle("POST /accounts", adminOnly, a.AccountCreate)
	handle("POST /accounts/reset", adminOnly, a.AccountResetPassword)
	handle("POST /accounts/active", adminOnly, a.AccountSetActive)
	handle("POST /accounts/bulk-students", adminOnly, a.AccountsBulkStudents)

	// Anything else gets the styled 404 page.
	mux.HandleFunc("/", a.notFound)

	return secureHeaders(a.loadUser(a.csrf(a.requireLogin(mux))))
}

func (a *App) Health(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.Ping(); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok"))
}
