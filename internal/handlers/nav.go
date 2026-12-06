package handlers

import "strings"

// Card is one link of a section: title + one-line description + URL.
// (Extra is kept for older dashboard code; every card appears in the sidebar.)
type Card struct {
	Title string
	Desc  string
	URL   string
	Extra bool
}

// Section groups links under a heading. Each section is a sidebar group.
type Section struct {
	Key   string
	Title string
	Cards []Card
}

// NavTab is one link in the sidebar.
type NavTab struct {
	Title  string
	URL    string
	Active bool
}

// NavGroup is one collapsible group in the sidebar. The group that holds the
// current page starts open.
type NavGroup struct {
	Title string
	Items []NavTab
	Open  bool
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
		{"Language and theme", "English or Bangla, dark or light", "/settings", false},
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

// navFor builds the sidebar: one group per section, with the current page
// (the longest matching link) highlighted and its group opened.
func navFor(role, path string) []NavGroup {
	sections := sectionsFor(role)

	best := ""
	for _, s := range sections {
		for _, c := range s.Cards {
			if pathMatches(path, c.URL) && len(c.URL) > len(best) {
				best = c.URL
			}
		}
	}

	var groups []NavGroup
	for _, s := range sections {
		g := NavGroup{Title: s.Title}
		for _, c := range s.Cards {
			active := c.URL == best
			g.Items = append(g.Items, NavTab{Title: c.Title, URL: c.URL, Active: active})
			g.Open = g.Open || active
		}
		groups = append(groups, g)
	}
	return groups
}
