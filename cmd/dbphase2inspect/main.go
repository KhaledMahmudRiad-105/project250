package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "modernc.org/sqlite"
)

func main() {
	db, err := sql.Open("sqlite", "./school.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT name
		FROM sqlite_master
		WHERE type = 'table'
		AND name NOT LIKE 'sqlite_%'
		ORDER BY name
	`)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Database tables:")

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			log.Fatal(err)
		}
		fmt.Println("-", name)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}
	rows.Close()

	var students int
	if err := db.QueryRow("SELECT COUNT(*) FROM students").Scan(&students); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("\nTotal students: %d\n", students)

	fmt.Println("\nTeacher-Subject Assignments:")

	rows, err = db.Query(`
        SELECT t.id, t.name, s.id, s.name
        FROM teacher_subjects ts
        JOIN teachers t ON t.id = ts.teacher_id
        JOIN subjects s ON s.id = ts.subject_id
        ORDER BY t.name, s.name
`)
	if err != nil {
		log.Fatal(err)
	}

	for rows.Next() {
		var teacherID, subjectID int
		var teacherName, subjectName string

		if err := rows.Scan(&teacherID, &teacherName, &subjectID, &subjectName); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("Teacher ID: %d | %s | Subject ID: %d | %s\n",
			teacherID, teacherName, subjectID, subjectName)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}
	rows.Close()

	fmt.Println("\nSubject Head Assignments:")

	fmt.Println("\nClass-Subject-Teacher Assignments:")

	rows, err = db.Query(`
        SELECT c.name, s.name, t.name
        FROM class_subject_teachers cst
        JOIN class_subjects cs ON cs.id = cst.class_subject_id
        JOIN classes c ON c.id = cs.class_id
        JOIN subjects s ON s.id = cs.subject_id
        JOIN teachers t ON t.id = cst.teacher_id
        ORDER BY c.name, s.name, t.name
`)
	if err != nil {
		log.Fatal(err)
	}

	for rows.Next() {
		var className, subjectName, teacherName string
		if err := rows.Scan(&className, &subjectName, &teacherName); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("Class: %s | Subject: %s | Teacher: %s\n",
			className, subjectName, teacherName)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}
	rows.Close()

	rows, err = db.Query(`
        SELECT s.name, t.name
        FROM subject_heads sh
        JOIN subjects s ON s.id = sh.subject_id
        JOIN teachers t ON t.id = sh.teacher_id
        ORDER BY s.name
`)
	if err != nil {
		log.Fatal(err)
	}

	for rows.Next() {
		var subjectName, teacherName string
		if err := rows.Scan(&subjectName, &teacherName); err != nil {
			rows.Close()
			log.Fatal(err)
		}
		fmt.Printf("%s -> %s\n", subjectName, teacherName)
	}

	if err := rows.Err(); err != nil {
		log.Fatal(err)
	}
	rows.Close()
	fmt.Println("\nRelevant Table Definitions:")

	rows, err = db.Query(`
        SELECT type, name, sql
        FROM sqlite_master
        WHERE
            (type = 'table' AND name IN (
                'teacher_subjects',
                'subject_heads',
                'class_subjects',
                'class_subject_teachers'
            ))
            OR
            (type = 'index' AND tbl_name IN (
                'teacher_subjects',
                'subject_heads',
                'class_subjects',
                'class_subject_teachers'
            ))
        ORDER BY type, name
`)
	if err != nil {
		log.Fatal(err)
	}

	for rows.Next() {
		var objectType, name string
		var definition sql.NullString

		if err := rows.Scan(&objectType, &name, &definition); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("\n%s: %s\n%s\n", objectType, name, definition.String)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}
	rows.Close()
	fkRows, err := db.Query("PRAGMA foreign_key_check")
	if err != nil {
		log.Fatal(err)
	}
	defer fkRows.Close()

	violations := 0

	for fkRows.Next() {
		var table, parent string
		var rowID sql.NullInt64
		var fkID int

		if err := fkRows.Scan(&table, &rowID, &parent, &fkID); err != nil {
			log.Fatal(err)
		}

		fmt.Printf("Foreign key violation: %s -> %s\n", table, parent)
		violations++
	}

	if err := fkRows.Err(); err != nil {
		log.Fatal(err)
	}

	if violations == 0 {
		fmt.Println("Foreign key check: PASS")
	} else {
		log.Fatalf("Foreign key check failed: %d violation(s)", violations)
	}
}
