package items

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMarketplaceLifecycle(t *testing.T) {
	dsn := os.Getenv("PROFILE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL fixture with 001 and 002")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	prefix := time.Now().UTC().Format("150405.000000000")
	for _, name := range []string{"seller", "buyer", "other"} {
		_, err := db.Exec("INSERT INTO users (firebase_uid,display_name,created_at) VALUES (?,?,UTC_TIMESTAMP())", prefix+name, name)
		if err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	API{DB: db, VerifyUID: func(_ context.Context, token string) (string, error) {
		if token == "invalid" {
			return "", errors.New("invalid token")
		}
		return prefix + token, nil
	}}.Register(mux)
	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	check := func(method, path, token, body string, status int, contains string) string {
		t.Helper()
		w := call(method, path, token, body)
		s := w.Body.String()
		if w.Code != status || !strings.Contains(s, contains) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, s)
		}
		return s
	}
	listing := `{"client_request_id":"3088dd92-3582-4b51-91dd-a7b358958666","title":" リュック ","description":" A4対応 ","price_yen":3500}`
	check("POST", "/items", "", listing, 401, "UNAUTHENTICATED")
	check("POST", "/items", "missing", listing, 409, "PROFILE_REQUIRED")
	check("GET", "/items", "invalid", "", 401, "UNAUTHENTICATED")
	check("GET", "/items", "missing", "", 200, "items")
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { responses <- call("POST", "/items", "seller", listing) }()
	}
	var statuses []int
	var productID string
	for range 2 {
		w := <-responses
		var out struct{ Item struct{ ID string } }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Item.ID == "" {
			t.Fatal(w.Body.String())
		}
		if productID != "" && out.Item.ID != productID {
			t.Fatal("duplicate listing")
		}
		productID = out.Item.ID
		statuses = append(statuses, w.Code)
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 201}) {
		t.Fatal(statuses)
	}
	check("POST", "/items", "seller", strings.Replace(listing, "3500", "3501", 1), 409, "ITEM_REQUEST_CONFLICT")
	path := "/items/" + productID
	check("GET", "/items?q=A4&max_price_yen=3500&available_only=true", "", "", 200, "リュック")
	check("GET", "/items?q=missing", "", "", 200, `"items":[]`)
	check("GET", "/items?limit=51", "", "", 400, "INVALID_INPUT")
	check("GET", path, "", "", 200, `"display_name":"seller"`)
	check("POST", path+"/purchase", "seller", "", 403, "OWN_ITEM")
	type sale struct {
		buyer  string
		status int
	}
	sales := make(chan sale, 2)
	for _, buyer := range []string{"buyer", "other"} {
		go func() { sales <- sale{buyer, call("POST", path+"/purchase", buyer, "").Code} }()
	}
	var winner string
	for range 2 {
		result := <-sales
		if result.status == 201 && winner == "" {
			winner = result.buyer
		} else if result.status != 409 {
			t.Fatal(result)
		}
	}
	if winner == "" {
		t.Fatal("no successful purchase")
	}
	check("POST", path+"/purchase", winner, "", 200, `"price_yen":3500`)
	check("GET", path, winner, "", 200, `"viewer_status":"purchased"`)
	check("GET", path, "", "", 200, `"viewer_status":"sold_out"`)
	check("GET", "/items?available_only=true", "", "", 200, `"items":[]`)
}
