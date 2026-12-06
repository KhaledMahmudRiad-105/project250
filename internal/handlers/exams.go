package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// ---------- exams and papers (admin) ----------

func (a *App) ExamsPage(w http.ResponseWriter, r *http.Request) {
	a.renderExams(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderExams(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	exams, err := a.Store.ListExams()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, status, "exams", View{Title: "Exams", Form: form, Errors: errs, Data: exams})
}

func (a *App) ExamCreate(w http.ResponseWriter, r *http.Request) {
	name, date := formText(r, "name"), formText(r, "exam_date")
	errs := fieldErrors{}
	errs.required("name", name, "Exam name")
	errs.maxLen("name", name, 100, "Exam name")
	errs.date("exam_date", date, "Exam date")
	if errs.any() {
		a.renderExams(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
		return
	}
	id, err := a.Store.CreateExam(name, date)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "create", "exam", id, name)
	a.redirect(w, r, "/exams/view?id="+strconv.FormatInt(id, 10), "Exam created. Now add its papers (class + subject + marks).")
}

func (a *App) ExamView(w http.ResponseWriter, r *http.Request) {
	exam, err := a.Store.GetExam(queryID(r, "id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	papers, err := a.Store.ListPapers(exam.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classSubjects, err := a.Store.ListClassSubjects(0)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "exam_view", View{
		Title: exam.Name,
		Data:  map[string]any{"Exam": exam, "Papers": papers, "Classes": classes, "ClassSubjects": classSubjects},
	})
}

// PaperAdd adds one subject, or every subject of the class (subject_id = 0).
func (a *App) PaperAdd(w http.ResponseWriter, r *http.Request) {
	examID, classID, subjectID := formID(r, "exam_id"), formID(r, "class_id"), parseID(r.FormValue("subject_id"))
	target := "/exams/view?id=" + strconv.FormatInt(examID, 10)
	full, err1 := strconv.ParseFloat(formText(r, "full_marks"), 64)
	pass, err2 := strconv.ParseFloat(formText(r, "pass_marks"), 64)
	if err1 != nil || err2 != nil || full <= 0 || pass < 0 || pass > full || full > 1000 {
		a.redirectError(w, r, target, "Full marks must be above 0 and pass marks between 0 and full marks.")
		return
	}
	if classID == 0 {
		a.redirectError(w, r, target, "Choose a class.")
		return
	}

	var subjectIDs []int64
	if subjectID != 0 {
		subjectIDs = []int64{subjectID}
	} else {
		list, err := a.Store.ListClassSubjects(classID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		for _, cs := range list {
			subjectIDs = append(subjectIDs, cs.SubjectID)
		}
	}
	added, err := a.Store.AddPapers(examID, classID, subjectIDs, full, pass)
	if store.IsForeignKey(err) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if added == 0 {
		a.redirectError(w, r, target, "Nothing added: the papers already exist, or the class does not study that subject.")
		return
	}
	a.audit(r, "create", "exam_paper", examID, fmt.Sprintf("%d papers for class %d", added, classID))
	a.redirect(w, r, target, fmt.Sprintf("%d paper(s) added.", added))
}

func (a *App) PaperDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	target := back(r, "/exams")
	err := a.Store.DeletePaper(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, target, "Marks were already entered for this paper, so it cannot be removed.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "exam_paper", id, "")
		a.redirect(w, r, target, "Paper removed.")
	}
}

func (a *App) ExamPublish(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	publish := r.FormValue("published") == "1"
	if err := a.Store.SetPublished(id, publish); errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	} else if err != nil {
		a.serverError(w, r, err)
		return
	}
	action, msg := "unpublish", "Results hidden from students and parents. Marks can be edited again."
	if publish {
		action, msg = "publish", "Results published. Students and parents can now see them; marks are locked."
	}
	a.audit(r, action, "exam", id, "")
	a.redirect(w, r, back(r, "/exams"), msg)
}

func (a *App) ExamDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	err := a.Store.DeleteExam(id)
	switch {
	case errors.Is(err, store.ErrInUse):
		a.redirectError(w, r, "/exams", "This exam already has marks and cannot be deleted.")
	case errors.Is(err, store.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.serverError(w, r, err)
	default:
		a.audit(r, "delete", "exam", id, "")
		a.redirect(w, r, "/exams", "Exam deleted.")
	}
}

// ---------- enter marks ----------

// papersFor lists the papers a user may enter marks for.
func (a *App) papersFor(u *store.User) ([]store.Paper, error) {
	if u.Role == "admin" {
		return a.Store.ListPapers(0)
	}
	return a.Store.TeacherPapers(u.TeacherID)
}

// canEnterMarks: admins always; teachers only for subjects they teach in that class.
func (a *App) canEnterMarks(u *store.User, p store.Paper) (bool, error) {
	if u.Role == "admin" {
		return true, nil
	}
	return a.Store.TeachesInClass(u.TeacherID, p.ClassID, p.SubjectID)
}

