package items

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"time"
)

type receipt struct {
	ID     uint64    `json:"id,string"`
	ItemID uint64    `json:"item_id,string"`
	Price  uint32    `json:"price_yen"`
	At     time.Time `json:"purchased_at"`
}

func (api API) purchase(ctx context.Context, w http.ResponseWriter, r *http.Request, buyer, id uint64) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 1))
	if err != nil || len(data) != 0 {
		fail(w, 400, "INVALID_INPUT", "購入時の本文は不要です")
		return
	}
	tx, err := api.DB.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var owner uint64
	out := receipt{ItemID: id}
	err = tx.QueryRowContext(ctx, "SELECT seller_id,price_yen FROM items WHERE id=? FOR UPDATE", id).Scan(&owner, &out.Price)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "ITEM_NOT_FOUND", "商品が見つかりません")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if owner == buyer {
		fail(w, 403, "OWN_ITEM", "自分の商品は購入できません")
		return
	}
	var previous uint64
	status := 200
	err = tx.QueryRowContext(ctx, "SELECT id,buyer_id,price_yen,purchased_at FROM purchases WHERE item_id=? FOR UPDATE", id).Scan(&out.ID, &previous, &out.Price, &out.At)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		out.At = time.Now().UTC().Truncate(time.Second)
		res, err := tx.ExecContext(ctx, "INSERT INTO purchases (item_id,buyer_id,price_yen,purchased_at) VALUES (?,?,?,?)", id, buyer, out.Price, out.At)
		if err != nil {
			internal(w, err)
			return
		}
		inserted, err := res.LastInsertId()
		if err != nil {
			internal(w, err)
			return
		}
		out.ID = uint64(inserted)
		status = 201
	case err != nil:
		internal(w, err)
		return
	case previous != buyer:
		fail(w, 409, "ITEM_SOLD_OUT", "売り切れました")
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	write(w, status, map[string]any{"purchase": out, "viewer_status": "purchased"})
}
