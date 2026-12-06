package store

// Stats are the numbers in the strip at the top of the admin dashboard.
type Stats struct {
	Students          int
	Teachers          int
	Classes           int
	AttendanceMarked  int     // students marked today
	AttendancePercent float64 // present or late, out of those marked today
	UnpaidFees        float64
	UpcomingEvents    int
}

func (s *Store) DashboardStats(today string) (Stats, error) {
	var st Stats
	err := s.DB.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM events WHERE event_date BETWEEN ? AND date(?, '+30 days')) +
			(SELECT COUNT(*) FROM exams WHERE exam_date BETWEEN ? AND date(?, '+30 days')),
			(SELECT COUNT(*) FROM students),
			(SELECT COUNT(*) FROM teachers),
			(SELECT COUNT(*) FROM classes),
			(SELECT COUNT(*) FROM attendance WHERE attendance_date = ?),
			COALESCE((SELECT 100.0 * SUM(status IN ('present', 'late')) / COUNT(*)
			          FROM attendance WHERE attendance_date = ?), 0)`,
		today, today, today, today, today, today).
		Scan(&st.UpcomingEvents, &st.Students, &st.Teachers, &st.Classes, &st.AttendanceMarked, &st.AttendancePercent)
	if err != nil {
		return st, err
	}
	st.UnpaidFees, err = s.UnpaidTotal()
	return st, err
}
