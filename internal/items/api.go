package items

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/ok01oke/hackathon-backend/internal/gemini"
)

type API struct {
	GenerateDraft func(context.Context, gemini.ProductNotes) (gemini.Draft, error)
	DB            *sql.DB
	VerifyUID     func(context.Context, string) (string, error)
}

type item struct {
	ID      uint64    `json:"id,string"`
	Title   string    `json:"title"`
	Price   uint32    `json:"price_yen"`
	Image   *string   `json:"image_url"`
	Status  string    `json:"viewer_status"`
	Created time.Time `json:"created_at"`
}

type seller struct {
	ID   uint64 `json:"id,string"`
	Name string `json:"display_name"`
}

type detail struct {
	item
	Description string `json:"description"`
	Seller      seller `json:"seller"`
}

const selection = `SELECT i.id,i.title,i.price_yen,i.image_url,
 CASE WHEN p.id IS NULL THEN 'available' WHEN p.buyer_id=? THEN 'purchased' ELSE 'sold_out' END,
 i.created_at,i.description,u.id,u.display_name
 FROM items i JOIN users u ON u.id=i.seller_id LEFT JOIN purchases p ON p.item_id=i.id `

func scan(row interface{ Scan(...any) error }) (detail, error) {
	var d detail
	err := row.Scan(&d.ID, &d.Title, &d.Price, &d.Image, &d.Status, &d.Created, &d.Description, &d.Seller.ID, &d.Seller.Name)
	return d, err
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}
func fail(w http.ResponseWriter, status int, code, msg string) {
	write(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}
func internal(w http.ResponseWriter, err error) {
	log.Printf("item operation failed: %T", err)
	fail(w, 500, "INTERNAL_ERROR", "商品情報を処理できませんでした")
}
func (api API) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /items/description-draft", api.descriptionDraft)
	mux.HandleFunc("GET /conversations", api.directMessages(api.conversations))
	mux.HandleFunc("POST /items/{item_id}/messages", api.directMessages(api.sendMessage))
	mux.HandleFunc("GET /conversations/{conversation_id}/messages", api.directMessages(api.history))
	mux.HandleFunc("POST /conversations/{conversation_id}/messages", api.directMessages(api.sendMessage))
	mux.HandleFunc("GET /items", api.serve)
	mux.HandleFunc("POST /items", api.serve)
	mux.HandleFunc("GET /items/{item_id}", api.serve)
	mux.HandleFunc("POST /items/{item_id}/purchase", api.serve)
}
func (api API) viewer(ctx context.Context, w http.ResponseWriter, r *http.Request, required bool) (uint64, bool) {
	var viewer uint64
	if r.Header.Values("Authorization") != nil || required {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			fail(w, 401, "UNAUTHENTICATED", "ログインしてください")
			return 0, false
		}
		if api.VerifyUID == nil {
			fail(w, 503, "AUTH_UNAVAILABLE", "認証を利用できません")
			return 0, false
		}
		uid, err := api.VerifyUID(ctx, parts[1])
		if err != nil {
			fail(w, 401, "UNAUTHENTICATED", "ログインしてください")
			return 0, false
		}
		err = api.DB.QueryRowContext(ctx, "SELECT id FROM users WHERE firebase_uid=?", uid).Scan(&viewer)
		if errors.Is(err, sql.ErrNoRows) && !required {
			err = nil // A signed-in visitor may browse before creating a profile.
		}
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 409, "PROFILE_REQUIRED", "プロフィールを登録してください")
			return 0, false
		}
		if err != nil {
			internal(w, err)
			return 0, false
		}
	}
	return viewer, true
}

func (api API) serve(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	viewer, ok := api.viewer(ctx, w, r, r.Method == http.MethodPost)
	if !ok {
		return
	}
	if raw := r.PathValue("item_id"); raw != "" {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			fail(w, 400, "INVALID_INPUT", "商品IDを確認してください")
			return
		}
		if r.Method == "POST" {
			api.purchase(ctx, w, r, viewer, id)
			return
		}
		d, err := scan(api.DB.QueryRowContext(ctx, selection+"WHERE i.id=?", viewer, id))
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 404, "ITEM_NOT_FOUND", "商品が見つかりません")
			return
		}
		if err != nil {
			internal(w, err)
			return
		}
		write(w, 200, map[string]any{"item": d})
		return
	}
	if r.Method == "POST" {
		api.create(ctx, w, r, viewer)
		return
	}
	api.list(ctx, w, r, viewer)
}

func (api API) create(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer uint64) {
	var in createInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "INVALID_INPUT", "出品内容を確認してください")
		return
	}
	if fields := in.normalizeAndValidate(); len(fields) > 0 {
		write(w, 400, map[string]any{"error": map[string]any{"code": "INVALID_INPUT", "message": "入力内容を確認してください", "field_errors": fields}})
		return
	}
	_, err := api.DB.ExecContext(ctx, `INSERT INTO items (seller_id,client_request_id,title,description,price_yen,image_url,created_at) VALUES (?,?,?,?,?,?,?)`, viewer, in.RequestID, in.Title, in.Description, in.PriceYen, in.ImageURL, time.Now().UTC())
	status := 201
	if err != nil {
		var sqlErr *mysql.MySQLError
		if !errors.As(err, &sqlErr) || sqlErr.Number != 1062 {
			internal(w, err)
			return
		}
		status = 200
	}
	d, err := scan(api.DB.QueryRowContext(ctx, selection+"WHERE i.seller_id=? AND i.client_request_id=?", viewer, viewer, in.RequestID))
	if err != nil {
		internal(w, err)
		return
	}
	if d.Title != in.Title || d.Description != in.Description || d.Price != in.PriceYen || !sameImage(d.Image, in.ImageURL) {
		fail(w, 409, "ITEM_REQUEST_CONFLICT", "同じ送信IDで別の出品内容が登録されています")
		return
	}
	write(w, status, map[string]any{"item": d.item})
}
func sameImage(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (api API) list(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer uint64) {
	q := r.URL.Query()
	num := func(key string, def int64, min int64, max int64) (int64, bool) {
		if !q.Has(key) {
			return def, true
		}
		v, err := strconv.ParseInt(q.Get(key), 10, 64)
		return v, err == nil && v >= min && v <= max
	}
	limit, lOK := num("limit", 20, 1, 50)
	offset, oOK := num("offset", 0, 0, 1<<53-1)
	maxPrice, pOK := num("max_price_yen", 0, 1, 1<<32-1)
	available := q.Get("available_only")
	term := q.Get("q")
	if !lOK || !oOK || !pOK || utf8.RuneCountInString(term) > 100 || (q.Has("available_only") && available != "true" && available != "false") {
		fail(w, 400, "INVALID_INPUT", "検索条件を確認してください")
		return
	}
	query := selection + "WHERE 1=1"
	args := []any{viewer}
	if term != "" {
		query += " AND (LOCATE(?,i.title)>0 OR LOCATE(?,i.description)>0)"
		args = append(args, term, term)
	}
	if maxPrice > 0 {
		query += " AND i.price_yen<=?"
		args = append(args, maxPrice)
	}
	if available == "true" {
		query += " AND p.id IS NULL"
	}
	query += " ORDER BY i.created_at DESC,i.id DESC LIMIT ? OFFSET ?"
	rows, err := api.DB.QueryContext(ctx, query, append(args, limit+1, offset)...)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	result := []item{}
	var next *int64
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			internal(w, err)
			return
		}
		if int64(len(result)) == limit {
			n := offset + limit
			next = &n
			break
		}
		result = append(result, d.item)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	write(w, 200, map[string]any{"items": result, "next_offset": next})
}
