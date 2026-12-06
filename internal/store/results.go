package store

import "sort"

// SubjectResult is one line of a report card.
type SubjectResult struct {
	SubjectName string
	Full        float64
	Pass        float64
	Score       float64
	HasScore    bool
	Grade       string
	GPA         float64
	Passed      bool
}

// StudentResult is a student's whole result in one exam.
type StudentResult struct {
	Student
	Subjects []SubjectResult
	Total    float64
	MaxTotal float64
	Percent  float64
	GPA      float64
	Grade    string
	Passed   bool // passed every subject
	Rank     int  // 1 = top of the class, 0 = no marks yet
	Remark   string
}

// ClassResults calculates grades, GPA and class rank for every student of a
// class in one exam. Rules:
//   - subject grade/GPA come from the percentage and the admin's grade table;
//   - a missing mark or a score below the pass marks fails that subject;
//   - failing any subject makes the overall GPA 0.00 and grade F;
//   - otherwise GPA = average of the subject GPAs;
//   - rank is by total marks (equal totals share a rank).
func (s *Store) ClassResults(examID, classID int64) ([]StudentResult, error) {
	papers, err := s.ListPapers(examID)
	if err != nil {
		return nil, err
	}
	var classPapers []Paper
	for _, p := range papers {
		if p.ClassID == classID {
			classPapers = append(classPapers, p)
		}
	}
	students, err := s.StudentsInClass(classID)
	if err != nil {
		return nil, err
	}
	grades, err := s.ListGrades()
	if err != nil {
		return nil, err
	}
	remarks, err := s.Remarks(examID, classID)
	if err != nil {
		return nil, err
	}

	// scores[studentID][subjectID] = score
	scores := map[int64]map[int64]float64{}
	rows, err := s.DB.Query(`
		SELECT m.student_id, m.subject_id, m.score FROM marks m
		JOIN students st ON st.id = m.student_id
		WHERE m.exam_id = ? AND st.class_id = ?`, examID, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var studentID, subjectID int64
		var score float64
		if err := rows.Scan(&studentID, &subjectID, &score); err != nil {
			return nil, err
		}
		if scores[studentID] == nil {
			scores[studentID] = map[int64]float64{}
		}
		scores[studentID][subjectID] = score
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	results := make([]StudentResult, len(students))
	for i, st := range students {
		res := StudentResult{Student: st, Passed: len(classPapers) > 0, Remark: remarks[st.ID]}
		gpaSum := 0.0
		for _, p := range classPapers {
			line := SubjectResult{SubjectName: p.SubjectName, Full: p.FullMarks, Pass: p.PassMarks, Grade: "—"}
			if score, ok := scores[st.ID][p.SubjectID]; ok {
				line.Score, line.HasScore = score, true
				line.Grade, line.GPA = GradeFor(100*score/p.FullMarks, grades)
				line.Passed = score >= p.PassMarks
				res.Total += score
			}
			if !line.Passed {
				line.GPA = 0
				if line.HasScore {
					line.Grade = "F"
				}
				res.Passed = false
			}
			gpaSum += line.GPA
			res.MaxTotal += p.FullMarks
			res.Subjects = append(res.Subjects, line)
		}
		if res.MaxTotal > 0 {
			res.Percent = 100 * res.Total / res.MaxTotal
		}
		if res.Passed {
			res.GPA = gpaSum / float64(len(classPapers))
			res.Grade = gradeForGPA(res.GPA, grades)
		} else {
			res.Grade = "F"
		}
		results[i] = res
	}

	rankByTotal(results, scores)
	return results, nil
}

// gradeForGPA picks the best grade whose GPA is not above the average GPA.
func gradeForGPA(gpa float64, grades []Grade) string {
	for _, g := range grades { // sorted best first
		if gpa >= g.GPA {
			return g.Grade
		}
	}
	return "F"
}

// rankByTotal sets Rank: highest total = 1, equal totals share a rank.
// Students without any marks are not ranked.
func rankByTotal(results []StudentResult, scores map[int64]map[int64]float64) {
	order := make([]int, 0, len(results))
	for i := range results {
		if len(scores[results[i].ID]) > 0 {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		return results[order[a]].Total > results[order[b]].Total
	})
	for pos, i := range order {
		if pos > 0 && results[i].Total == results[order[pos-1]].Total {
			results[i].Rank = results[order[pos-1]].Rank
		} else {
			results[i].Rank = pos + 1
		}
	}
}

// ExamsForClass lists exams that have papers for a class (only published ones if onlyPublished).
func (s *Store) ExamsForClass(classID int64, onlyPublished bool) ([]Exam, error) {
	rows, err := s.DB.Query(`
		SELECT e.id, e.name, COALESCE(e.exam_date, ''), e.published,
		       (SELECT COUNT(*) FROM exam_papers p WHERE p.exam_id = e.id AND p.class_id = ?)
		FROM exams e
		WHERE EXISTS (SELECT 1 FROM exam_papers p WHERE p.exam_id = e.id AND p.class_id = ?)
		  AND (? = 0 OR e.published = 1)
		ORDER BY COALESCE(e.exam_date, '') DESC, e.id DESC`, classID, classID, onlyPublished)
	return collect(rows, err, scanExam)
}
