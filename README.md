# School Management System (Project 250)

A school management web app written in **Go** (standard library + `modernc.org/sqlite`
+ `golang.org/x/crypto/bcrypt`) with plain HTML templates, one CSS file and a little
vanilla JavaScript.

It has three separate sign-in portals (admin, teacher, student — plus parents), role-based
dashboards, attendance, exams and report cards, timetable, homework, notices, calendar,
messages, fees, ID cards, CSV import, an audit log and database backups.

---

## 1. Setup

Requirements: **Go 1.26** (see `go.mod`). No C compiler is needed (the SQLite driver is pure Go).

```bash
git clone https://github.com/KhaledMahmudRiad-105/project250.git
cd project250
go mod tidy                 # downloads modules and fills go.sum
cp .env.example .env        # then edit .env (at least SESSION_SECRET)
go run ./cmd/server
```

Open <http://localhost:8080/login>.

On the **first run** with an empty database the server:

1. creates every table by running `migrations/001_*.sql`, `002_*.sql`, … in order;
2. creates the first admin account and prints its password once in the console
   (or uses `ADMIN_PASSWORD` from `.env`).

The admin must choose a new password at the first sign-in.

An existing `school.db` is upgraded the same way: only the migrations it has not run yet
are applied, and existing data is kept.

### `.env` variables

| Variable          | Default        | Meaning |
|-------------------|----------------|---------|
| `PORT`            | `8080`         | HTTP port |
| `DB_PATH`         | `./school.db`  | SQLite database file |
| `SESSION_SECRET`  | *(random)*     | Key used to sign session tokens before they are stored. Use 32+ random characters, e.g. `openssl rand -hex 32`. If it is missing, a random one is used and everyone is signed out on restart. |
| `ADMIN_USERNAME`  | `admin`        | Username of the first admin (only used when no admin exists) |
| `ADMIN_PASSWORD`  | *(printed)*    | Password of the first admin. Leave empty to get a random one printed once. |
| `UPLOAD_DIR`      | `./uploads`    | Where student photos are stored |
| `COOKIE_SECURE`   | `false`        | Set `true` when the site runs over HTTPS |

### Default accounts

| Who      | How the account is made | Username |
|----------|-------------------------|----------|
| Admin    | Seeded on first run     | `admin` (or `ADMIN_USERNAME`) |
| Teacher  | Admin → Settings → Accounts | the teacher's email (or any name) — teachers may sign in with username **or** email |
| Student  | Admin → Accounts → "Create accounts and download passwords" (bulk) or one by one | `S` + student ID with 4 digits, e.g. `S0241`. Students may also type **class-roll**, e.g. `5-12` for Class 5, roll 12 |
| Parent   | Admin → Parents (add + link children) → Accounts (role Parent) | chosen by the admin |

Every new or reset account gets a **temporary password** and must change it at the first sign-in.

---

## 2. Running the tests

```bash
go vet ./...
go test ./...
```

The tests create temporary databases, so they never touch `school.db`. They cover:

- migrations on an empty database (and running them twice);
- foreign keys being enforced on every pooled connection;
- assignment rules (a teacher must teach a subject to head it, teach it in a class, or be timetabled for it);
- delete guards (teachers, subjects, students with records);
- duplicate roll numbers, search and pagination;
- grading, GPA, class rank, and marks being locked after publishing;
- the login flow: wrong password, wrong portal, forced password change, CSRF, lockout after 5 failures,
  logout, and students being blocked from admin pages.

---

## 3. Project layout

```
cmd/server/          main.go (config, start-up), env.go (.env loader)
migrations/          001_core_tables.sql … 017_fees.sql  (embedded and run on start-up)
internal/db/         Open() with the DSN pragmas, Migrate() with schema_migrations
internal/store/      ALL SQL lives here (students.go, teachers.go, exams.go, fees.go …)
internal/handlers/   HTTP handlers, middleware, sessions, CSRF, nav, translations
templates/           layout.html (header, nav, footer) + one file per page
static/              css/app.css (the only stylesheet), js/app.js, img/logo.svg
```

How a request flows:

```
browser → secureHeaders → loadUser (session cookie) → csrf (check POST token)
        → requireLogin (+ forced password change) → mux route → only(roles) → handler
        → store (SQL) → render(template inside layout.html)
```

### Security notes

- Passwords: bcrypt. Sessions: 32 random bytes in an `HttpOnly`, `SameSite=Lax` cookie; the
  database only stores an HMAC of the token (keyed with `SESSION_SECRET`). Sessions expire
  after 12 hours; logout deletes the session.
- Each portal only accepts its own role. 5 failed attempts lock an account for 10 minutes.
- Every POST form carries a CSRF token that is checked in middleware.
- Foreign keys, `busy_timeout` and WAL are set in the DSN, so every connection gets them.
- Photos: content type checked from the file bytes (JPEG/PNG/WebP), max 2 MB, random file
  names, served only to signed-in users.
