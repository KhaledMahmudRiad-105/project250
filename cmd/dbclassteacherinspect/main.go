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

	fmt.Println("CLASS-SUBJECT-TEACHER TABLE")

	rows, err := db.Query("PRAGMA table_info(class_subject_teachers)")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("\nColumns:")
	for rows.Next() {
		var cid, notNull, pk int
		var name, dataType string
		var defaultValue sql.NullString

		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("Column: %s | Type: %s | Not Null: %d | Primary Key: %d\n",
			name, dataType, notNull, pk)
	}
	rows.Close()

	rows, err = db.Query("PRAGMA foreign_key_list(class_subject_teachers)")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("\nForeign Keys:")
	for rows.Next() {
		var id, seq int
		var table, from, to, onUpdate, onDelete, match string

		if err := rows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("Table: %s | From: %s | To: %s\n", table, from, to)
	}
	rows.Close()

	rows, err = db.Query("PRAGMA index_list(class_subject_teachers)")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("\nIndexes:")
	for rows.Next() {
		var seq, unique, partial int
		var name, origin string

		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("Index: %s | Unique: %d\n", name, unique)
	}
	rows.Close()
	rows, err = db.Query(`
		SELECT
			c.name,
			s.name,
			t.name
		FROM class_subject_teachers cst
		JOIN class_subjects cs ON cs.id = cst.class_subject_id
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects s ON s.id = cst.subject_id
		JOIN teachers t ON t.id = cst.teacher_id
		ORDER BY c.id, s.name, t.name
	`)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("\nExisting Teacher Assignments:")
	count := 0

	for rows.Next() {
		var className, subjectName, teacherName string

		if err := rows.Scan(&className, &subjectName, &teacherName); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("Class: %s | Subject: %s | Teacher: %s\n",
			className, subjectName, teacherName)
		count++
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}
	rows.Close()

	fmt.Printf("\nTotal Teacher Assignments: %d\n", count)
}
