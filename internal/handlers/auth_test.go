package handlers

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/KhaledMahmudRiad-105/project250/internal/db"
)

// testServer starts the whole app on a fresh database with admin/Admin12345.
func testServer(t *testing.T) (*httptest.Server, *App) {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	app, err := New(database, Config{
		SessionSecret: "test-secret-that-is-long-enough",
		TemplateDir:   filepath.Join("..", "..", "templates"),
		UploadDir:     t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.SeedAdmin("admin", "Admin12345"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Routes())
	t.Cleanup(srv.Close)
	return srv, app
}

// browser is an HTTP client that keeps cookies and does not follow redirects.
type browser struct {
	t      *testing.T
	base   string
	client *http.Client
}

func newBrowser(t *testing.T, base string) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, base: base, client: &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

var tokenPattern = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)

func (b *browser) get(path string) (*http.Response, string) {
	resp, err := b.client.Get(b.base + path)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp, sb.String()
}

// post submits a form, taking the CSRF token from the page at formPage.
func (b *browser) post(formPage, path string, form url.Values) *http.Response {
	_, body := b.get(formPage)
	m := tokenPattern.FindStringSubmatch(body)
	if m == nil {
		b.t.Fatalf("no CSRF token on %s", formPage)
	}
	form.Set("csrf_token", m[1])
	resp, err := b.client.PostForm(b.base+path, form)
	if err != nil {
		b.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func login(b *browser, portal, username, password string) *http.Response {
	return b.post("/login/"+portal, "/login/"+portal,
		url.Values{"username": {username}, "password": {password}})
}

func TestLoginFlow(t *testing.T) {
	srv, _ := testServer(t)
	b := newBrowser(t, srv.URL)

	// Logged out: everything except /login, /static and /health redirects to /login.
	if resp, _ := b.get("/students"); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("logged-out /students: got %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := b.get("/health"); resp.StatusCode != http.StatusOK {
		t.Fatalf("/health should be public, got %d", resp.StatusCode)
	}

	// Wrong password.
	if resp := login(b, "admin", "admin", "wrong-password"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password: want 401, got %d", resp.StatusCode)
	}
	// Right account, wrong portal.
	if resp := login(b, "student", "admin", "Admin12345"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("admin on student portal: want 401, got %d", resp.StatusCode)
	}

	// Correct login: first sign-in must change the password.
	resp := login(b, "admin", "admin", "Admin12345")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/password" {
		t.Fatalf("first login: got %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := b.get("/students"); resp.Header.Get("Location") != "/password" {
		t.Fatal("must change password before using the app")
	}
	resp = b.post("/password", "/password", url.Values{
		"current_password": {"Admin12345"}, "new_password": {"BetterPass99"}, "confirm_password": {"BetterPass99"},
	})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("password change: got %d", resp.StatusCode)
	}
	if resp, body := b.get("/"); resp.StatusCode != http.StatusOK || !strings.Contains(body, "Hello") {
		t.Fatalf("dashboard after login: %d", resp.StatusCode)
	}

	// A POST without the CSRF token is refused.
	r, _ := b.client.PostForm(srv.URL+"/students", url.Values{"name": {"X"}})
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("missing CSRF token: want 403, got %d", r.StatusCode)
	}

	// Logout destroys the session.
	b.post("/", "/logout", url.Values{})
	if resp, _ := b.get("/"); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("after logout: want redirect, got %d", resp.StatusCode)
	}
}

func TestLockAfterFiveFailures(t *testing.T) {
	srv, _ := testServer(t)
	b := newBrowser(t, srv.URL)
	for i := 0; i < maxFailedLogins; i++ {
		login(b, "admin", "admin", "wrong-password")
	}
	// Even the right password is refused while locked.
	if resp := login(b, "admin", "admin", "Admin12345"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("locked account: want 401, got %d", resp.StatusCode)
	}
}

func TestStudentCannotOpenAdminPages(t *testing.T) {
	srv, app := testServer(t)
	classID, _ := app.DB.Exec("INSERT INTO classes (name) VALUES ('Class 5')")
	cid, _ := classID.LastInsertId()
	res, _ := app.DB.Exec("INSERT INTO students (name, roll_number, class_id) VALUES ('Kid', '12', ?)", cid)
	sid, _ := res.LastInsertId()
	hash, _ := hashPassword("KidPass123")
	app.DB.Exec(`INSERT INTO users (username, password_hash, role, student_id, must_change_password)
		VALUES ('S0001', ?, 'student', ?, 0)`, hash, sid)

	b := newBrowser(t, srv.URL)
	if resp := login(b, "admin", "S0001", "KidPass123"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("a student must not sign in through the admin portal")
	}
	// class-roll login: Class 5, roll 12
	if resp := login(b, "student", "5-12", "KidPass123"); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("student login with class-roll failed: %d", resp.StatusCode)
	}
	for _, path := range []string{"/students", "/accounts", "/teachers"} {
		if resp, _ := b.get(path); resp.StatusCode != http.StatusForbidden {
			t.Errorf("student GET %s: want 403, got %d", path, resp.StatusCode)
		}
	}
}
