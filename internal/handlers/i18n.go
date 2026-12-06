package handlers

import (
	"net/http"
	"net/url"
)

// The English text itself is the key. Anything missing here stays in English.
var bangla = map[string]string{
	// layout and common words
	"School Management System": "স্কুল ম্যানেজমেন্ট সিস্টেম",
	"Dashboard":                "ড্যাশবোর্ড",
	"Password":                 "পাসওয়ার্ড",
	"Logout":                   "লগআউট",
	"Save":                     "সংরক্ষণ",
	"Add":                      "যোগ করুন",
	"Edit":                     "সম্পাদনা",
	"Delete":                   "মুছুন",
	"Remove":                   "সরান",
	"Cancel":                   "বাতিল",
	"Search":                   "খুঁজুন",
	"Filter":                   "ফিল্টার",
	"All classes":              "সব শ্রেণি",
	"All subjects":             "সব বিষয়",
	"Name":                     "নাম",
	"Class":                    "শ্রেণি",
	"Section":                  "শাখা",
	"Roll":                     "রোল",
	"Roll number":              "রোল নম্বর",
	"Email":                    "ইমেইল",
	"Phone":                    "ফোন",
	"Subject":                  "বিষয়",
	"Teacher":                  "শিক্ষক",
	"Date":                     "তারিখ",
	"Status":                   "অবস্থা",
	"Actions":                  "কাজ",
	"Previous":                 "আগের",
	"Next":                     "পরের",
	"Page":                     "পৃষ্ঠা",
	"of":                       "এর",
	"Print":                    "প্রিন্ট",
	"Download CSV":             "CSV ডাউনলোড",
	"Nothing here yet.":        "এখানে এখনো কিছু নেই।",
	"Back":                     "ফিরে যান",
	"Go to dashboard":          "ড্যাশবোর্ডে যান",

	// login
	"Welcome back":                        "আবার স্বাগতম",
	"Sign in":                             "সাইন ইন",
	"Username":                            "ইউজারনেম",
	"Show":                                "দেখান",
	"Hide":                                "লুকান",
	"Admin login":                         "অ্যাডমিন লগইন",
	"Teacher login":                       "শিক্ষক লগইন",
	"Student login":                       "শিক্ষার্থী লগইন",
	"Parent login":                        "অভিভাবক লগইন",
	"Choose how to sign in":               "কীভাবে সাইন ইন করবেন বেছে নিন",
	"Admin":                               "অ্যাডমিন",
	"Student":                             "শিক্ষার্থী",
	"Parent":                              "অভিভাবক",
	"Sign in to School Management System": "স্কুল ম্যানেজমেন্ট সিস্টেমে সাইন ইন করুন",
	"Accounts are created by your school administrator.": "অ্যাকাউন্ট আপনার স্কুলের অ্যাডমিন তৈরি করেন।",
	"Hello":                            "হ্যালো",
	"Last sign-in":                     "সর্বশেষ সাইন-ইন",
	"First sign-in":                    "প্রথম সাইন-ইন",
	"What would you like to do today?": "আজ আপনি কী করতে চান?",
	"Change password":                  "পাসওয়ার্ড পরিবর্তন",
	"Current password":                 "বর্তমান পাসওয়ার্ড",
	"New password":                     "নতুন পাসওয়ার্ড",
	"Confirm new password":             "নতুন পাসওয়ার্ড নিশ্চিত করুন",

	// dashboard sections
	"People":          "মানুষজন",
	"Academics":       "শিক্ষা কার্যক্রম",
	"Attendance":      "উপস্থিতি",
	"Exams & Results": "পরীক্ষা ও ফলাফল",
	"Finance":         "হিসাব",
	"Communication":   "যোগাযোগ",
	"Settings":        "সেটিংস",
	"My teaching":     "আমার পাঠদান",
	"School life":     "স্কুল জীবন",
	"Me":              "আমি",
	"My children":     "আমার সন্তান",

	// cards
	"Students":             "শিক্ষার্থী",
	"Teachers":             "শিক্ষক",
	"Parents":              "অভিভাবক",
	"Directory":            "ডিরেক্টরি",
	"ID cards":             "আইডি কার্ড",
	"Birthdays":            "জন্মদিন",
	"Import students":      "শিক্ষার্থী ইমপোর্ট",
	"Classes and subjects": "শ্রেণি ও বিষয়",
	"Classes":              "শ্রেণি",
	"Timetable":            "রুটিন",
	"Homework":             "বাড়ির কাজ",
	"Calendar":             "ক্যালেন্ডার",
	"Subjects":             "বিষয়সমূহ",
	"Teacher subjects":     "শিক্ষকের বিষয়",
	"Subject heads":        "বিষয় প্রধান",
	"Class subjects":       "শ্রেণির বিষয়",
	"Subject teachers":     "বিষয় শিক্ষক",
	"Take attendance":      "হাজিরা নিন",
	"Attendance report":    "উপস্থিতি রিপোর্ট",
	"Exams":                "পরীক্ষা",
	"Enter marks":          "নম্বর দিন",
	"Grading system":       "গ্রেডিং পদ্ধতি",
	"Report remarks":       "রিপোর্ট মন্তব্য",
	"Publish results":      "ফলাফল প্রকাশ",
	"Results":              "ফলাফল",
	"Fees":                 "ফি",
	"Dues report":          "বকেয়া রিপোর্ট",
	"Notices":              "নোটিশ",
	"Messages":             "বার্তা",
	"Accounts":             "অ্যাকাউন্ট",
	"Language":             "ভাষা",
	"Theme":                "থিম",
	"Audit log":            "অডিট লগ",
	"Backup":               "ব্যাকআপ",
	"My classes":           "আমার শ্রেণি",
	"My subjects":          "আমার বিষয়",
	"My profile":           "আমার প্রোফাইল",
	"My attendance":        "আমার উপস্থিতি",
	"My results":           "আমার ফলাফল",
	"Fees and dues":        "ফি ও বকেয়া",
	"Profile":              "প্রোফাইল",
	"Language and theme":   "ভাষা ও থিম",

	// card descriptions
	"Add, edit and remove students":                 "শিক্ষার্থী যোগ, সম্পাদনা ও মুছুন",
	"Teacher records and their subjects":            "শিক্ষকের তথ্য ও বিষয়",
	"Parent accounts and linked children":           "অভিভাবক অ্যাকাউন্ট ও সন্তান",
	"Students, classes and parent contacts":         "শিক্ষার্থী, শ্রেণি ও অভিভাবকের যোগাযোগ",
	"Print student ID cards":                        "শিক্ষার্থীর আইডি কার্ড প্রিন্ট",
	"Who has a birthday soon":                       "কার জন্মদিন সামনে",
	"Classes, sections, class teachers and leaders": "শ্রেণি, শাখা, শ্রেণি শিক্ষক ও প্রধান",
	"Weekly periods for each class":                 "প্রতিটি শ্রেণির সাপ্তাহিক রুটিন",
	"See and post homework":                         "বাড়ির কাজ দেখুন ও দিন",
	"Holidays, exams and events":                    "ছুটি, পরীক্ষা ও অনুষ্ঠান",
	"Mark a class for any date":                     "যেকোনো তারিখে হাজিরা নিন",
	"Totals by class, student and date range":       "শ্রেণি, শিক্ষার্থী ও সময় অনুযায়ী হিসাব",
	"Create exams and their papers":                 "পরীক্ষা ও বিষয়ভিত্তিক পত্র তৈরি",
	"Fill in marks per class and subject":           "শ্রেণি ও বিষয় অনুযায়ী নম্বর দিন",
	"Choose how marks become grades":                "নম্বর থেকে গ্রেড নির্ধারণ",
	"Teacher comments for report cards":             "রিপোর্ট কার্ডে শিক্ষকের মন্তব্য",
	"Results, ranks and report cards":               "ফলাফল, মেধাক্রম ও রিপোর্ট কার্ড",
	"Fee types, billing and payments":               "ফির ধরন, বিল ও পরিশোধ",
	"Who still owes what":                           "কার কত বকেয়া",
	"Post announcements":                            "ঘোষণা দিন",
	"Write to teachers, students and parents":       "শিক্ষক, শিক্ষার্থী ও অভিভাবককে লিখুন",
	"Create, reset and deactivate logins":           "লগইন তৈরি, রিসেট ও বন্ধ করুন",
	"Update your own password":                      "নিজের পাসওয়ার্ড পরিবর্তন",
	"English or Bangla":                             "ইংরেজি বা বাংলা",
	"Dark or light look":                            "ডার্ক বা লাইট",
	"Who changed what and when":                     "কে কখন কী পরিবর্তন করেছে",
	"Download a copy of the database":               "ডাটাবেসের কপি ডাউনলোড",
	"Classes you teach or lead":                     "আপনার শ্রেণিসমূহ",
	"Subjects you are assigned to":                  "আপনার বিষয়সমূহ",
	"Your weekly periods":                           "আপনার সাপ্তাহিক রুটিন",
	"Mark your classes for today":                   "আজকের হাজিরা নিন",
	"Totals for your classes":                       "আপনার শ্রেণির হিসাব",
	"Marks for your subjects":                       "আপনার বিষয়ের নম্বর",
	"Comments for report cards":                     "রিপোর্ট কার্ডের মন্তব্য",
	"Post homework for your classes":                "আপনার শ্রেণির বাড়ির কাজ দিন",
	"Read and post notices":                         "নোটিশ দেখুন ও দিন",
	"Write to students and parents":                 "শিক্ষার্থী ও অভিভাবককে লিখুন",
	"English or Bangla, dark or light":              "ইংরেজি বা বাংলা, ডার্ক বা লাইট",
	"Your details and class":                        "আপনার তথ্য ও শ্রেণি",
	"Your attendance record":                        "আপনার উপস্থিতির তথ্য",
	"Published exam results":                        "প্রকাশিত ফলাফল",
	"What is paid and what is due":                  "কত পরিশোধ ও কত বকেয়া",
	"Your class timetable":                          "আপনার শ্রেণির রুটিন",
	"Homework for your class":                       "আপনার শ্রেণির বাড়ির কাজ",
	"School announcements":                          "স্কুলের ঘোষণা",
	"Write to your teachers":                        "শিক্ষককে লিখুন",
	"Your child's details and class":                "সন্তানের তথ্য ও শ্রেণি",
	"Your child's attendance":                       "সন্তানের উপস্থিতি",

	// stats
	"Total students":        "মোট শিক্ষার্থী",
	"Total teachers":        "মোট শিক্ষক",
	"Total classes":         "মোট শ্রেণি",
	"Today's attendance":    "আজকের উপস্থিতি",
	"Unpaid fees":           "অপরিশোধিত ফি",
	"Upcoming events":       "আসন্ন অনুষ্ঠান",
	"Present":               "উপস্থিত",
	"Absent":                "অনুপস্থিত",
	"Late":                  "দেরি",
	"Pinned notices":        "গুরুত্বপূর্ণ নোটিশ",
	"Students marked today": "আজ হাজিরা দেওয়া শিক্ষার্থী",
	"Classes not taken yet": "যে শ্রেণির হাজিরা বাকি",
	"Attendance this month": "এই মাসের উপস্থিতি",
	"All results":           "সব ফলাফল",
	"Report card":           "রিপোর্ট কার্ড",
}

// translate returns the Bangla text when the language is "bn".
func translate(lang, text string) string {
	if lang == "bn" {
		if t, ok := bangla[text]; ok {
			return t
		}
	}
	return text
}

// language reads the "lang" cookie (default English).
func language(r *http.Request) string {
	if c, err := r.Cookie("lang"); err == nil && c.Value == "bn" {
		return "bn"
	}
	return "en"
}

// SetLanguage stores the chosen language in a cookie and goes back.
func (a *App) SetLanguage(w http.ResponseWriter, r *http.Request) {
	lang := "en"
	if r.URL.Query().Get("l") == "bn" {
		lang = "bn"
	}
	http.SetCookie(w, &http.Cookie{
		Name: "lang", Value: lang, Path: "/", MaxAge: 365 * 24 * 3600,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	target := "/"
	if next, err := url.Parse(r.Referer()); err == nil && next.Host == r.Host && next.Path != "" {
		target = next.RequestURI()
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}
