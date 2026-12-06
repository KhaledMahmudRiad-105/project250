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

// readerClasses returns the classes whose notices/homework a user should see:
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

// ======================= notices =======================

func (a *App) visibleNotices(u *store.User, onlyPinned bool) ([]store.Notice, error) {
	classes, err := a.readerClasses(u)
	if err != nil {
		return nil, err
	}
	return a.Store.ListNotices(store.NoticeFilter{Role: u.Role, ClassIDs: classes, Today: today(), OnlyPin: onlyPinned})
}

func (a *App) NoticesPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	notices, err := a.visibleNotices(u, false)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := map[string]any{"Notices": notices, "Today": today()}
	if u.Role == "admin" || u.Role == "teacher" {
		classes, err := a.classOptionsFor(u)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Classes"] = classes
	}
	a.render(w, r, http.StatusOK, "notices", View{Title: "Notices", Data: data})
}

func (a *App) NoticeCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	n := store.Notice{Title: formText(r, "title"), Body: formText(r, "body"), Audience: r.FormValue("audience"),
		Pinned: r.FormValue("pinned") == "1", ExpiresOn: formText(r, "expires_on"), PostedBy: u.ID}
	if n.Title == "" || len(n.Title) > 150 || n.Body == "" || len(n.Body) > 5000 ||
		(n.ExpiresOn != "" && !validDate(n.ExpiresOn)) {
		a.redirectError(w, r, "/notices", "Enter a title, a message and (optionally) a valid expiry date.")
		return
	}
	switch n.Audience {
	case "all", "teachers", "students":
	case "class":
		n.ClassID = formID(r, "class_id")
		if ok, err := a.canUseClass(u, n.ClassID); err != nil {
			a.serverError(w, r, err)
			return
		} else if !ok {
			a.redirectError(w, r, "/notices", "Choose one of your classes.")
			return
		}
	default:
		a.redirectError(w, r, "/notices", "Choose who should see the notice.")
		return
	}
	id, err := a.Store.CreateNotice(n)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "notice", id, n.Title)
	a.redirect(w, r, "/notices", "Notice posted.")
}

func (a *App) NoticeDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id := formID(r, "id")
	author, err := a.Store.GetNoticeAuthor(id)
	if err != nil {
		a.notFound(w, r)
		return
	}
	if u.Role != "admin" && author != u.ID {
		a.forbidden(w, r)
		return
	}
	if err := a.Store.DeleteNotice(id); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "delete", "notice", id, "")
	a.redirect(w, r, "/notices", "Notice removed.")
}

// ======================= calendar =======================

func (a *App) CalendarPage(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	start, err := time.Parse("2006-01", month)
	if err != nil {
		start, _ = time.Parse("2006-01", time.Now().Format("2006-01"))
	}
	end := start.AddDate(0, 1, -1)
	events, err := a.Store.Events(start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "calendar", View{Title: "Calendar", Data: map[string]any{
		"Events": events, "Month": start.Format("January 2006"),
		"Prev": start.AddDate(0, -1, 0).Format("2006-01"), "Next": start.AddDate(0, 1, 0).Format("2006-01"),
	}})
}

func (a *App) EventCreate(w http.ResponseWriter, r *http.Request) {
	e := store.Event{Title: formText(r, "title"), Date: formText(r, "event_date"), EndDate: formText(r, "end_date"),
		Kind: r.FormValue("kind"), Description: formText(r, "description")}
	if e.Title == "" || len(e.Title) > 150 || !validDate(e.Date) || (e.EndDate != "" && (!validDate(e.EndDate) || e.EndDate < e.Date)) ||
		(e.Kind != "holiday" && e.Kind != "exam" && e.Kind != "event") || len(e.Description) > 1000 {
		a.redirectError(w, r, "/calendar", "Enter a title, a type and valid dates (the end date cannot be before the start).")
		return
	}
	id, err := a.Store.CreateEvent(e, currentUser(r).ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "event", id, e.Title)
	a.redirect(w, r, "/calendar?month="+e.Date[:7], "Added to the calendar.")
}

func (a *App) EventDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	if err := a.Store.DeleteEvent(id); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "delete", "event", id, "")
	a.redirect(w, r, back(r, "/calendar"), "Removed from the calendar.")
}

// ======================= messages =======================

func (a *App) MessagesPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	sent := r.URL.Query().Get("box") == "sent"
	list, err := a.Store.Messages(u.ID, sent)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "messages", View{Title: "Messages", Data: map[string]any{"Messages": list, "Sent": sent}})
}

func (a *App) MessageView(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	m, err := a.Store.GetMessage(queryID(r, "id"))
	if err != nil || (m.SenderID != u.ID && m.RecipientID != u.ID) {
		a.notFound(w, r) // never reveal other people's messages
		return
	}
	if m.RecipientID == u.ID && m.ReadAt == "" {
		a.Store.MarkRead(m.ID, u.ID)
	}
	a.render(w, r, http.StatusOK, "message_view", View{Title: "Messages", Data: m})
}

// contactsFor is the list of people the user may write to.
func (a *App) contactsFor(u *store.User) ([]store.Contact, error) {
	classes, err := a.readerClasses(u)
	if err != nil {
		return nil, err
	}
	return a.Store.Contacts(*u, classes)
}

func (a *App) MessageNew(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	contacts, err := a.contactsFor(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	form := map[string]string{"to": r.URL.Query().Get("to"), "subject": r.URL.Query().Get("subject")}
	a.render(w, r, http.StatusOK, "message_new", View{Title: "Messages", Form: form, Data: contacts})
}

func (a *App) MessageSend(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	to := formID(r, "to")
	subject, body := formText(r, "subject"), formText(r, "body")
	contacts, err := a.contactsFor(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	errs := fieldErrors{}
	if !slices.ContainsFunc(contacts, func(c store.Contact) bool { return c.UserID == to }) {
		errs["to"] = "Choose someone from the list."
	}
	errs.required("subject", subject, "Subject")
	errs.maxLen("subject", subject, 150, "Subject")
	errs.required("body", body, "Message")
	errs.maxLen("body", body, 5000, "Message")
	if errs.any() {
		a.render(w, r, http.StatusUnprocessableEntity, "message_new", View{Title: "Messages",
			Form: formValues(r), Errors: errs, Data: contacts})
		return
	}
	if _, err := a.Store.SendMessage(u.ID, to, subject, body); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.redirect(w, r, "/messages?box=sent", "Message sent.")
}