- Teachers only see and change their own classes/subjects; students and parents are read-only
  and only see their own (or their children's) data; results only after publishing.

---

## 4. Routes

Public: `GET /login`, `GET|POST /login/{admin|teacher|student|parent}`, `GET /static/…`, `GET /health`, `GET /lang`.

| Area | Routes | Roles |
|------|--------|-------|
| Dashboard, settings | `GET /`, `GET /settings`, `GET|POST /password`, `POST /logout` | everyone |
| Students | `GET|POST /students`, `GET|POST /students/edit`, `POST /students/delete`, `GET /students/view`, `POST /students/photo`, `GET /uploads/students/{file}` | admin (photos: signed in) |
| Teachers | `GET|POST /teachers`, `GET|POST /teachers/edit`, `POST /teachers/delete` | admin |
| Parents, directory, birthdays | `GET|POST /parents`, `GET|POST /parents/edit`, `POST /parents/delete`, `POST /parents/link`, `POST /parents/unlink`, `GET /directory`, `GET /birthdays` | admin |
| Classes & subjects | `GET|POST /classes`, `POST /classes/rename`, `/classes/delete`, `/classes/teacher`, `/classes/teacher/remove`, `POST /sections`, `/sections/delete`, `POST /school-roles`, `/school-roles/remove`, `/subjects…`, `/teacher-subjects…`, `/subject-heads…`, `/class-subjects…`, `/class-subject-teachers…` | admin |
| Attendance | `GET|POST /attendance/take`, `GET /attendance/report` (`?format=csv`) | admin, teacher (own classes; today only) |
| Exams & results | `GET|POST /exams`, `GET /exams/view`, `POST /exams/papers`, `/exams/papers/delete`, `/exams/publish`, `/exams/delete`, `GET|POST /grading`, `POST /grading/delete` | admin |
| | `GET|POST /marks`, `GET|POST /remarks`, `GET /results` | admin, teacher (own subjects/classes) |
| | `GET /results/card` | admin, teacher, the student, their parents (after publishing) |
| Timetable, homework, notices, calendar | `GET /timetable`, `GET /homework`, `GET /notices`, `GET /calendar` | everyone (filtered) |
| | `POST /timetable`, `/timetable/delete`, `POST /calendar`, `/calendar/delete` | admin |
| | `POST /homework`, `/homework/delete`, `POST /notices`, `/notices/delete` | admin, teacher |
| Messages | `GET /messages`, `GET /messages/view`, `GET /messages/new`, `POST /messages` | everyone (allowed contacts only) |
| Fees | `GET /fees`, `POST /fees/types`, `/fees/types/delete`, `/fees/bill`, `GET /fees/student`, `POST /fees/pay`, `GET /dues` (`?format=csv`) | admin |
| | `GET /fees/receipt` | admin, the student, their parents |
| Student / parent pages | `GET /me`, `/me/attendance`, `/me/results`, `/me/fees` (parents add `?student=ID`) | student, parent |
| Teacher pages | `GET /my/classes`, `GET /my/subjects` | teacher |
| Accounts | `GET|POST /accounts`, `POST /accounts/reset`, `/accounts/active`, `/accounts/bulk-students` | admin |
| Admin tools | `GET /id-cards`, `GET /import`, `POST /import/preview`, `POST /import`, `GET /audit`, `GET|POST /backup` | admin |

---

## 5. Database diagram

```mermaid
erDiagram
    classes ||--o{ students : has
    classes ||--o{ sections : has
    sections ||--o{ students : groups
    classes ||--o| class_teachers : "led by"
    teachers ||--o| class_teachers : leads
    teachers ||--o{ teacher_subjects : "qualified for"
    subjects ||--o{ teacher_subjects : ""
    teacher_subjects ||--o| subject_heads : "head of subject"
    classes ||--o{ class_subjects : studies
    subjects ||--o{ class_subjects : ""
    class_subjects ||--o{ class_subject_teachers : "taught by"
    teacher_subjects ||--o{ class_subject_teachers : ""
    teachers ||--o| school_roles : "principal / VP"
    students ||--o{ attendance : ""
    exams ||--o{ exam_papers : "class + subject"
    exams ||--o{ marks : ""
    students ||--o{ marks : ""
    subjects ||--o{ marks : ""
    exams ||--o{ report_remarks : ""
    students ||--o{ report_remarks : ""
    classes ||--o{ timetable : ""
    teacher_subjects ||--o{ timetable : ""
    classes ||--o{ homework : ""
    classes ||--o{ notices : "audience = class"
    parents ||--o{ parent_students : ""
    students ||--o{ parent_students : ""
    teachers ||--o| users : login
    students ||--o| users : login
    parents ||--o| users : login
    users ||--o{ sessions : ""
    users ||--o{ messages : "sends / receives"
    classes ||--o{ fee_types : ""
    fee_types ||--o{ invoices : ""
    students ||--o{ invoices : ""
    invoices ||--o{ payments : ""
```

Other tables: `grades` (grading scale), `events` (calendar), `audit_log`, `schema_migrations`.

Key rules enforced by the database itself:

- `UNIQUE(class_id, roll_number)` — no duplicate roll in a class.
- `class_subject_teachers` and `subject_heads` reference `teacher_subjects`, so a teacher can only
  teach / head a subject they are registered for.
- `timetable` has `UNIQUE(class_id, day, period)` and `UNIQUE(teacher_id, day, period)` — no double-booking.
- `invoices` has `UNIQUE(student_id, fee_type_id, month)` — a student is never billed twice.
- `users` CHECKs that a teacher account points to a teacher, a student account to a student, etc.

---

## 6. Everyday tasks (admin)

1. **Classes and subjects** → add sections, choose class teachers, principal / vice-principal.
2. **Teacher subjects** → which subjects each teacher can teach; **Subject teachers** → who teaches
   each subject in each class (needed before teachers can take attendance or enter marks).
3. **Accounts** → create teacher accounts; bulk-create student accounts (CSV of one-time passwords).
4. **Exams** → create an exam, add papers (one class at a time, all subjects or one), let teachers
   enter marks, add remarks, then **Publish results** so students and parents can see report cards.
5. **Fees** → add fee types per class, bill a class for a month, record payments, print receipts,
   check the **Dues report**.
6. **Backup** → download a copy of the database regularly.
