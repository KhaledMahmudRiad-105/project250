package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

func (a *App) SubjectsList(w http.ResponseWriter, r *http.Request) {
	a.renderSubjects(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderSubjects(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	subjects, err := a.Store.ListSubjects()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "subjects", View{Title: "Subjects", Form: form, Errors: errs, Data: subjects})
}

func readSubjectName(r *http.Request) (string, fieldErrors) {
	name := formText(r, "name")
	errs := fieldErrors{}
	errs.required("name", name, "Subject name")
	errs.maxLen("name", name, 100, "Subject name")
	return name, errs
}

func (a *App) SubjectCreate(w http.ResponseWriter, r *http.Request) {
	name, errs := readSubjectName(r)
	if !errs.any() {
		id, err := a.Store.CreateSubject(name)
		if store.IsUnique(err) {
			errs["name"] = "A subject with this name already exists."
		} else if err != nil {
			a.serverError(w, r, err)
			return
		} else {
			a.audit(r, "create", "subject", id, name)
			a.redirect(w, r, "/subjects", "Subject "+name+" was added.")
			return
		}
	}
	a.renderSubjects(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
}

func (a *App) SubjectEditForm(w http.ResponseWriter, r *http.Request) {
	sub, err := a.Store.GetSubject(queryID(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "subject_form", View{
		Title: "Edit subject",
		Form:  map[string]string{"id": strconv.FormatInt(sub.ID, 10), "name": sub.Name},
	})
}

func (a *App) SubjectUpdate(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	name, errs := readSubjectName(r)
	if !errs.any() {
		err := a.Store.UpdateSubject(id, name)
		switch {
		case store.IsUnique(err):
			errs["name"] = "A subject with this name already exists."
		case errors.Is(err, store.ErrNotFound):
			a.notFound(w, r)
			return
		case err != nil:
			a.serverError(w, r, err)
			return
		default:
			a.audit(r, "update", "subject", id, name)
			a.redirect(w, r, "/subjects", "Subject updated.")
			return
		}
	}
	a.render(w, r, http.StatusUnprocessableEntity, "subject_form", View{
		Title: "Edit subject", Form: formValues(r), Errors: errs})
}

func (a *App) SubjectDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteSubject(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, "/subjects",
			"This subject is assigned to teachers or classes, or has marks. Remove those first.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "subject", id, "")
		a.redirect(w, r, "/subjects", "Subject deleted.")
	}
}
