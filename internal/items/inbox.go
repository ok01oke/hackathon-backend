package items

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type conversation struct {
	ID   uint64 `json:"id,string"`
	Item struct {
		ID    uint64 `json:"id,string"`
		Title string `json:"title"`
	} `json:"item"`
	Counterpart seller `json:"counterpart"`
	Latest      struct {
		ID      uint64    `json:"id,string"`
		Body    string    `json:"body"`
		Created time.Time `json:"created_at"`
	} `json:"latest_message"`
}

func pageNumber(q url.Values, key string, def, min, max int) (int, bool) {
	if !q.Has(key) {
		return def, true
	}
	v, err := strconv.Atoi(q.Get(key))
	return v, err == nil && v >= min && v <= max
}
func (api API) conversations(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer uint64) {
	q := r.URL.Query()
	limit, lOK := pageNumber(q, "limit", 20, 1, 50)
	offset, oOK := pageNumber(q, "offset", 0, 0, 1<<53-1)
	if !lOK || !oOK {
		fail(w, 400, "INVALID_INPUT", "ページ指定を確認してください")
		return
	}
	query := `SELECT c.id,i.id,i.title,u.id,u.display_name,m.id,m.body,m.created_at
 FROM conversations c JOIN items i ON i.id=c.item_id
 JOIN users u ON u.id=IF(c.buyer_id=?,i.seller_id,c.buyer_id)
 JOIN messages m ON m.id=(SELECT last_msg.id FROM messages last_msg WHERE last_msg.conversation_id=c.id
 ORDER BY last_msg.created_at DESC,last_msg.id DESC LIMIT 1)
 WHERE (c.buyer_id=? OR i.seller_id=?)`
	args := []any{viewer, viewer, viewer}
	if q.Has("item_id") {
		id, ok := positiveID(q.Get("item_id"))
		if !ok {
			fail(w, 400, "INVALID_INPUT", "商品IDを確認してください")
			return
		}
		query += " AND i.id=?"
		args = append(args, id)
	}
	rows, err := api.DB.QueryContext(ctx, query+" ORDER BY m.created_at DESC,m.id DESC LIMIT ? OFFSET ?", append(args, limit+1, offset)...)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	result := []conversation{}
	var next *int
	for rows.Next() {
		if len(result) == limit {
			n := offset + limit
			next = &n
			break
		}
		var c conversation
		err = rows.Scan(&c.ID, &c.Item.ID, &c.Item.Title, &c.Counterpart.ID, &c.Counterpart.Name, &c.Latest.ID, &c.Latest.Body, &c.Latest.Created)
		if err != nil {
			internal(w, err)
			return
		}
		result = append(result, c)
	}
	if err = rows.Err(); err != nil {
		internal(w, err)
		return
	}
	write(w, 200, map[string]any{"conversations": result, "next_offset": next})
}

func pageCursor(id uint64, msg message) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d/%d/%d", id, msg.Created.Unix(), msg.ID)))
}
func parseCursor(value string, conversationID uint64) (time.Time, uint64, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	parts := strings.Split(string(raw), "/")
	if err != nil || len(parts) != 3 || parts[0] != strconv.FormatUint(conversationID, 10) {
		return time.Time{}, 0, false
	}
	seconds, err := strconv.ParseInt(parts[1], 10, 64)
	id, ok := positiveID(parts[2])
	t := time.Unix(seconds, 0).UTC()
	return t, id, ok && err == nil && t.Year() >= 1000 && t.Year() <= 9999
}

func (api API) history(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer uint64) {
	q := r.URL.Query()
	id, idOK := positiveID(r.PathValue("conversation_id"))
	limit, lOK := pageNumber(q, "limit", 20, 1, 50)
	if !idOK || !lOK || q.Has("offset") {
		fail(w, 400, "INVALID_INPUT", "会話IDとページ指定を確認してください")
		return
	}
	var authorized uint64
	if !checkConversation(w, api.DB.QueryRowContext(ctx, participantSQL, id, viewer, viewer).Scan(&authorized)) {
		return
	}
	query := "SELECT id,sender_id,body,created_at FROM messages WHERE conversation_id=?"
	args := []any{id}
	if q.Has("before") {
		t, bound, ok := parseCursor(q.Get("before"), id)
		if !ok {
			fail(w, 400, "INVALID_INPUT", "履歴のページ指定が不正です")
			return
		}
		query += " AND (created_at < ? OR (created_at=? AND id<?))"
		args = append(args, t, t, bound)
	}
	rows, err := api.DB.QueryContext(ctx, query+" ORDER BY created_at DESC,id DESC LIMIT ?", append(args, limit+1)...)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	result := []message{}
	var next *string
	for rows.Next() {
		if len(result) == limit {
			c := pageCursor(id, result[len(result)-1])
			next = &c
			break
		}
		var msg message
		if err := rows.Scan(&msg.ID, &msg.Sender, &msg.Body, &msg.Created); err != nil {
			internal(w, err)
			return
		}
		result = append(result, msg)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	slices.Reverse(result)
	write(w, 200, map[string]any{"conversation_id": strconv.FormatUint(id, 10), "messages": result, "next_before": next})
}