func (a *App) MarksPage(w http.ResponseWriter, r *http.Request) {
	a.renderMarks(w, r, http.StatusOK, queryID(r, "paper_id"), nil, nil)
}

func (a *App) renderMarks(w http.ResponseWriter, r *http.Request, status int, paperID int64, typed map[string]string, errs fieldErrors) {
	u := currentUser(r)
	papers, err := a.papersFor(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := map[string]any{"Papers": papers, "PaperID": paperID}

	if paperID != 0 {
		p, err := a.Store.GetPaper(paperID)
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r)
			return
		}
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if ok, err := a.canEnterMarks(u, p); err != nil {
			a.serverError(w, r, err)
			return
		} else if !ok {
			a.forbidden(w, r)
			return
		}
		rows, err := a.Store.MarksSheet(p)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if typed == nil { // first load: show what is saved
			typed = map[string]string{}
			for _, row := range rows {
				if row.HasScore {
					typed["score_"+strconv.FormatInt(row.ID, 10)] = strconv.FormatFloat(row.Score, 'f', -1, 64)
				}
			}
		}
		data["Paper"], data["Rows"] = p, rows
	}
	a.render(w, r, status, "marks", View{Title: "Enter marks", Form: typed, Errors: errs, Data: data})
}

func (a *App) MarksSave(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	paperID := formID(r, "paper_id")
	p, err := a.Store.GetPaper(paperID)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if ok, err := a.canEnterMarks(u, p); err != nil {
		a.serverError(w, r, err)
		return
	} else if !ok {
		a.forbidden(w, r)
		return
	}

	students, err := a.Store.StudentsInClass(p.ClassID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	scores := map[int64]*float64{}
	errs := fieldErrors{}
	for _, st := range students {
		field := "score_" + strconv.FormatInt(st.ID, 10)
		text := formText(r, field)
		if text == "" {
			scores[st.ID] = nil // blank removes the mark
			continue
		}
		v, err := strconv.ParseFloat(text, 64)
		if err != nil || v < 0 || v > p.FullMarks {
			errs[field] = fmt.Sprintf("Enter a number from 0 to %g.", p.FullMarks)
			continue
		}
		scores[st.ID] = &v
	}
	if errs.any() {
		a.renderMarks(w, r, http.StatusUnprocessableEntity, paperID, formValues(r), errs)
		return
	}

	err = a.Store.SaveMarks(p, scores)
	if errors.Is(err, store.ErrPublished) {
		a.redirectError(w, r, "/marks?paper_id="+strconv.FormatInt(paperID, 10),
			"These results are published, so marks are locked. An admin must unpublish them first.")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "save", "marks", paperID, p.ExamName+" "+p.ClassName+" "+p.SubjectName)
	a.redirect(w, r, "/marks?paper_id="+strconv.FormatInt(paperID, 10), "Marks saved.")
}

// ---------- grading system (admin) ----------

func (a *App) GradingPage(w http.ResponseWriter, r *http.Request) {
	a.renderGrading(w, r, http.StatusOK, nil, nil)
}

func (a *App) renderGrading(w http.ResponseWriter, r *http.Request, status int, form map[string]string, errs fieldErrors) {
	grades, err := a.Store.ListGrades()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	hasZero := slices.ContainsFunc(grades, func(g store.Grade) bool { return g.MinPercent == 0 })
	a.render(w, r, status, "grading", View{Title: "Grading system", Form: form, Errors: errs,
		Data: map[string]any{"Grades": grades, "HasZero": hasZero}})
}

func (a *App) GradeAdd(w http.ResponseWriter, r *http.Request) {
	g := store.Grade{Grade: strings.ToUpper(formText(r, "grade"))}
	errs := fieldErrors{}
	var err error
	if g.MinPercent, err = strconv.ParseFloat(formText(r, "min_percent"), 64); err != nil || g.MinPercent < 0 || g.MinPercent > 100 {
		errs["min_percent"] = "Enter a percentage from 0 to 100."
	}
	if g.GPA, err = strconv.ParseFloat(formText(r, "gpa"), 64); err != nil || g.GPA < 0 || g.GPA > 5 {
		errs["gpa"] = "Enter a GPA from 0 to 5."
	}
	errs.required("grade", g.Grade, "Grade")
	errs.maxLen("grade", g.Grade, 5, "Grade")
	if !errs.any() {
		err := a.Store.AddGrade(g)
		if store.IsUnique(err) {
			errs["grade"] = "That grade or minimum percentage already exists."
		} else if err != nil {
			a.serverError(w, r, err)
			return
		} else {
			a.audit(r, "create", "grade", 0, g.Grade)
			a.redirect(w, r, "/grading", "Grade "+g.Grade+" added.")
			return
		}
	}
	a.renderGrading(w, r, http.StatusUnprocessableEntity, formValues(r), errs)
}

func (a *App) GradeDelete(w http.ResponseWriter, r *http.Request) {
	id := formID(r, "id")
	if err := a.Store.DeleteGrade(id); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "delete", "grade", id, "")
	a.redirect(w, r, "/grading", "Grade removed.")
}

