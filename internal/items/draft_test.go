package items

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ok01oke/hackathon-backend/internal/gemini"
)

func TestDraftRequiresLogin(t *testing.T) {
	mux := http.NewServeMux()
	API{}.Register(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/items/description-draft", nil))
	if w.Code != 401 {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestGenerateDraft(t *testing.T) {
	const valid = `{"title":" パーカー ","details":" ピンク "}`
	for _, tc := range []struct {
		name, input, draft string
		err                error
		status             int
		code               string
	}{
		{"success", valid, " ピンクのパーカーです。 ", nil, 200, ""},
		{"invalid", `{"title":" ","details":"ピンク"}`, "", nil, 400, "INVALID_INPUT"},
		{"extra JSON", valid + valid, "", nil, 400, "INVALID_INPUT"},
		{"empty generation", valid, " ", nil, 422, "DESCRIPTION_DRAFT_UNAVAILABLE"},
		{"oversize generation", valid, strings.Repeat("あ", 2001), nil, 422, "DESCRIPTION_DRAFT_UNAVAILABLE"},
		{"upstream error", valid, "", errors.New("offline"), 503, "AI_DRAFT_UNAVAILABLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := API{GenerateDraft: func(_ context.Context, notes gemini.ProductNotes) (gemini.Draft, error) {
				if tc.status == 400 || notes.Title != "パーカー" || notes.Details != "ピンク" {
					t.Fatalf("unexpected notes: %+v", notes)
				}
				return gemini.Draft{Title: "ネイビーのパーカー", Description: tc.draft}, tc.err
			}}
			r := httptest.NewRequest("POST", "/items/description-draft", strings.NewReader(tc.input))
			w := httptest.NewRecorder()
			api.generateDraft(r.Context(), w, r)
			var response struct {
				Title       string
				Description string
				Error       struct{ Code string }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || response.Error.Code != tc.code || (tc.status == 200 && (response.Description != "ピンクのパーカーです。" || response.Title != "ネイビーのパーカー")) {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}

func TestDraftFromPhotoAlone(t *testing.T) {
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(photo.Bytes())
	api := API{GenerateDraft: func(_ context.Context, notes gemini.ProductNotes) (gemini.Draft, error) {
		if notes.Image != encoded || notes.Details != "" {
			t.Fatal("unexpected generation input")
		}
		return gemini.Draft{Title: "グレーの商品", Description: "グレーの商品です。"}, nil
	}}
	for _, tc := range []struct {
		photo  string
		status int
	}{{encoded, 200}, {"", 400}, {"dGV4dA==", 400}} {
		body, _ := json.Marshal(gemini.ProductNotes{Image: tc.photo})
		r := httptest.NewRequest("POST", "/items/description-draft", bytes.NewReader(body))
		w := httptest.NewRecorder()
		api.generateDraft(r.Context(), w, r)
		if w.Code != tc.status {
			t.Fatalf("status=%d expected=%d", w.Code, tc.status)
		}
	}
}
