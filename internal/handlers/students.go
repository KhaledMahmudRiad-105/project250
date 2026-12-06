package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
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

var phonePattern = regexp.MustCompile(`^[0-9+\-\s()]{6,20}$`)

// readStudentForm validates the fields shared by "add" and "edit".
func (a *App) readStudentForm(r *http.Request, id int64) (store.Student, fieldErrors, error) {
	st := store.Student{
		ID:            id,
		Name:          formText(r, "name"),
		RollNumber:    formText(r, "roll_number"),
		ClassID:       formID(r, "class_id"),
		SectionID:     formID(r, "section_id"),
		DateOfBirth:   formText(r, "date_of_birth"),
		Gender:        formText(r, "gender"),
		Address:       formText(r, "address"),
		GuardianName:  formText(r, "guardian_name"),
		GuardianPhone: formText(r, "guardian_phone"),
	}

	errs := fieldErrors{}
	errs.required("name", st.Name, "Name")
	errs.maxLen("name", st.Name, 100, "Name")
	errs.required("roll_number", st.RollNumber, "Roll number")
	errs.maxLen("roll_number", st.RollNumber, 20, "Roll number")
	errs.date("date_of_birth", st.DateOfBirth, "Date of birth")
	if st.DateOfBirth > today() {
		errs["date_of_birth"] = "Date of birth cannot be in the future."
	}
	if st.Gender != "" && st.Gender != "male" && st.Gender != "female" && st.Gender != "other" {
		errs["gender"] = "Choose a gender from the list."
	}
	errs.maxLen("address", st.Address, 200, "Address")
	errs.maxLen("guardian_name", st.GuardianName, 100, "Guardian name")
	if st.GuardianPhone != "" && !phonePattern.MatchString(st.GuardianPhone) {
		errs["guardian_phone"] = "Enter a valid phone number (digits, +, - and spaces)."
	}

	if st.ClassID == 0 {
		errs["class_id"] = "Choose a class from the list."
	} else if ok, err := a.Store.ClassExists(st.ClassID); err != nil {
		return st, errs, err
	} else if !ok {
		errs["class_id"] = "That class does not exist."
	} else if ok, err := a.Store.SectionInClass(st.SectionID, st.ClassID); err != nil {
		return st, errs, err
	} else if !ok {
		errs["section_id"] = "That section belongs to another class."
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
	a.redirect(w, r, "/students/edit?id="+strconv.FormatInt(id, 10),
		"Student "+st.Name+" was added. You can complete the profile below.")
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
		"id":             strconv.FormatInt(st.ID, 10),
		"name":           st.Name,
		"roll_number":    st.RollNumber,
		"class_id":       strconv.FormatInt(st.ClassID, 10),
		"section_id":     strconv.FormatInt(st.SectionID, 10),
		"date_of_birth":  st.DateOfBirth,
		"gender":         st.Gender,
		"address":        st.Address,
		"guardian_name":  st.GuardianName,
		"guardian_phone": st.GuardianPhone,
		"photo":          st.Photo,
	}
	a.renderStudentForm(w, r, http.StatusOK, form, nil)
}

func (a *App) renderStudentForm(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	sections, err := a.Store.ListSections()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "student_form", View{
		Title:  "Edit student",
		Form:   form,
		Errors: errs,
		Data:   map[string]any{"Classes": classes, "Sections": sections},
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
	a.redirect(w, r, "/students/view?id="+strconv.FormatInt(id, 10), "Student "+st.Name+" was updated.")
}

func (a *App) StudentDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	st, _ := a.Store.GetStudent(id)
	err := a.Store.DeleteStudent(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, back(r, "/students"),
			"This student has attendance, marks or fee records and cannot be deleted.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case store.IsForeignKey(err):
		a.redirectError(w, r, back(r, "/students"),
			"This student still has fees or other records and cannot be deleted.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.removePhoto(st.Photo)
		a.audit(r, "delete", "student", id, st.Name)
		a.redirect(w, r, "/students", "Student deleted.")
	}
}

// StudentView is the admin's read-only profile page.
func (a *App) StudentView(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.GetStudent(queryID(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.renderProfile(w, r, st, nil)
}

// renderProfile shows one student's profile (used by admins, students and parents).
func (a *App) renderProfile(w http.ResponseWriter, r *http.Request, st store.Student, children []store.Child) {
	parents, err := a.Store.StudentParents(st.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "student_profile", View{
		Title: "Profile",
		Data:  map[string]any{"Student": st, "Parents": parents, "Children": children},
	})
}

// ---------- photos ----------

const maxPhotoBytes = 2 << 20 // 2 MB

// allowedPhotoTypes maps the detected content type to the file extension we save.
var allowedPhotoTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

func (a *App) photoDir() string { return filepath.Join(a.Config.UploadDir, "students") }

// StudentPhotoUpload checks the real file type (not the name) and size, then saves it
// under a random name so uploaded files can never overwrite each other or be guessed.
func (a *App) StudentPhotoUpload(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	target := "/students/edit?id=" + strconv.FormatInt(id, 10)

	file, header, err := r.FormFile("photo")
	if err != nil {
		a.redirectError(w, r, target, "Choose a photo to upload.")
		return
	}
	defer file.Close()
	if header.Size > maxPhotoBytes {
		a.redirectError(w, r, target, "The photo must be smaller than 2 MB.")
		return
	}

	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	ext, ok := allowedPhotoTypes[http.DetectContentType(head)]
	if !ok {
		a.redirectError(w, r, target, "Only JPEG, PNG or WebP images are allowed.")
		return
	}

	if err := os.MkdirAll(a.photoDir(), 0o755); err != nil {
		a.serverError(w, r, err)
		return
	}
	name := fmt.Sprintf("%d-%s%s", id, randomToken(8), ext)
	out, err := os.Create(filepath.Join(a.photoDir(), name))
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	written, err := io.Copy(out, io.LimitReader(io.MultiReader(bytes.NewReader(head), file), maxPhotoBytes+1))
	out.Close()
	if err != nil || written > maxPhotoBytes {
		os.Remove(filepath.Join(a.photoDir(), name))
		a.redirectError(w, r, target, "The photo must be smaller than 2 MB.")
		return
	}

	old, err := a.Store.SetStudentPhoto(id, name)
	if err != nil {
		os.Remove(filepath.Join(a.photoDir(), name))
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r)
		} else {
			a.serverError(w, r, err)
		}
		return
	}
	a.removePhoto(old)
	a.audit(r, "update", "student_photo", id, name)
	a.redirect(w, r, target, "Photo uploaded.")
}

func (a *App) removePhoto(name string) {
	if name != "" {
		os.Remove(filepath.Join(a.photoDir(), filepath.Base(name)))
	}
}

// Photo serves an uploaded student photo to signed-in users.
func (a *App) Photo(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("file")) // never allow "../"
	switch filepath.Ext(name) {
	case ".jpg", ".png", ".webp":
	default:
		a.notFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, filepath.Join(a.photoDir(), name))
}
