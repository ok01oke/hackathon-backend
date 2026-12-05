package items

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type message struct {
	ID      uint64    `json:"id,string"`
	Sender  uint64    `json:"sender_id,string"`
	Body    string    `json:"body"`
	Created time.Time `json:"created_at"`
}

func (api API) directMessages(handler func(context.Context, http.ResponseWriter, *http.Request, uint64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if viewer, ok := api.viewer(ctx, w, r, true); ok {
			handler(ctx, w, r, viewer)
		}
	}
}

func positiveID(s string) (uint64, bool) {
	id, err := strconv.ParseUint(s, 10, 64)
	return id, err == nil && id > 0
}

const participantSQL = `SELECT c.id FROM conversations c JOIN items i ON i.id=c.item_id WHERE c.id=? AND (c.buyer_id=? OR i.seller_id=?)`

func checkConversation(w http.ResponseWriter, err error) bool {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "CONVERSATION_NOT_FOUND", "会話が見つかりません")
		return false
	}
	if err != nil {
		internal(w, err)
		return false
	}
	return true
}

func (api API) sendMessage(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer uint64) {
	var input struct {
		Body string `json:"body"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "INVALID_INPUT", "本文を確認してください")
		return
	}
	body := strings.TrimSpace(input.Body)
	if body == "" || utf8.RuneCountInString(body) > 1000 {
		fail(w, 400, "INVALID_INPUT", "本文は1〜1,000文字で入力してください")
		return
	}
	tx, err := api.DB.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var conversation uint64
	if raw := r.PathValue("item_id"); raw != "" {
		itemID, ok := positiveID(raw)
		if !ok {
			fail(w, 400, "INVALID_INPUT", "商品IDを確認してください")
			return
		}
		conversation, ok = firstConversation(ctx, w, tx, itemID, viewer)
		if !ok {
			return
		}
	} else {
		id, ok := positiveID(r.PathValue("conversation_id"))
		if !ok {
			fail(w, 400, "INVALID_INPUT", "会話IDを確認してください")
			return
		}
		if !checkConversation(w, tx.QueryRowContext(ctx, participantSQL, id, viewer, viewer).Scan(&conversation)) {
			return
		}
	}
	msg := message{Sender: viewer, Body: body, Created: time.Now().UTC().Truncate(time.Second)}
	result, err := tx.ExecContext(ctx, "INSERT INTO messages (conversation_id,sender_id,body,created_at) VALUES (?,?,?,?)", conversation, viewer, msg.Body, msg.Created)
	if err != nil {
		internal(w, err)
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		internal(w, err)
		return
	}
	msg.ID = uint64(id)
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	write(w, 201, map[string]any{"conversation_id": strconv.FormatUint(conversation, 10), "message": msg})
}

func firstConversation(ctx context.Context, w http.ResponseWriter, tx *sql.Tx, itemID, viewer uint64) (uint64, bool) {
	// Purchase takes this same lock before recording the sale.
	var owner, conversation uint64
	err := tx.QueryRowContext(ctx, "SELECT seller_id FROM items WHERE id=? FOR UPDATE", itemID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "ITEM_NOT_FOUND", "商品が見つかりません")
		return 0, false
	}
	if err != nil {
		internal(w, err)
		return 0, false
	}
	if owner == viewer {
		fail(w, 403, "OWN_ITEM", "自分の商品には問い合わせできません")
		return 0, false
	}
	err = tx.QueryRowContext(ctx, "SELECT id FROM conversations WHERE item_id=? AND buyer_id=?", itemID, viewer).Scan(&conversation)
	if err == nil {
		return conversation, true
	}
	if !errors.Is(err, sql.ErrNoRows) {
		internal(w, err)
		return 0, false
	}
	var sold bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM purchases WHERE item_id=?)", itemID).Scan(&sold)
	if err != nil {
		internal(w, err)
		return 0, false
	}
	if sold {
		fail(w, 409, "ITEM_SOLD_OUT", "売り切れのため新規の問い合わせはできません")
		return 0, false
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO conversations (item_id,buyer_id,created_at) VALUES (?,?,UTC_TIMESTAMP())", itemID, viewer)
	if err != nil {
		internal(w, err)
		return 0, false
	}
	id, err := result.LastInsertId()
	if err != nil {
		internal(w, err)
		return 0, false
	}
	return uint64(id), true
}
