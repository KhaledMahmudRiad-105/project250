// Command server starts the School Management System web application.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/KhaledMahmudRiad-105/project250/internal/db"
	"github.com/KhaledMahmudRiad-105/project250/internal/handlers"
)

func main() {
	loadEnvFile(".env")

	port := getenv("PORT", "8080")
	dbPath := getenv("DB_PATH", "./school.db")

	database, err := db.Open(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	app, err := handlers.New(database, handlers.Config{
		DBPath:    dbPath,
		UploadDir: getenv("UPLOAD_DIR", "./uploads"),
	})
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("Server running at http://localhost:%s", port)
	log.Fatal(server.ListenAndServe())
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
