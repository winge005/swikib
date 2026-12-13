package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuth(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	tests := []struct {
		name       string
		method     string
		path       string
		authToken  string
		authorized string
		want       int
	}{
		{name: "read without token", method: http.MethodGet, path: "/swiki/pages/1", authToken: "secret", want: http.StatusNoContent},
		{name: "search without token", method: http.MethodPost, path: "/swiki/search", authToken: "secret", want: http.StatusNoContent},
		{name: "preview without token", method: http.MethodPost, path: "/swiki/page/preview", authToken: "secret", want: http.StatusNoContent},
		{name: "mutation without token", method: http.MethodPost, path: "/swiki/pages", authToken: "secret", want: http.StatusUnauthorized},
		{name: "mutation with token", method: http.MethodPost, path: "/swiki/pages", authToken: "secret", authorized: "Bearer secret", want: http.StatusNoContent},
		{name: "delete with token", method: http.MethodDelete, path: "/swiki/pages/1", authToken: "secret", authorized: "Bearer secret", want: http.StatusNoContent},
		{name: "wrong token", method: http.MethodDelete, path: "/swiki/pages/1", authToken: "secret", authorized: "Bearer wrong", want: http.StatusUnauthorized},
		{name: "auth not configured", method: http.MethodPost, path: "/swiki/pages", want: http.StatusNoContent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.authorized != "" {
				req.Header.Set("Authorization", tt.authorized)
			}
			rec := httptest.NewRecorder()

			New(Config{AuthToken: tt.authToken}, next).ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestCORS(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := New(Config{
		AuthToken:      "secret",
		AllowedOrigins: []string{"https://wiki.example"},
	}, next)

	t.Run("allowed origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/swiki/pages", nil)
		req.Header.Set("Origin", "https://wiki.example")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://wiki.example" {
			t.Fatalf("Access-Control-Allow-Origin = %q", got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
			t.Fatalf("credentials header should be unset, got %q", got)
		}
	})

	t.Run("disallowed origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/swiki/pages", nil)
		req.Header.Set("Origin", "https://evil.example")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
		}
	})

	t.Run("preflight allowed origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/swiki/pages", nil)
		req.Header.Set("Origin", "https://wiki.example")
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
		}
	})

	t.Run("preflight disallowed origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/swiki/pages", nil)
		req.Header.Set("Origin", "https://evil.example")
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
		}
	})
}

func TestSecurityHeaders(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := New(Config{AuthToken: "secret"}, next)

	assertHeaders := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") {
			t.Fatalf("Content-Security-Policy = %q", got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("X-Content-Type-Options = %q", got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("X-Frame-Options = %q", got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got == "" {
			t.Fatal("Referrer-Policy is empty")
		}
		if got := rec.Header().Get("Permissions-Policy"); got == "" {
			t.Fatal("Permissions-Policy is empty")
		}
		if got := rec.Header().Get("Cross-Origin-Opener-Policy"); got != "same-origin" {
			t.Fatalf("Cross-Origin-Opener-Policy = %q", got)
		}
	}

	t.Run("successful response", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/swiki/pages/1", nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		assertHeaders(t, rec)
	})

	t.Run("error response", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/swiki/pages", nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
		assertHeaders(t, rec)
	})

	t.Run("hsts only over https", func(t *testing.T) {
		plain := httptest.NewRequest(http.MethodGet, "/", nil)
		plainRec := httptest.NewRecorder()
		handler.ServeHTTP(plainRec, plain)

		if got := plainRec.Header().Get("Strict-Transport-Security"); got != "" {
			t.Fatalf("Strict-Transport-Security = %q, want empty over http", got)
		}

		secure := httptest.NewRequest(http.MethodGet, "/", nil)
		secure.TLS = &tls.ConnectionState{}
		secureRec := httptest.NewRecorder()
		handler.ServeHTTP(secureRec, secure)

		if got := secureRec.Header().Get("Strict-Transport-Security"); got == "" {
			t.Fatal("Strict-Transport-Security missing over https")
		}
	})
}
