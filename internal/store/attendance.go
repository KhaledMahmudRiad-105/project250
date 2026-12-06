package store

// AttendanceRow is one student on the "take attendance" sheet.
type AttendanceRow struct {
	Student
	Status string // present, absent, late, or "" when not marked yet
}

// AttendanceSheet lists a class for one date with any status already saved.
func (s *Store) AttendanceSheet(classID int64, date string) ([]AttendanceRow, error) {
	students, err := s.StudentsInClass(classID)
	if err != nil {
		return nil, err
	}
	statuses := map[int64]string{}
	rows, err := s.DB.Query(`
		SELECT a.student_id, a.status FROM attendance a
		JOIN students s ON s.id = a.student_id
		WHERE s.class_id = ? AND a.attendance_date = ?`, classID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, err
		}
		statuses[id] = status
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]AttendanceRow, len(students))
	for i, st := range students {
		out[i] = AttendanceRow{Student: st, Status: statuses[st.ID]}
	}
	return out, nil
}

// SaveAttendance stores the whole class in ONE transaction: either every
// student is saved or none is. Students not in the class are ignored.
func (s *Store) SaveAttendance(classID int64, date string, userID int64, statuses map[int64]string) (int, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	saved := 0
	for studentID, status := range statuses {
		res, err := tx.Exec(`
			INSERT INTO attendance (student_id, attendance_date, status, recorded_by, recorded_at)
			SELECT id, ?, ?, ?, ? FROM students WHERE id = ? AND class_id = ?
			ON CONFLICT (student_id, attendance_date) DO UPDATE SET
				status = excluded.status, recorded_by = excluded.recorded_by, recorded_at = excluded.recorded_at`,
			date, status, nullInt(userID), Now(), studentID, classID)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		saved += int(n)
	}
	return saved, tx.Commit()
}

// AttendanceTotals counts the days of one student (or one class) in a date range.
type AttendanceTotals struct {
	ID      int64  // student or class ID
	Name    string // student or class name
	Roll    string
	Present int
	Absent  int
	Late    int
}

func (t AttendanceTotals) Total() int { return t.Present + t.Absent + t.Late }

// Percent counts late as attended.
func (t AttendanceTotals) Percent() float64 {
	if t.Total() == 0 {
		return 0
	}
	return 100 * float64(t.Present+t.Late) / float64(t.Total())
}

func scanTotals(r scanner) (AttendanceTotals, error) {
	var t AttendanceTotals
	err := r.Scan(&t.ID, &t.Name, &t.Roll, &t.Present, &t.Absent, &t.Late)
	return t, err
}

// StudentTotals returns per-student totals for a class (classID 0 = whole school).
func (s *Store) StudentTotals(classID int64, from, to string) ([]AttendanceTotals, error) {
	rows, err := s.DB.Query(`
		SELECT s.id, s.name || ' (' || c.name || ')', s.roll_number,
		       COALESCE(SUM(a.status = 'present'), 0),
		       COALESCE(SUM(a.status = 'absent'), 0),
		       COALESCE(SUM(a.status = 'late'), 0)
		FROM students s
		JOIN classes c ON c.id = s.class_id
		LEFT JOIN attendance a ON a.student_id = s.id AND a.attendance_date BETWEEN ? AND ?
		WHERE ? = 0 OR s.class_id = ?
		GROUP BY s.id`+studentOrder, from, to, classID, classID)
	return collect(rows, err, scanTotals)
}

// ClassTotals returns one row per class.
func (s *Store) ClassTotals(from, to string, classIDs []int64) ([]AttendanceTotals, error) {
	rows, err := s.DB.Query(`
		SELECT c.id, c.name, '',
		       COALESCE(SUM(a.status = 'present'), 0),
		       COALESCE(SUM(a.status = 'absent'), 0),
		       COALESCE(SUM(a.status = 'late'), 0)
		FROM classes c
		LEFT JOIN students s ON s.class_id = c.id
		LEFT JOIN attendance a ON a.student_id = s.id AND a.attendance_date BETWEEN ? AND ?
		GROUP BY c.id ORDER BY c.id`, from, to)
	list, err := collect(rows, err, scanTotals)
	if err != nil || classIDs == nil {
		return list, err
	}
	var mine []AttendanceTotals // teachers only see their own classes
	for _, t := range list {
		for _, id := range classIDs {
			if t.ID == id {
				mine = append(mine, t)
			}
		}
	}
	return mine, nil
}

// AttendanceRecord is one day of one student.
type AttendanceRecord struct {
	Date   string
	Status string
}

func (s *Store) StudentAttendance(studentID int64, from, to string) ([]AttendanceRecord, error) {
	rows, err := s.DB.Query(`
		SELECT attendance_date, status FROM attendance
		WHERE student_id = ? AND attendance_date BETWEEN ? AND ?
		ORDER BY attendance_date DESC`, studentID, from, to)
	return collect(rows, err, func(r scanner) (AttendanceRecord, error) {
		var rec AttendanceRecord
		err := r.Scan(&rec.Date, &rec.Status)
		return rec, err
	})
}
