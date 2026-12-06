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

	fmt.Println("Class-Subject Assignments:")

	rows, err := db.Query(`
		SELECT cs.id, c.name, s.name
		FROM class_subjects cs
		JOIN classes c ON c.id = cs.class_id
		JOIN subjects s ON s.id = cs.subject_id
		ORDER BY c.id, s.name
	`)
	if err != nil {
		log.Fatal(err)
	}

	count := 0

	for rows.Next() {
		var id int
		var className, subjectName string

		if err := rows.Scan(&id, &className, &subjectName); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("ID: %d | Class: %s | Subject: %s\n",
			id, className, subjectName)

		count++
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}
	rows.Close()

	fmt.Printf("\nTotal Class-Subject Assignments: %d\n", count)
}
