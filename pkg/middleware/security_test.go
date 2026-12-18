package middleware

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/johnzastrow/actalog/pkg/auth"
)

func TestOptionalAuthAndCurrentUserState(t *testing.T) {
	token, err := auth.GenerateToken(7, "user@example.com", "admin", testSecret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		header     string
		role       string
		active     bool
		lookupErr  error
		wantStatus int
		wantBody   string
	}{
		{name: "anonymous", wantStatus: 200, wantBody: "anonymous"},
		{name: "invalid token", header: "Bearer nonsense", wantStatus: 401},
		{name: "role comes from the database", header: "Bearer " + token, role: "user", active: true, wantStatus: 200, wantBody: "user"},
		{name: "disabled or deleted", header: "Bearer " + token, role: "admin", wantStatus: 401},
		{name: "lookup failure is refused", header: "Bearer " + token, active: true, lookupErr: errors.New("db down"), wantStatus: 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookup := func(int64) (string, bool, error) { return tt.role, tt.active, tt.lookupErr }
			final := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				role, ok := GetUserRole(r.Context())
				if !ok {
					role = "anonymous"
				}
				_, _ = io.WriteString(w, role)
			})
			req := httptest.NewRequest("GET", "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			OptionalAuth(testSecret)(CurrentUserState(lookup)(final)).ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Errorf("role = %q, want %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestBodyLimit(t *testing.T) {
	handler := BodyLimit(BodyLimits{Default: 10, Multipart: 20, Paths: map[string]int64{"/big": 30}})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.ReadAll(r.Body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
			}
		}))
	tests := []struct {
		name, path, contentType string
		size                    int
		hideLength              bool
		want                    int
	}{
		{"within default", "/", "application/json", 10, false, 200},
		{"over default", "/", "application/json", 11, false, 413},
		{"over default without a length", "/", "application/json", 11, true, 400},
		{"multipart", "/", "multipart/form-data; boundary=x", 20, false, 200},
		{"over multipart", "/", "multipart/form-data; boundary=x", 21, false, 413},
		{"path limit", "/big", "multipart/form-data; boundary=x", 30, false, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", tt.path, strings.NewReader(strings.Repeat("a", tt.size)))
			req.Header.Set("Content-Type", tt.contentType)
			if tt.hideLength {
				req.ContentLength = -1
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestDescribeBody(t *testing.T) {
	got := describeBody([]byte(`{"email":"a@example.com","current_password":"one","refresh_token":"two"}`))
	if strings.Contains(got, "one") || strings.Contains(got, "two") || !strings.Contains(got, "a@example.com") {
		t.Errorf("describeBody() = %s", got)
	}
	if got := describeBody([]byte(strings.Repeat("x", maxLoggedBody+1))); len(got) > 100 {
		t.Errorf("oversized body was logged (%d characters)", len(got))
	}
}
