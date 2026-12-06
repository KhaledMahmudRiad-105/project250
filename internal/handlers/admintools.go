package handlers

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/store"
)

// ======================= ID cards =======================

func (a *App) IDCards(w http.ResponseWriter, r *http.Request) {
	classID := queryID(r, "class_id")
	classes, err := a.Store.ClassOptions()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var students []store.Student
	if classID != 0 {
		students, err = a.Store.StudentsInClass(classID)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	a.render(w, r, http.StatusOK, "id_cards", View{Title: "ID cards", Data: map[string]any{
		"Classes": classes, "ClassID": classID, "Students": students, "Year": time.Now().Year(),
	}})
}

// ======================= CSV import =======================

// importRow is one line of the uploaded CSV after checking.
type importRow struct {
	Line    int
	Student store.Student
	Class   string
	Error   string
}

// The CSV needs these columns (same as the old cmd/importstudents tool);
// the profile columns are optional.
var requiredColumns = []string{"class", "roll", "student_name"}
var optionalColumns = []string{"date_of_birth", "gender", "guardian_name", "guardian_phone"}

// parseImport reads and checks every row. Nothing is saved here.
func (a *App) parseImport(text string) ([]importRow, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("the file is empty or not CSV")
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	for _, c := range requiredColumns {
		if _, ok := col[c]; !ok {
			return nil, fmt.Errorf("missing column %q (the header must contain class,roll,student_name)", c)
		}
	}

	classes, err := a.Store.ClassOptions()
	if err != nil {
		return nil, err
	}
	classIDs := map[string]int64{}
	for _, c := range classes {
		classIDs[strings.ToLower(c.Name)] = c.ID
	}

	get := func(rec []string, name string) string {
		if i, ok := col[name]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}

	var rows []importRow
	seen := map[string]int{} // "classID/roll" -> line, to catch duplicates inside the file
	line := 1
	for {
		rec, err := reader.Read()
		line++
		if err == io.EOF {
			break
		}
		if err != nil {
			rows = append(rows, importRow{Line: line, Error: "Could not read this line."})
			continue
		}
		if len(rows) >= 2000 {
			return nil, fmt.Errorf("too many rows: import at most 2000 at a time")
		}
		row := importRow{Line: line, Class: get(rec, "class")}
		st := store.Student{
			Name: get(rec, "student_name"), RollNumber: get(rec, "roll"),
			DateOfBirth: get(rec, "date_of_birth"), Gender: strings.ToLower(get(rec, "gender")),
			GuardianName: get(rec, "guardian_name"), GuardianPhone: get(rec, "guardian_phone"),
		}
		st.ClassID = classIDs[strings.ToLower(row.Class)]
		key := fmt.Sprintf("%d/%s", st.ClassID, st.RollNumber)

		switch {
		case st.Name == "" || len(st.Name) > 100:
			row.Error = "Name is missing or too long."
		case st.RollNumber == "" || len(st.RollNumber) > 20:
			row.Error = "Roll is missing or too long."
		case st.ClassID == 0:
			row.Error = "Class \"" + row.Class + "\" does not exist (create it on the Classes page first)."
		case seen[key] != 0:
			row.Error = fmt.Sprintf("Same class and roll as line %d.", seen[key])
		case st.DateOfBirth != "" && !validDate(st.DateOfBirth):
			row.Error = "Date of birth must look like 2014-03-25."
		case st.Gender != "" && st.Gender != "male" && st.Gender != "female" && st.Gender != "other":
			row.Error = "Gender must be male, female or other."
		case st.GuardianPhone != "" && !phonePattern.MatchString(st.GuardianPhone):
			row.Error = "Guardian phone is not valid."
		default:
			taken, err := a.Store.RollTaken(st.ClassID, st.RollNumber, 0)
			if err != nil {
				return nil, err
			}
			if taken {
				row.Error = "This roll number already exists in " + row.Class + "."
			}
		}
		if st.ClassID != 0 && seen[key] == 0 {
			seen[key] = line
		}
		row.Student = st
		rows = append(rows, row)
	}
	return rows, nil
}

func (a *App) ImportPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "import", View{Title: "Import students"})
}

// readImportText takes the CSV from the uploaded file or the text box.
func readImportText(r *http.Request) string {
	if file, _, err := r.FormFile("file"); err == nil {
		defer file.Close()
		data, _ := io.ReadAll(io.LimitReader(file, 2<<20))
		return string(data)
	}
	return r.FormValue("csv")
}

// ImportPreview shows every row with its problem; nothing is saved yet.
func (a *App) ImportPreview(w http.ResponseWriter, r *http.Request) {
	text := readImportText(r)
	rows, err := a.parseImport(text)
	if err != nil {
		a.render(w, r, http.StatusUnprocessableEntity, "import", View{Title: "Import students",
			Errors: map[string]string{"csv": err.Error()}, Form: map[string]string{"csv": text}})
		return
	}
	good := 0
	for _, row := range rows {
		if row.Error == "" {
			good++
		}
	}
	a.render(w, r, http.StatusOK, "import", View{Title: "Import students",
		Form: map[string]string{"csv": text},
		Data: map[string]any{"Rows": rows, "Good": good, "Bad": len(rows) - good, "Preview": true}})
}

// ImportConfirm checks the rows again and saves the valid ones in one transaction.
func (a *App) ImportConfirm(w http.ResponseWriter, r *http.Request) {
	rows, err := a.parseImport(r.FormValue("csv"))
	if err != nil {
		a.redirectError(w, r, "/import", err.Error())
		return
	}
	var students []store.Student
	for _, row := range rows {
		if row.Error == "" {
			students = append(students, row.Student)
		}
	}
	if len(students) == 0 {
		a.redirectError(w, r, "/import", "There are no valid rows to import.")
		return
	}
	if err := a.Store.ImportStudents(students); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "import", "student", 0, fmt.Sprintf("%d students from CSV", len(students)))
	a.redirect(w, r, "/students", fmt.Sprintf("%d students imported. %d rows were skipped.", len(students), len(rows)-len(students)))
}

// ======================= audit log =======================

func (a *App) AuditLog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	entries, page, err := a.Store.ListAudit(q, pageParam(r), 50)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "audit", View{Title: "Audit log", Data: map[string]any{
		"Entries": entries, "Query": q, "Pager": newPager(r, page.Number, page.Pages(), page.Total)}})
}

// ======================= backup =======================

func (a *App) BackupPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "backup", View{Title: "Backup"})
}

// BackupDownload makes a consistent copy with SQLite's VACUUM INTO (safe while
// the app is running) and sends it as a file download.
func (a *App) BackupDownload(w http.ResponseWriter, r *http.Request) {
	dir, err := os.MkdirTemp("", "school-backup-")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "backup.db")
	if _, err := a.DB.Exec("VACUUM INTO ?", path); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.audit(r, "backup", "database", 0, "downloaded")
	name := "school-" + time.Now().Format("2006-01-02-1504") + ".db"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeFile(w, r, path)
}
