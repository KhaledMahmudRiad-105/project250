package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// readerClasses returns the classes whose homework/timetable a user should see:
// nil for admins (everything), a teacher's classes, a student's class, or the
// classes of a parent's children.
func (a *App) readerClasses(u *store.User) ([]int64, error) {
	switch u.Role {
	case "admin":
		return nil, nil
	case "teacher":
		return a.classScope(u)
	case "student":
		st, err := a.Store.GetStudent(u.StudentID)
		return []int64{st.ClassID}, err
	case "parent":
		children, err := a.Store.ParentChildren(u.ParentID)
		ids := []int64{}
		for _, c := range children {
			ids = append(ids, c.ClassID)
		}
		return ids, err
	}
	return []int64{}, nil
}

// ======================= timetable =======================

type ttRow struct {
	Day   string
	Cells []*store.Lesson // index 0 = period 1
}

func buildGrid(lessons []store.Lesson) []ttRow {
	var rows []ttRow
	for _, d := range store.SchoolDays {
		row := ttRow{Day: d.Name, Cells: make([]*store.Lesson, store.Periods)}
		for i := range lessons {
			if lessons[i].Day == d.Num {
				row.Cells[lessons[i].Period-1] = &lessons[i]
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (a *App) Timetable(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	classID, teacherID := queryID(r, "class_id"), queryID(r, "teacher_id")

	switch u.Role {
	case "teacher":
		if classID == 0 && teacherID == 0 {
			teacherID = u.TeacherID // a teacher starts with their own week
		}
	case "student", "parent":
		ids, err := a.readerClasses(u)
		if err != nil || len(ids) == 0 {
			a.notFound(w, r)
			return
		}
		if !slices.Contains(ids, classID) {
			classID = ids[0]
		}
		teacherID = 0
	}
	if classID != 0 {
		teacherID = 0
	}

	data := map[string]any{"ClassID": classID, "TeacherID": teacherID, "Days": store.SchoolDays}
	if classID != 0 || teacherID != 0 {
		lessons, err := a.Store.Lessons(classID, teacherID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Grid"] = buildGrid(lessons)
		data["Lessons"] = lessons
	}
	periods := make([]int, store.Periods)
	for i := range periods {
		periods[i] = i + 1
	}
	data["Periods"] = periods

	if u.Role == "admin" || u.Role == "teacher" {
		classes, err := a.Store.ClassOptions()
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		teachers, err := a.Store.TeacherOptions()
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Classes"], data["Teachers"] = classes, teachers
	}
	if u.Role == "admin" && classID != 0 {
		subjects, err := a.Store.ListClassSubjects(classID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		pairs, err := a.Store.ListTeacherSubjects()
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["ClassSubjects"], data["Pairs"] = subjects, pairs
	}
	a.render(w, r, http.StatusOK, "timetable", View{Title: "Timetable", Data: data})
}

func (a *App) LessonAdd(w http.ResponseWriter, r *http.Request) {
	l := store.Lesson{
		ClassID: formID(r, "class_id"), SubjectID: formID(r, "subject_id"), TeacherID: formID(r, "teacher_id"),
		Room: formText(r, "room"),
	}
	target := "/timetable?class_id=" + strconv.FormatInt(l.ClassID, 10)
	var err1, err2 error
	l.Day, err1 = strconv.Atoi(r.FormValue("day"))
	l.Period, err2 = strconv.Atoi(r.FormValue("period"))
	if err1 != nil || err2 != nil || l.Day < 0 || l.Day > 6 || l.Period < 1 || l.Period > store.Periods ||
		l.SubjectID == 0 || l.TeacherID == 0 || len(l.Room) > 20 {
		a.redirectError(w, r, target, "Choose a day, period, subject and teacher.")
		return
	}
	err := a.Store.AddLesson(l)
	switch {
	case errors.Is(err, store.ErrDoubleBooked):
		a.redirectError(w, r, target, "Double booking: this class or this teacher already has a lesson in that period.")
	case errors.Is(err, store.ErrNotQualified):
		a.redirectError(w, r, target, "That teacher does not teach this subject.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "create", "timetable", l.ClassID, fmt.Sprintf("day %d period %d", l.Day, l.Period))
		a.redirect(w, r, target, "Lesson added.")
	}
}

func (a *App) LessonDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	if err := a.Store.DeleteLesson(id); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "delete", "timetable", id, "")
	a.redirect(w, r, back(r, "/timetable"), "Lesson removed.")
}

// ======================= homework =======================

func (a *App) HomeworkPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	classes, err := a.readerClasses(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if filter := queryID(r, "class_id"); filter != 0 && (classes == nil || slices.Contains(classes, filter)) {
		classes = []int64{filter}
	}
	from := time.Now().AddDate(0, 0, -14).Format("2006-01-02") // show the last 2 weeks too
	list, err := a.Store.ListHomework(classes, from)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := map[string]any{"Homework": list, "Today": today()}
	if u.Role == "admin" || u.Role == "teacher" {
		teacherID := int64(0)
		if u.Role == "teacher" {
			teacherID = u.TeacherID
		}
		options, err := a.Store.TeacherClassSubjects(teacherID) // all class subjects for admins
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["ClassSubjects"] = options
	}
	a.render(w, r, http.StatusOK, "homework", View{Title: "Homework", Data: data})
}

func (a *App) HomeworkCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	cs, err := a.Store.GetClassSubject(formID(r, "class_subject_id"))
	if err != nil {
		a.redirectError(w, r, "/homework", "Choose a class and subject.")
		return
	}
	if u.Role == "teacher" {
		if ok, err := a.Store.TeachesInClass(u.TeacherID, cs.ClassID, cs.SubjectID); err != nil {
			a.serverError(w, r, err)
			return
		} else if !ok {
			a.forbidden(w, r)
			return
		}
	}
	h := store.Homework{ClassID: cs.ClassID, SubjectID: cs.SubjectID, Title: formText(r, "title"),
		Description: formText(r, "description"), DueDate: formText(r, "due_date"), PostedBy: u.ID}
	if h.Title == "" || len(h.Title) > 150 || len(h.Description) > 2000 || !validDate(h.DueDate) || h.DueDate < today() {
		a.redirectError(w, r, "/homework", "Enter a title (up to 150 characters) and a due date from today on.")
		return
	}
	id, err := a.Store.CreateHomework(h)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "homework", id, h.Title)
	a.redirect(w, r, "/homework", "Homework posted.")
}

func (a *App) HomeworkDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	h, err := a.Store.GetHomework(formID(r, "id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	if u.Role != "admin" && h.PostedBy != u.ID {
		a.forbidden(w, r)
		return
	}
	if err := a.Store.DeleteHomework(h.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "delete", "homework", h.ID, "")
	a.redirect(w, r, "/homework", "Homework removed.")
}
