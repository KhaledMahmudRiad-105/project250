package handlers

import "strings"

// Card is one dashboard tile: title + one-line description + link.
// Extra cards are not shown on the dashboard but appear in the section's sub-menu.
type Card struct {
	Title string
	Desc  string
	URL   string
	Extra bool
}

// Section groups cards under a heading. Each section is also a nav tab.
type Section struct {
	Key   string
	Title string
	Cards []Card
}

// NavTab is one link in the top bar.
type NavTab struct {
	Title  string
	URL    string
	Active bool
}

var adminSections = []Section{
	{"people", "People", []Card{
		{"Students", "Add, edit and remove students", "/students", false},
		{"Teachers", "Teacher records and their subjects", "/teachers", false},
		{"Parents", "Parent accounts and linked children", "/parents", false},
		{"Directory", "Students, classes and parent contacts", "/directory", false},
		{"ID cards", "Print student ID cards", "/id-cards", false},
		{"Birthdays", "Who has a birthday soon", "/birthdays", false},
		{"Import students", "Upload a CSV file of students", "/import", true},
	}},
	{"academics", "Academics", []Card{
		{"Classes and subjects", "Classes, sections, class teachers and leaders", "/classes", false},
		{"Timetable", "Weekly periods for each class", "/timetable", false},
		{"Homework", "See and post homework", "/homework", false},
		{"Calendar", "Holidays, exams and events", "/calendar", false},
		{"Subjects", "The list of subjects", "/subjects", true},
		{"Teacher subjects", "Which subjects each teacher can teach", "/teacher-subjects", true},
		{"Subject heads", "Head teacher of each subject", "/subject-heads", true},
		{"Class subjects", "Which subjects each class studies", "/class-subjects", true},
		{"Subject teachers", "Who teaches each subject in each class", "/class-subject-teachers", true},
	}},
	{"attendance", "Attendance", []Card{
		{"Take attendance", "Mark a class for any date", "/attendance/take", false},
		{"Attendance report", "Totals by class, student and date range", "/attendance/report", false},
	}},
	{"exams", "Exams & Results", []Card{
		{"Exams", "Create exams and their papers", "/exams", false},
		{"Enter marks", "Fill in marks per class and subject", "/marks", false},
		{"Grading system", "Choose how marks become grades", "/grading", false},
		{"Report remarks", "Teacher comments for report cards", "/remarks", false},
		{"Publish results", "Results, ranks and report cards", "/results", false},
	}},
	{"finance", "Finance", []Card{
		{"Fees", "Fee types, billing and payments", "/fees", false},
		{"Dues report", "Who still owes what", "/dues", false},
	}},
	{"communication", "Communication", []Card{
		{"Notices", "Post announcements", "/notices", false},
		{"Messages", "Write to teachers, students and parents", "/messages", false},
	}},
	{"settings", "Settings", []Card{
		{"Accounts", "Create, reset and deactivate logins", "/accounts", false},
		{"Change password", "Update your own password", "/password", false},
		{"Language", "English or Bangla", "/settings", false},
		{"Theme", "Dark or light look", "/settings#theme", false},
		{"Audit log", "Who changed what and when", "/audit", false},
		{"Backup", "Download a copy of the database", "/backup", false},
	}},
}

var teacherSections = []Section{
	{"teaching", "My teaching", []Card{
		{"My classes", "Classes you teach or lead", "/my/classes", false},
		{"My subjects", "Subjects you are assigned to", "/my/subjects", false},
		{"Timetable", "Your weekly periods", "/timetable", false},
	}},
	{"attendance", "Attendance", []Card{
		{"Take attendance", "Mark your classes for today", "/attendance/take", false},
		{"Attendance report", "Totals for your classes", "/attendance/report", false},
	}},
	{"exams", "Exams & Results", []Card{
		{"Enter marks", "Marks for your subjects", "/marks", false},
		{"Report remarks", "Comments for report cards", "/remarks", false},
	}},
	{"life", "School life", []Card{
		{"Homework", "Post homework for your classes", "/homework", false},
		{"Notices", "Read and post notices", "/notices", false},
		{"Calendar", "Holidays, exams and events", "/calendar", false},
		{"Messages", "Write to students and parents", "/messages", false},
	}},
	{"settings", "Settings", []Card{
		{"Change password", "Update your own password", "/password", false},
		{"Language and theme", "English or Bangla, dark or light", "/settings", false},
	}},
}

var studentSections = []Section{
	{"me", "Me", []Card{
		{"My profile", "Your details and class", "/me", false},
		{"My attendance", "Your attendance record", "/me/attendance", false},
		{"My results", "Published exam results", "/me/results", false},
		{"Fees and dues", "What is paid and what is due", "/me/fees", false},
	}},
	{"life", "School life", []Card{
		{"Timetable", "Your class timetable", "/timetable", false},
		{"Homework", "Homework for your class", "/homework", false},
		{"Notices", "School announcements", "/notices", false},
		{"Calendar", "Holidays, exams and events", "/calendar", false},
		{"Messages", "Write to your teachers", "/messages", false},
	}},
	{"settings", "Settings", []Card{
		{"Change password", "Update your own password", "/password", false},
		{"Language and theme", "English or Bangla, dark or light", "/settings", false},
	}},
}

// Parents use the student pages for their linked children.
var parentSections = func() []Section {
	out := make([]Section, len(studentSections))
	copy(out, studentSections)
	out[0] = Section{"me", "My children", []Card{
		{"Profile", "Your child's details and class", "/me", false},
		{"Attendance", "Your child's attendance", "/me/attendance", false},
		{"Results", "Published exam results", "/me/results", false},
		{"Fees and dues", "What is paid and what is due", "/me/fees", false},
	}}
	return out
}()

// sectionsFor returns the dashboard sections a role may see.
func sectionsFor(role string) []Section {
	switch role {
	case "admin":
		return adminSections
	case "teacher":
		return teacherSections
	case "student":
		return studentSections
	case "parent":
		return parentSections
	}
	return nil
}

// pathMatches is true when path is url or a sub-page of url.
func pathMatches(path, url string) bool {
	url = strings.SplitN(url, "#", 2)[0]
	return path == url || strings.HasPrefix(path, url+"/")
}

// navFor builds the top tabs and the sub-menu for the current page.
func navFor(role, path string) ([]NavTab, []NavTab) {
	sections := sectionsFor(role)
	tabs := []NavTab{{Title: "Dashboard", URL: "/", Active: path == "/"}}

	// Find the section whose card best (longest) matches the current path.
	active, best := -1, 0
	for i, s := range sections {
		for _, c := range s.Cards {
			if pathMatches(path, c.URL) && len(c.URL) > best {
				active, best = i, len(c.URL)
			}
		}
	}

	for i, s := range sections {
		tabs = append(tabs, NavTab{Title: s.Title, URL: s.Cards[0].URL, Active: i == active})
	}

	var sub []NavTab
	if active >= 0 && len(sections[active].Cards) > 1 {
		for _, c := range sections[active].Cards {
			sub = append(sub, NavTab{Title: c.Title, URL: c.URL,
				Active: pathMatches(path, c.URL) && len(c.URL) == best})
		}
	}
	return tabs, sub
}
