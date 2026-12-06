package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	_ "modernc.org/sqlite"
)

func main() {
	ctx := context.Background()

	database, err := sql.Open("sqlite", "./school.db")
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	database.SetMaxOpenConns(1)

	conn, err := database.Conn(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	var before int
	err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM teacher_subjects").Scan(&before)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Teacher-subject assignments before migration: %d\n", before)

	_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF")
	if err != nil {
		log.Fatal(err)
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}

	fail := func(err error) {
		_ = tx.Rollback()
		log.Fatal(err)
	}

	_, err = tx.ExecContext(ctx, `
		CREATE TABLE teacher_subjects_new (
			teacher_id INTEGER NOT NULL,
			subject_id INTEGER NOT NULL,
			PRIMARY KEY(teacher_id, subject_id),
			FOREIGN KEY (teacher_id) REFERENCES teachers(id),
			FOREIGN KEY (subject_id) REFERENCES subjects(id)
		)
	`)
	if err != nil {
		fail(err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO teacher_subjects_new (teacher_id, subject_id)
		SELECT teacher_id, subject_id
		FROM teacher_subjects
	`)
	if err != nil {
		fail(err)
	}

	_, err = tx.ExecContext(ctx, "DROP TABLE teacher_subjects")
	if err != nil {
		fail(err)
	}

	_, err = tx.ExecContext(ctx, "ALTER TABLE teacher_subjects_new RENAME TO teacher_subjects")
	if err != nil {
		fail(err)
	}

	if err := tx.Commit(); err != nil {
		log.Fatal(err)
	}

	_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = ON")
	if err != nil {
		log.Fatal(err)
	}

	var after int
	err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM teacher_subjects").Scan(&after)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Teacher-subject assignments after migration: %d\n", after)

	if before != after {
		log.Fatalf("Assignment count changed: before=%d, after=%d", before, after)
	}

	rows, err := conn.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		log.Fatal(err)
	}

	violations := 0

	for rows.Next() {
		var table, parent string
		var rowID sql.NullInt64
		var fkID int

		if err := rows.Scan(&table, &rowID, &parent, &fkID); err != nil {
			rows.Close()
			log.Fatal(err)
		}

		fmt.Printf("Foreign key violation: %s -> %s\n", table, parent)
		violations++
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		log.Fatal(err)
	}
	rows.Close()

	if violations > 0 {
		log.Fatalf("Migration finished with %d foreign key violation(s)", violations)
	}

	fmt.Println("Foreign key check: PASS")
	fmt.Println("Multi-subject teacher migration completed successfully.")
}
