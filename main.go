package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/ok01oke/hackathon-backend/internal/auth"
	"github.com/ok01oke/hackathon-backend/internal/gemini"
	"github.com/ok01oke/hackathon-backend/internal/items"
	"github.com/ok01oke/hackathon-backend/internal/profile"
	"time"

	"github.com/go-sql-driver/mysql"
)

func main() {
	config := mysql.NewConfig()
	config.User = os.Getenv("MYSQL_USER")
	config.Passwd = os.Getenv("MYSQL_PWD")
	config.Net = "unix"
	config.Addr = os.Getenv("MYSQL_SOCKET")
	config.DBName = os.Getenv("MYSQL_DATABASE")
	config.ParseTime = true
	config.Timeout = 5 * time.Second
	config.AllowCleartextPasswords = true

	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	projectID := os.Getenv("FIREBASE_PROJECT_ID")
	if projectID == "" {
		projectID = "uttc-c10-aika-okemoto-2ebc45"
	}
	client, err := auth.NewClient(context.Background(), projectID)
	if err != nil {
		log.Printf("Firebase initialization: %v", err)
	}
	mux := http.NewServeMux()
	verify := func(ctx context.Context, token string) (string, error) {
		return auth.VerifyUID(ctx, client, token)
	}
	var me http.Handler = profile.API{DB: db, VerifyUID: verify}
	if err != nil {
		verify = nil
		me = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "AUTH_UNAVAILABLE", "message": "認証を利用できません"}})
		})
	}
	drafts := gemini.Client{Project: projectID, Model: os.Getenv("GEMINI_MODEL")}
	items.API{DB: db, VerifyUID: verify, GenerateDraft: drafts.Generate}.Register(mux)
	mux.Handle("GET /me", me)
	mux.Handle("POST /me/profile", me)

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		setHeaders(w)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	mux.HandleFunc("/db-health", func(w http.ResponseWriter, r *http.Request) {
		setHeaders(w)

		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		var result int
		err := db.QueryRowContext(ctx, "SELECT 1").Scan(&result)
		if err != nil {
			log.Printf("DB connection failed: %v", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]string{
				"status":  "error",
				"message": "DBに接続できませんでした",
			})
			return
		}

		json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"result": result,
		})
	})

	mux.HandleFunc("/sample", func(w http.ResponseWriter, r *http.Request) {
		setHeaders(w)

		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		var message string
		err := db.QueryRowContext(
			ctx,
			"SELECT message FROM connection_test WHERE id = ?",
			1,
		).Scan(&message)

		if err != nil {
			log.Printf("Sample query failed: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "データを取得できませんでした",
			})
			return
		}

		json.NewEncoder(w).Encode(map[string]string{
			"message": message,
		})
	})
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Listening on port %s", port)
	log.Fatal(http.ListenAndServe(":"+port, withCORS(mux)))
}

func setHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
}

func withCORS(next http.Handler) http.Handler {
	allowed := os.Getenv("CORS_ALLOWED_ORIGINS")
	if allowed == "" {
		allowed = "https://hackathon-frontend-seven-beta.vercel.app,http://localhost:5173,http://127.0.0.1:5173"
	}
	origins := map[string]bool{}
	for _, origin := range strings.Split(allowed, ",") {
		origins[strings.TrimSpace(origin)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin != "" && origins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
