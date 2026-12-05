package items

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDirectMessageLifecycle(t *testing.T) {
	dsn := os.Getenv("PROFILE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL fixture")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := map[string]int64{}
	for _, name := range []string{"DMA", "DMB", "DMC", "DMD"} {
		res, err := db.Exec("INSERT INTO users (firebase_uid,display_name,created_at) VALUES (?,?,UTC_TIMESTAMP())", name, name)
		if err != nil {
			t.Fatal(err)
		}
		users[name], err = res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
	}
	res, err := db.Exec("INSERT INTO items (seller_id,title,description,price_yen,client_request_id,created_at) VALUES (?,'DM商品','DMテスト',500,'3088dd92-3582-4b51-91dd-a7b358958666',UTC_TIMESTAMP())", users["DMA"])
	if err != nil {
		t.Fatal(err)
	}
	itemID, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	item := fmt.Sprintf("/items/%d", itemID)
	list := fmt.Sprintf("/conversations?item_id=%d", itemID)
	mux := http.NewServeMux()
	API{DB: db, VerifyUID: func(_ context.Context, token string) (string, error) {
		if token == "invalid" {
			return "", errors.New("invalid")
		}
		return token, nil
	}}.Register(mux)
	call := func(method, path, user, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if user != "" {
			r.Header.Set("Authorization", "Bearer "+user)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	check := func(method, path, user, body string, status int, contains string) string {
		t.Helper()
		w := call(method, path, user, body)
		if w.Code != status || !strings.Contains(w.Body.String(), contains) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const question = `{"body":" A4ですか？ "}`
	check("GET", list, "", "", 401, "UNAUTHENTICATED")
	check("GET", list, "invalid", "", 401, "UNAUTHENTICATED")
	check("GET", list, "missing-user", "", 409, "PROFILE_REQUIRED")
	check("POST", item+"/messages", "DMA", question, 403, "OWN_ITEM")
	check("POST", item+"/messages", "DMB", `{"body":" "}`, 400, "INVALID_INPUT")
	// Inject an insert error for this connection's test schema to verify rollback.
	_, err = db.Exec("CREATE TRIGGER dm_test_reject BEFORE INSERT ON messages FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='test failure'")
	if err != nil {
		t.Fatal(err)
	}
	check("POST", item+"/messages", "DMB", question, 500, "INTERNAL_ERROR")
	_, err = db.Exec("DROP TRIGGER dm_test_reject")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM conversations WHERE item_id=?", itemID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("empty conversation after failure: %d %v", count, err)
	}
	ch := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { ch <- call("POST", item+"/messages", "DMB", question) }()
	}
	var id string
	for range 2 {
		w := <-ch
		var sent struct {
			ID string `json:"conversation_id"`
		}
		if err = json.Unmarshal(w.Body.Bytes(), &sent); err != nil || w.Code != 201 || sent.ID == "" || id != "" && id != sent.ID {
			t.Fatal(w.Code, w.Body.String())
		}
		id = sent.ID
	}
	path := "/conversations/" + id + "/messages"
	check("GET", list, "DMC", "", 200, `"conversations":[]`)
	check("GET", list, "DMA", "", 200, "DMB")
	check("GET", list, "DMB", "", 200, "DMA")
	check("GET", path, "DMC", "", 404, "CONVERSATION_NOT_FOUND")
	check("POST", path, "DMC", question, 404, "CONVERSATION_NOT_FOUND")
	check("POST", item+"/purchase", "DMB", "", 201, "purchased")
	check("POST", item+"/messages", "DMC", question, 409, "ITEM_SOLD_OUT")
	check("POST", item+"/messages", "DMB", question, 201, id)
	check("POST", path, "DMA", `{"body":"はい"}`, 201, "はい")
	var page struct {
		Messages []message
		Next     string `json:"next_before"`
	}
	raw := check("GET", path+"?limit=2", "DMB", "", 200, "はい")
	if err = json.Unmarshal([]byte(raw), &page); err != nil || page.Next == "" || len(page.Messages) != 2 || page.Messages[0].ID >= page.Messages[1].ID {
		t.Fatal(raw)
	}
	boundary := page.Messages[0].ID
	check("POST", path, "DMA", question, 201, id)
	raw = check("GET", path+"?limit=2&before="+page.Next, "DMA", "", 200, `"next_before":null`)
	if err = json.Unmarshal([]byte(raw), &page); err != nil || len(page.Messages) != 2 || page.Messages[1].ID >= boundary {
		t.Fatal(raw)
	}
	check("GET", path+"?before=bad", "DMA", "", 400, "INVALID_INPUT")
	check("GET", path+"?offset=1", "DMB", "", 400, "INVALID_INPUT")
}
