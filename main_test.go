package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProfilePreflight(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://hackathon-frontend-seven-beta.vercel.app")
	h := withCORS(http.NotFoundHandler())
	for _, allowed := range []bool{true, false} {
		origin := "https://hackathon-frontend-seven-beta.vercel.app"
		if !allowed {
			origin = "https://other.example"
		}
		r := httptest.NewRequest("OPTIONS", "/me/profile", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("Access-Control-Request-Method", "POST")
		r.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if allowed {
			if w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != origin || w.Header().Get("Access-Control-Allow-Headers") != "Authorization, Content-Type" || w.Header().Get("Access-Control-Allow-Methods") != "GET, POST, OPTIONS" {
				t.Fatal(w)
			}
		} else if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal(w)
		}
	}
}
