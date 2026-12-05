package profile

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

// The integration fixture supplies an isolated database with migration 001 applied.
func TestProfileLifecycle(t *testing.T) {
	dsn := os.Getenv("PROFILE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL fixture")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	api := API{DB: db, VerifyUID: func(_ context.Context, token string) (string, error) {
		switch token {
		case "A", "B":
			return token, nil
		}
		return "", errors.New("invalid test token")
	}}
	request := func(method, token, name string) *httptest.ResponseRecorder {
		path := "/me"
		if method == "POST" {
			path = "/me/profile"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(name))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		return w
	}
	check := func(method, token, body string, code int, contains string) {
		t.Helper()
		w := request(method, token, body)
		if w.Code != code || !strings.Contains(w.Body.String(), contains) {
			t.Fatalf("got %d %s", w.Code, w.Body)
		}
	}
	check("GET", "", "", 401, "UNAUTHENTICATED")
	check("GET", "invalid", "", 401, "UNAUTHENTICATED")
	check("GET", "A", "", 200, `"profile":null`)
	check("POST", "A", `{"display_name":"  "}`, 400, "INVALID_INPUT")
	check("POST", "A", `{"display_name":"a","uid":"B"}`, 400, "INVALID_INPUT")
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- request("POST", "A", `{"display_name":" あおい "}`) }()
	}
	var statuses []int
	for range 2 {
		w := <-results
		var out struct{ Profile Profile }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Profile.ID == 0 || out.Profile.DisplayName != "あおい" || out.Profile.CreatedAt.IsZero() {
			t.Fatalf("unexpected profile: %s", w.Body)
		}
		statuses = append(statuses, w.Code)
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 201}) {
		t.Fatal(statuses)
	}
	check("POST", "A", `{"display_name":"別名"}`, 200, "あおい")
	check("GET", "B", "", 200, `"profile":null`)
	check("POST", "B", `{"display_name":"はる"}`, 201, "はる")
	check("GET", "A", "", 200, "あおい")
	check("GET", "B", "", 200, "はる")
}
