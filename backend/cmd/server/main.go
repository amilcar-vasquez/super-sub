package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"

	_ "modernc.org/sqlite"

	"supersub/internal/auth"
	"supersub/internal/httpapi"
	"supersub/internal/store"
)

func main() {
	dbPath := env("SQLITE_PATH", "./data/app.db")
	if err := os.MkdirAll(dirName(dbPath), 0o755); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	repo, err := store.NewSQLite(db)
	if err != nil {
		log.Fatal(err)
	}
	sessions := auth.NewSessions(env("APP_SECRET", "development-only-secret"))
	server := httpapi.New(repo, sessions)

	addr := env("HTTP_ADDR", ":8080")
	log.Printf("subsistence API listening on %s", addr)
	if err := http.ListenAndServe(addr, withCORS(server)); err != nil {
		log.Fatal(err)
	}
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func dirName(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[:i]
		}
	}
	return "."
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PATCH,PUT,DELETE,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
