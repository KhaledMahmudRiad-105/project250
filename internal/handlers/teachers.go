package handlers

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

type teachersPage struct {
	Teachers  []store.Teacher
	Subjects  []store.Option
	Query     string
	SubjectID int64
	Pager     Pager
}

func (a *App) TeachersList(w http.ResponseWriter, r *http.Request) {
	a.renderTeachers(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderTeachers(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	q := r.URL.Query()
	filter := store.TeacherFilter{
		Query:     q.Get("q"),
		SubjectID: parseID(q.Get("subject_id")),
		Page:      pageParam(r),
		PerPage:   perPage,
	}
	teachers, page, err := a.Store.ListTeachers(filter)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	subjects, err := a.Store.SubjectOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "teachers", View{
		Title: "Teachers", Form: form, Errors: errs,
		Data: teachersPage{
			Teachers: teachers, Subjects: subjects,
			Query: filter.Query, SubjectID: filter.SubjectID,
			Pager: newPager(r, page.Number, page.Pages(), page.Total),
		},
	})
}

func (a *App) readTeacherForm(r *http.Request, id int64) (store.Teacher, fieldErrors, error) {
	t := store.Teacher{ID: id, Name: formText(r, "name"), Email: formText(r, "email")}
	errs := fieldErrors{}
	errs.required("name", t.Name, "Name")
	errs.maxLen("name", t.Name, 100, "Name")
	if t.Email != "" {
		if _, err := mail.ParseAddress(t.Email); err != nil {
			errs["email"] = "Enter a valid email address."
		} else if taken, err := a.Store.EmailTaken(t.Email, id); err != nil {
			return t, errs, err
		} else if taken {
			errs["email"] = "Another teacher already uses this email."
		}
	}
	return t, errs, nil
}

func (a *App) TeacherCreate(w http.ResponseWriter, r *http.Request) {
	t, errs, err := a.readTeacherForm(r, 0)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.any() {
		a.renderTeachers(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
		return
	}
	id, err := a.Store.CreateTeacher(t)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "teacher", id, t.Name)
	a.redirect(w, r, "/teachers", "Teacher "+t.Name+" was added.")
}

func (a *App) TeacherEditForm(w http.ResponseWriter, r *http.Request) {
	t, err := a.Store.GetTeacher(queryID(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "teacher_form", View{
		Title: "Edit teacher",
		Form:  map[string]string{"id": strconv.FormatInt(t.ID, 10), "name": t.Name, "email": t.Email},
	})
}

func (a *App) TeacherUpdate(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	t, errs, err := a.readTeacherForm(r, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.any() {
		a.render(w, r, http.StatusUnprocessableEntity, "teacher_form", View{
			Title: "Edit teacher", Form: formValues(r), Errors: errs})
		return
	}
	err = a.Store.UpdateTeacher(t)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "update", "teacher", id, t.Name)
	a.redirect(w, r, "/teachers", "Teacher "+t.Name+" was updated.")
}

func (a *App) TeacherDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteTeacher(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, back(r, "/teachers"),
			"Remove this teacher's subjects, classes and roles before deleting them.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "teacher", id, "")
		a.redirect(w, r, back(r, "/teachers"), "Teacher deleted.")
	}
}
