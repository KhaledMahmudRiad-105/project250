package handlers

import (
	"net/http"
)

// Routes lists every URL of the application in one place.
func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /health", a.Health)
	mux.HandleFunc("GET /lang", a.SetLanguage)
	mux.HandleFunc("GET /{$}", a.Dashboard)

	mux.HandleFunc("GET /students", a.StudentsList)
	mux.HandleFunc("POST /students", a.StudentCreate)
	mux.HandleFunc("GET /students/edit", a.StudentEditForm)
	mux.HandleFunc("POST /students/edit", a.StudentUpdate)
	mux.HandleFunc("POST /students/delete", a.StudentDelete)

	mux.HandleFunc("GET /teachers", a.TeachersList)
	mux.HandleFunc("POST /teachers", a.TeacherCreate)
	mux.HandleFunc("GET /teachers/edit", a.TeacherEditForm)
	mux.HandleFunc("POST /teachers/edit", a.TeacherUpdate)
	mux.HandleFunc("POST /teachers/delete", a.TeacherDelete)

	mux.HandleFunc("GET /subjects", a.SubjectsList)
	mux.HandleFunc("POST /subjects", a.SubjectCreate)
	mux.HandleFunc("GET /subjects/edit", a.SubjectEditForm)
	mux.HandleFunc("POST /subjects/edit", a.SubjectUpdate)
	mux.HandleFunc("POST /subjects/delete", a.SubjectDelete)

	mux.HandleFunc("GET /teacher-subjects", a.TeacherSubjectsList)
	mux.HandleFunc("POST /teacher-subjects/assign", a.TeacherSubjectAssign)
	mux.HandleFunc("POST /teacher-subjects/remove", a.TeacherSubjectRemove)

	mux.HandleFunc("GET /subject-heads", a.SubjectHeadsList)
	mux.HandleFunc("POST /subject-heads/assign", a.SubjectHeadAssign)
	mux.HandleFunc("POST /subject-heads/remove", a.SubjectHeadRemove)

	mux.HandleFunc("GET /class-subjects", a.ClassSubjectsList)
	mux.HandleFunc("POST /class-subjects/assign", a.ClassSubjectAssign)
	mux.HandleFunc("POST /class-subjects/remove", a.ClassSubjectRemove)

	mux.HandleFunc("GET /class-subject-teachers", a.ClassSubjectTeachersList)
	mux.HandleFunc("POST /class-subject-teachers/assign", a.ClassSubjectTeacherAssign)
	mux.HandleFunc("POST /class-subject-teachers/remove", a.ClassSubjectTeacherRemove)

	// Anything else gets the styled 404 page.
	mux.HandleFunc("/", a.notFound)

	return mux
}

func (a *App) Health(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.Ping(); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok"))
}

// Dashboard shows the cards grouped by section.
func (a *App) Dashboard(w http.ResponseWriter, r *http.Request) {
	role := "admin"
	if u := currentUser(r); u != nil {
		role = u.Role
	}
	a.render(w, r, http.StatusOK, "dashboard", View{
		Title: "Dashboard",
		Data:  map[string]any{"Sections": sectionsFor(role)},
	})
}
