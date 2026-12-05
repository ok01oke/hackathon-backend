// Package profile serves the authenticated user's profile.
package profile

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

type Profile struct {
	ID          uint64    `json:"id,string"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

type API struct {
	DB        *sql.DB
	VerifyUID func(context.Context, string) (string, error)
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func failure(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func (api API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		failure(w, 401, "UNAUTHENTICATED", "ログインしてください")
		return
	}
	uid, err := api.VerifyUID(ctx, parts[1])
	if err != nil {
		failure(w, 401, "UNAUTHENTICATED", "ログインしてください")
		return
	}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		var input struct {
			DisplayName string `json:"display_name"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
			failure(w, 400, "INVALID_INPUT", "入力内容を確認してください")
			return
		}
		name := strings.TrimSpace(input.DisplayName)
		if name == "" || utf8.RuneCountInString(name) > 50 {
			failure(w, 400, "INVALID_INPUT", "表示名は1〜50文字で入力してください")
			return
		}
		_, err = api.DB.ExecContext(ctx, "INSERT INTO users (firebase_uid, display_name, created_at) VALUES (?, ?, ?)", uid, name, time.Now().UTC())
		var duplicate *mysql.MySQLError
		switch {
		case err == nil:
			status = http.StatusCreated
		case errors.As(err, &duplicate) && duplicate.Number == 1062:
			// The UID already exists; return the original profile below.
		default:
			log.Printf("create profile: %T", err)
			failure(w, 500, "INTERNAL_ERROR", "プロフィールを登録できませんでした")
			return
		}
	}
	var result Profile
	err = api.DB.QueryRowContext(ctx, "SELECT id, display_name, created_at FROM users WHERE firebase_uid = ?", uid).Scan(&result.ID, &result.DisplayName, &result.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) && r.Method == http.MethodGet {
		respond(w, 200, map[string]any{"profile": nil})
		return
	}
	if err != nil {
		log.Printf("read profile: %T", err)
		failure(w, 500, "INTERNAL_ERROR", "プロフィールを取得できませんでした")
		return
	}
	respond(w, status, map[string]Profile{"profile": result})
}
