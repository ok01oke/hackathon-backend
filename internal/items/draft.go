package items

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ok01oke/hackathon-backend/internal/gemini"
	"google.golang.org/api/googleapi"
)

func (api API) descriptionDraft(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if _, ok := api.viewer(ctx, w, r, true); !ok {
		return
	}
	api.generateDraft(ctx, w, r)
}

func (api API) generateDraft(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	var notes gemini.ProductNotes
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, int64(base64.StdEncoding.EncodedLen(1<<20)+16384)))
	dec.DisallowUnknownFields()
	if dec.Decode(&notes) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "INVALID_INPUT", "商品名と特徴メモを確認してください")
		return
	}
	notes.Title = strings.TrimSpace(notes.Title)
	notes.Details = strings.TrimSpace(notes.Details)
	fields := map[string]string{}
	if (notes.Title == "" && notes.Image == "") || utf8.RuneCountInString(notes.Title) > 100 {
		fields["title"] = "商品名は1〜100文字で入力してください"
	}
	if (notes.Image == "" && notes.Details == "") || utf8.RuneCountInString(notes.Details) > 1000 {
		fields["details"] = "特徴メモは1〜1,000文字で入力してください"
	}
	if notes.Image != "" && !validDraftImage(notes.Image) {
		fields["image"] = "写真を読み込めませんでした。別の写真を選んでください"
	}
	if len(fields) > 0 {
		write(w, 400, map[string]any{"error": map[string]any{"code": "INVALID_INPUT", "message": "入力内容を確認してください", "field_errors": fields}})
		return
	}
	draft, err := api.GenerateDraft(ctx, notes)
	if err != nil {
		var upstream *googleapi.Error
		if errors.As(err, &upstream) {
			log.Printf("Gemini draft failed: HTTP %d", upstream.Code)
		} else {
			log.Printf("Gemini draft failed: %T", err)
		}
		fail(w, 503, "AI_DRAFT_UNAVAILABLE", "下書きを生成できませんでした。再試行するか、説明を手入力してください")
		return
	}
	draft.Title = strings.TrimSpace(draft.Title)
	draft.Description = strings.TrimSpace(draft.Description)
	if draft.Title == "" || utf8.RuneCountInString(draft.Title) > 100 || draft.Description == "" || utf8.RuneCountInString(draft.Description) > 2000 {
		fail(w, 422, "DESCRIPTION_DRAFT_UNAVAILABLE", "特徴メモを補足するか、説明を手入力してください")
		return
	}
	write(w, 200, draft)
}

func validDraftImage(encoded string) bool {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) > 1<<20 {
		return false
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width > 1024 || config.Height > 1024 {
		return false
	}
	_, err = jpeg.Decode(bytes.NewReader(data))
	return err == nil
}
