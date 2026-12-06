package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

const lowAttendancePercent = 75.0

// ---------- teacher scope (authorization helpers) ----------

// classScope returns nil for admins (meaning "every class") or the IDs of the
// classes a teacher leads or teaches in.
func (a *App) classScope(u *store.User) ([]int64, error) {
	if u.Role == "admin" {
		return nil, nil
	}
	ids, err := a.Store.TeacherClassIDs(u.TeacherID)
	if ids == nil {
		ids = []int64{} // a teacher with no classes sees nothing (not everything)
	}
	return ids, err
}

// canUseClass reports whether the user may work with a class.
func (a *App) canUseClass(u *store.User, classID int64) (bool, error) {
	if u.Role == "admin" {
		return a.Store.ClassExists(classID)
	}
	ids, err := a.classScope(u)
	return slices.Contains(ids, classID), err
}

// classOptionsFor is the class dropdown: all classes for admins, own classes for teachers.
func (a *App) classOptionsFor(u *store.User) ([]store.Option, error) {
	if u.Role == "admin" {
		return a.Store.ClassOptions()
	}
	return a.Store.TeacherClassOptions(u.TeacherID)
}

// ---------- take attendance ----------

func (a *App) AttendanceTake(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	classes, err := a.classOptionsFor(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	classID := queryID(r, "class_id")
	if classID == 0 && len(classes) > 0 && u.Role == "teacher" {
		classID = classes[0].ID
	}
	date := r.URL.Query().Get("date")
	if !validDate(date) || date > today() {
		date = today()
	}

	data := map[string]any{"Classes": classes, "ClassID": classID, "Date": date, "Today": today(),
		// Teachers may only mark today; admins may also correct past dates.
		"CanEdit": u.Role == "admin" || date == today()}

	if classID != 0 {
		ok, err := a.canUseClass(u, classID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if !ok {
			a.forbidden(w, r)
			return
		}
		rows, err := a.Store.AttendanceSheet(classID, date)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		marked := 0
		for _, row := range rows {
			if row.Status != "" {
				marked++
			}
		}
		data["Rows"], data["Marked"] = rows, marked
	}
	a.render(w, r, http.StatusOK, "attendance_take", View{Title: "Take attendance", Data: data})
}

func (a *App) AttendanceSave(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	classID, date := formID(r, "class_id"), r.FormValue("date")
	target := fmt.Sprintf("/attendance/take?class_id=%d&date=%s", classID, date)

	if !validDate(date) || date > today() {
		a.redirectError(w, r, "/attendance/take", "Choose a valid date that is not in the future.")
		return
	}
	if u.Role != "admin" && date != today() {
		a.redirectError(w, r, target, "Only an admin can change attendance for past dates.")
		return
	}
	ok, err := a.canUseClass(u, classID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if !ok {
		a.forbidden(w, r)
		return
	}

	students, err := a.Store.StudentsInClass(classID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	statuses := map[int64]string{}
	for _, st := range students {
		status := r.FormValue("status_" + strconv.FormatInt(st.ID, 10))
		switch status {
		case "present", "absent", "late":
			statuses[st.ID] = status
		case "":
			// not marked: leave as it is
		default:
			a.redirectError(w, r, target, "Unknown attendance status.")
			return
		}
	}

	saved, err := a.Store.SaveAttendance(classID, date, u.ID, statuses)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "save", "attendance", classID, fmt.Sprintf("%s: %d students", date, saved))
	a.redirect(w, r, target, fmt.Sprintf("Attendance saved for %d students.", saved))
}

// ---------- reports ----------

// dateRange reads ?from=&to= (default: first day of this month to today).
func dateRange(r *http.Request) (from, to string) {
	from, to = r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if !validDate(to) {
		to = today()
	}
	if !validDate(from) {
		from = time.Now().Format("2006-01") + "-01"
	}
	if from > to {
		from, to = to, from
	}
	return from, to
}

func (a *App) AttendanceReport(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	from, to := dateRange(r)
	classID := queryID(r, "class_id")

	scope, err := a.classScope(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if classID != 0 && scope != nil && !slices.Contains(scope, classID) {
		a.forbidden(w, r)
		return
	}
	classes, err := a.classOptionsFor(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	var rows []store.AttendanceTotals
	if classID != 0 {
		rows, err = a.Store.StudentTotals(classID, from, to)
	} else {
		rows, err = a.Store.ClassTotals(from, to, scope)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}

	// Students below 75% (in the chosen class, or in all visible classes).
	var low []store.AttendanceTotals
	pool := rows
	if classID == 0 {
		pool, err = a.Store.StudentTotals(0, from, to)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	for _, t := range pool {
		if t.Total() > 0 && t.Percent() < lowAttendancePercent {
			if classID != 0 || scope == nil || a.studentInScope(t.ID, scope) {
				low = append(low, t)
			}
		}
	}

	if r.URL.Query().Get("format") == "csv" {
		label := "class"
		if classID != 0 {
			label = "student"
		}
		writeCSV(w, "attendance-"+from+"-to-"+to+".csv",
			[]string{label, "roll", "present", "absent", "late", "days", "percent"},
			func(out *csv.Writer) {
				for _, t := range rows {
					out.Write([]string{t.Name, t.Roll, strconv.Itoa(t.Present), strconv.Itoa(t.Absent),
						strconv.Itoa(t.Late), strconv.Itoa(t.Total()), fmt.Sprintf("%.1f", t.Percent())})
				}
			})
		return
	}

	a.render(w, r, http.StatusOK, "attendance_report", View{
		Title: "Attendance report",
		Data: map[string]any{"Rows": rows, "Low": low, "Classes": classes, "ClassID": classID,
			"From": from, "To": to, "Threshold": lowAttendancePercent, "CSVURL": csvURL(r)},
	})
}

// studentInScope reports whether a student belongs to one of the classes.
func (a *App) studentInScope(studentID int64, classIDs []int64) bool {
	st, err := a.Store.GetStudent(studentID)
	return err == nil && slices.Contains(classIDs, st.ClassID)
}

// MyAttendance shows a student's (or a parent's child's) own attendance.
func (a *App) MyAttendance(w http.ResponseWriter, r *http.Request) {
	st, children, ok := a.myStudent(w, r)
	if !ok {
		return
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if !validDate(to) {
		to = today()
	}
	if !validDate(from) {
		from = time.Now().AddDate(0, -3, 0).Format("2006-01-02")
	}
	records, err := a.Store.StudentAttendance(st.ID, from, to)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	totals := store.AttendanceTotals{Name: st.Name}
	for _, rec := range records {
		switch rec.Status {
		case "present":
			totals.Present++
		case "absent":
			totals.Absent++
		case "late":
			totals.Late++
		}
	}
	a.render(w, r, http.StatusOK, "my_attendance", View{
		Title: "My attendance",
		Data: map[string]any{"Student": st, "Children": children, "Records": records,
			"Totals": totals, "From": from, "To": to},
	})
}

// ---------- teacher pages ----------

func (a *App) MyClasses(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	classes, err := a.Store.ListClasses()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	scope, err := a.classScope(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var mine []store.Class
	for _, c := range classes {
		if slices.Contains(scope, c.ID) {
			mine = append(mine, c)
		}
	}
	subjects, err := a.Store.TeacherClassSubjects(u.TeacherID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "my_classes", View{
		Title: "My classes",
		Data:  map[string]any{"Classes": mine, "Subjects": subjects, "TeacherID": u.TeacherID},
	})
}

func (a *App) MySubjects(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	subjects, err := a.Store.TeacherClassSubjects(u.TeacherID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "my_subjects", View{Title: "My subjects", Data: subjects})
}

// ---------- CSV helpers ----------

// writeCSV sends a CSV file download.
func writeCSV(w http.ResponseWriter, filename string, header []string, rows func(*csv.Writer)) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	out := csv.NewWriter(w)
	out.Write(header)
	rows(out)
	out.Flush()
}

// csvURL is the current page's URL with format=csv added.
func csvURL(r *http.Request) string {
	q := r.URL.Query()
	q.Set("format", "csv")
	return r.URL.Path + "?" + q.Encode()
}