// ---------- remarks (admin, and teachers for their classes) ----------

func (a *App) RemarksPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	examID, classID := queryID(r, "exam_id"), queryID(r, "class_id")
	exams, err := a.Store.ListExams()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classes, err := a.classOptionsFor(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := map[string]any{"Exams": exams, "Classes": classes, "ExamID": examID, "ClassID": classID}
	if examID != 0 && classID != 0 {
		if ok, err := a.canUseClass(u, classID); err != nil {
			a.serverError(w, r, err)
			return
		} else if !ok {
			a.forbidden(w, r)
			return
		}
		results, err := a.Store.ClassResults(examID, classID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Results"] = results
	}
	a.render(w, r, http.StatusOK, "remarks", View{Title: "Report remarks", Data: data})
}

func (a *App) RemarksSave(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	examID, classID := formID(r, "exam_id"), formID(r, "class_id")
	if ok, err := a.canUseClass(u, classID); err != nil {
		a.serverError(w, r, err)
		return
	} else if !ok {
		a.forbidden(w, r)
		return
	}
	students, err := a.Store.StudentsInClass(classID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	remarks := map[int64]string{}
	for _, st := range students {
		text := formText(r, "remark_"+strconv.FormatInt(st.ID, 10))
		if len([]rune(text)) > 300 {
			text = string([]rune(text)[:300])
		}
		remarks[st.ID] = text
	}
	if err := a.Store.SaveRemarks(examID, classID, u.ID, remarks); store.IsForeignKey(err) {
		a.notFound(w, r)
		return
	} else if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "save", "report_remarks", examID, "class "+r.FormValue("class_id"))
	a.redirect(w, r, fmt.Sprintf("/remarks?exam_id=%d&class_id=%d", examID, classID), "Remarks saved.")
}

// ---------- results and report cards ----------

// ResultsPage shows a class's results with ranks, plus publish / unpublish.
func (a *App) ResultsPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	examID, classID := queryID(r, "exam_id"), queryID(r, "class_id")
	exams, err := a.Store.ListExams()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	classes, err := a.classOptionsFor(u)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := map[string]any{"Exams": exams, "Classes": classes, "ExamID": examID, "ClassID": classID}
	if examID != 0 {
		exam, err := a.Store.GetExam(examID)
		if err != nil {
			a.notFound(w, r)
			return
		}
		data["Exam"] = exam
	}
	if examID != 0 && classID != 0 {
		if ok, err := a.canUseClass(u, classID); err != nil {
			a.serverError(w, r, err)
			return
		} else if !ok {
			a.forbidden(w, r)
			return
		}
		results, err := a.Store.ClassResults(examID, classID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		data["Results"] = results
	}
	a.render(w, r, http.StatusOK, "results", View{Title: "Results", Data: data})
}

// canSeeCard: admins and the student's teachers always; the student and their
// parents only after the exam is published.
func (a *App) canSeeCard(u *store.User, st store.Student, exam store.Exam) (bool, error) {
	switch u.Role {
	case "admin":
		return true, nil
	case "teacher":
		return a.canUseClass(u, st.ClassID)
	case "student":
		return u.StudentID == st.ID && exam.Published, nil
	case "parent":
		ok, err := a.Store.ParentHasChild(u.ParentID, st.ID)
		return ok && exam.Published, err
	}
	return false, nil
}

func (a *App) ReportCard(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	exam, err := a.Store.GetExam(queryID(r, "exam_id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	st, err := a.Store.GetStudent(queryID(r, "student_id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	if ok, err := a.canSeeCard(u, st, exam); err != nil {
		a.serverError(w, r, err)
		return
	} else if !ok {
		a.fail(w, r, http.StatusForbidden, "This result is not available (it may not be published yet).")
		return
	}
	results, err := a.Store.ClassResults(exam.ID, st.ClassID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var mine store.StudentResult
	for _, res := range results {
		if res.ID == st.ID {
			mine = res
		}
	}
	roles, _ := a.Store.SchoolRoles()
	a.render(w, r, http.StatusOK, "report_card", View{
		Title: "Report card",
		Data:  map[string]any{"Exam": exam, "Result": mine, "ClassSize": len(results), "Roles": roles},
	})
}

// MyResults lists the published exams of a student (or a parent's child).
func (a *App) MyResults(w http.ResponseWriter, r *http.Request) {
	st, children, ok := a.myStudent(w, r)
	if !ok {
		return
	}
	exams, err := a.Store.ExamsForClass(st.ClassID, true)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "my_results", View{
		Title: "My results",
		Data:  map[string]any{"Student": st, "Children": children, "Exams": exams},
	})
}
