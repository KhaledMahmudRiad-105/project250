package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

const perPage = 25

type studentsPage struct {
	Students []store.Student
	Classes  []store.Option
	Query    string
	ClassID  int64
	Pager    Pager
}

// StudentsList shows the search box, class filter, one page of students and the add form.
func (a *App) StudentsList(w http.ResponseWriter, r *http.Request) {
	a.renderStudents(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderStudents(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	q := r.URL.Query()
	filter := store.StudentFilter{
		Query:   q.Get("q"),
		ClassID: parseID(q.Get("class_id")),
		Page:    pageParam(r),
		PerPage: perPage,
	}

	students, page, err := a.Store.ListStudents(filter)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	a.render(w, r, status, "students", View{
		Title:  "Students",
		Form:   form,
		Errors: errs,
		Data: studentsPage{
			Students: students,
			Classes:  classes,
			Query:    filter.Query,
			ClassID:  filter.ClassID,
			Pager:    newPager(r, page.Number, page.Pages(), page.Total),
		},
	})
}

// readStudentForm validates the fields shared by "add" and "edit".
func (a *App) readStudentForm(r *http.Request, id int64) (store.Student, fieldErrors, error) {
	st := store.Student{
		ID:         id,
		Name:       formText(r, "name"),
		RollNumber: formText(r, "roll_number"),
		ClassID:    formID(r, "class_id"),
	}

	errs := fieldErrors{}
	errs.required("name", st.Name, "Name")
	errs.maxLen("name", st.Name, 100, "Name")
	errs.required("roll_number", st.RollNumber, "Roll number")
	errs.maxLen("roll_number", st.RollNumber, 20, "Roll number")

	if st.ClassID == 0 {
		errs["class_id"] = "Choose a class from the list."
	} else if ok, err := a.Store.ClassExists(st.ClassID); err != nil {
		return st, errs, err
	} else if !ok {
		errs["class_id"] = "That class does not exist."
	}

	if !errs.any() {
		taken, err := a.Store.RollTaken(st.ClassID, st.RollNumber, id)
		if err != nil {
			return st, errs, err
		}
		if taken {
			errs["roll_number"] = "Roll number " + st.RollNumber + " is already used in this class."
		}
	}
	return st, errs, nil
}

func (a *App) StudentCreate(w http.ResponseWriter, r *http.Request) {
	st, errs, err := a.readStudentForm(r, 0)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.any() {
		a.renderStudents(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
		return
	}

	id, err := a.Store.CreateStudent(st)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "student", id, st.Name)
	a.redirect(w, r, "/students", "Student "+st.Name+" was added.")
}

func (a *App) StudentEditForm(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetStudent(queryID(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	form := map[string]string{
		"id":          strconv.FormatInt(st.ID, 10),
		"name":        st.Name,
		"roll_number": st.RollNumber,
		"class_id":    strconv.FormatInt(st.ClassID, 10),
	}
	a.renderStudentForm(w, r, http.StatusOK, form, nil)
}

func (a *App) renderStudentForm(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "student_form", View{
		Title:  "Edit student",
		Form:   form,
		Errors: errs,
		Data:   map[string]any{"Classes": classes},
	})
}

func (a *App) StudentUpdate(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	if id == 0 {
		a.notFound(w, r)
		return
	}
	st, errs, err := a.readStudentForm(r, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if errs.any() {
		a.renderStudentForm(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
		return
	}

	err = a.Store.UpdateStudent(st)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "update", "student", id, st.Name)
	a.redirect(w, r, "/students", "Student "+st.Name+" was updated.")
}

func (a *App) StudentDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteStudent(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, back(r, "/students"),
			"This student has attendance, marks or other records and cannot be deleted.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "student", id, "")
		a.redirect(w, r, back(r, "/students"), "Student deleted.")
	}
}
