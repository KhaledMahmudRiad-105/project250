package handlers

import (
	"net/http"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// The dashboard only shows three things: attendance, exams and results.
// Everything else lives in the sidebar.

// examProgress is one exam with how many of its marks have been entered.
type examProgress struct {
	store.Exam
	Entered  int
	Expected int
}

func (e examProgress) Percent() float64 {
	if e.Expected == 0 {
		return 0
	}
	return 100 * float64(e.Entered) / float64(e.Expected)
}

// classResult summarises one class in one exam.
type classResult struct {
	ClassID   int64
	ClassName string
	Ranked    int // students with at least one mark
	Passed    int
	AvgGPA    float64
	Topper    string
}

func (c classResult) PassRate() float64 {
	if c.Ranked == 0 {
		return 0
	}
	return 100 * float64(c.Passed) / float64(c.Ranked)
}

// myExamResult is one published exam result of a student.
type myExamResult struct {
	Exam      store.Exam
	Result    store.StudentResult
	ClassSize int
}

func (a *App) Dashboard(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	data := map[string]any{"Today": today()}
	var err error

	switch u.Role {
	case "admin", "teacher":
		err = a.staffDashboard(u, data)
	case "student", "parent":
		if u.Role == "parent" {
			children, err := a.Store.ParentChildren(u.ParentID)
			if err != nil {
				a.serverError(w, r, err)
				return
			}
			if len(children) == 0 { // nothing to show until the office links a child
				data["NoChild"] = true
				break
			}
		}
		st, children, ok := a.myStudent(w, r)
		if !ok {
			return
		}
		data["Student"], data["Children"] = st, children
		err = a.familyDashboard(st, data)
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "dashboard", View{Title: "Dashboard", Data: data})
}

// staffDashboard: today's attendance per class, exam progress, latest results.
// Teachers only see their own classes and papers.
func (a *App) staffDashboard(u *store.User, data map[string]any) error {
	scope, err := a.classScope(u)
	if err != nil {
		return err
	}

	// Attendance today
	days, err := a.Store.AttendanceOn(today(), scope)
	if err != nil {
		return err
	}
	var total store.ClassDay
	notTaken := 0
	for _, d := range days {
		total.Students += d.Students
		total.Marked += d.Marked
		total.Attended += d.Attended
		total.Absent += d.Absent
		if !d.Taken() && d.Students > 0 {
			notTaken++
		}
	}
	data["Attendance"], data["AttendanceTotal"], data["NotTaken"] = days, total, notTaken

	// Exams with marks-entry progress
	var papers []store.Paper
	if u.Role == "admin" {
		papers, err = a.Store.ListPapers(0)
	} else {
		papers, err = a.Store.TeacherPapers(u.TeacherID)
	}
	if err != nil {
		return err
	}
	exams, err := a.Store.ListExams()
	if err != nil {
		return err
	}
	var progress []examProgress
	for _, e := range exams {
		p := examProgress{Exam: e}
		for _, paper := range papers {
			if paper.ExamID == e.ID {
				p.Entered += paper.Entered
				p.Expected += paper.Students
			}
		}
		if u.Role == "admin" || p.Expected > 0 {
			progress = append(progress, p)
		}
	}
	if len(progress) > 6 {
		progress = progress[:6]
	}
	data["Exams"] = progress
	if u.Role == "teacher" {
		data["Papers"] = papers
	}

	// Results of the most recent published exam
	for _, e := range exams {
		if !e.Published {
			continue
		}
		summary, err := a.examSummary(e.ID, scope)
		if err != nil {
			return err
		}
		if len(summary) > 0 {
			data["ResultsExam"], data["Results"] = e, summary
			break
		}
	}
	return nil
}

// examSummary computes pass rate, average GPA and topper per class.
func (a *App) examSummary(examID int64, scope []int64) ([]classResult, error) {
	classIDs, err := a.Store.ExamClassIDs(examID)
	if err != nil {
		return nil, err
	}
	var out []classResult
	for _, classID := range classIDs {
		if scope != nil && !containsID(scope, classID) {
			continue
		}
		results, err := a.Store.ClassResults(examID, classID)
		if err != nil {
			return nil, err
		}
		row := classResult{ClassID: classID}
		gpaSum := 0.0
		for _, res := range results {
			row.ClassName = res.ClassName
			if res.Rank == 0 {
				continue
			}
			row.Ranked++
			gpaSum += res.GPA
			if res.Passed {
				row.Passed++
			}
			if res.Rank == 1 && row.Topper == "" {
				row.Topper = res.Name
			}
		}
		if row.Ranked > 0 {
			row.AvgGPA = gpaSum / float64(row.Ranked)
			out = append(out, row)
		}
	}
	return out, nil
}

func containsID(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// familyDashboard: the student's attendance this month, class exams and published results.
func (a *App) familyDashboard(st store.Student, data map[string]any) error {
	from := time.Now().Format("2006-01") + "-01"
	records, err := a.Store.StudentAttendance(st.ID, from, today())
	if err != nil {
		return err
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
	if len(records) > 7 {
		records = records[:7]
	}
	data["Totals"], data["Records"] = totals, records

	exams, err := a.Store.ExamsForClass(st.ClassID, false)
	if err != nil {
		return err
	}
	data["Exams"] = exams

	var mine []myExamResult
	for _, e := range exams {
		if !e.Published {
			continue
		}
		results, err := a.Store.ClassResults(e.ID, st.ClassID)
		if err != nil {
			return err
		}
		for _, res := range results {
			if res.ID == st.ID {
				mine = append(mine, myExamResult{Exam: e, Result: res, ClassSize: len(results)})
			}
		}
	}
	data["MyResults"] = mine
	return nil
}

// Settings lets every user pick the language (cookie) and theme (localStorage).
func (a *App) Settings(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "settings", View{Title: "Settings"})
}
