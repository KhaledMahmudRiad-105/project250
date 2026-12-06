// Command server starts the School Management System web application.
package main

import (
	"crypto/rand"
	"encoding/hex"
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

	secret := os.Getenv("SESSION_SECRET")
	if len(secret) < 16 {
		log.Println("WARNING: SESSION_SECRET is missing or short; using a random one (everyone is signed out when the server restarts)")
		secret = randomSecret()
	}

	app, err := handlers.New(database, handlers.Config{
		SessionSecret: secret,
		DBPath:        dbPath,
		UploadDir:     getenv("UPLOAD_DIR", "./uploads"),
		SecureCookies: os.Getenv("COOKIE_SECURE") == "true",
	})
	if err != nil {
		log.Fatal(err)
	}

	// First run: create the first admin (ADMIN_USERNAME / ADMIN_PASSWORD or a printed password).
	if err := app.SeedAdmin(os.Getenv("ADMIN_USERNAME"), os.Getenv("ADMIN_PASSWORD")); err != nil {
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

func randomSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
