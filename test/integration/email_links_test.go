package integration

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/johnzastrow/actalog/internal/domain"
	"github.com/johnzastrow/actalog/internal/handler"
	"github.com/johnzastrow/actalog/internal/repository"
	"github.com/johnzastrow/actalog/internal/service"
	"github.com/johnzastrow/actalog/pkg/logger"
)

// linkMailer hands the links that would be emailed to the test
type linkMailer struct{ links chan string }

func (m linkMailer) SendPasswordResetEmail(_, url string) error { m.links <- url; return nil }
func (m linkMailer) SendVerificationEmail(_, url string) error  { m.links <- url; return nil }
func (m linkMailer) SendHTMLEmail(_, _, _ string) error         { return nil }
func (m linkMailer) SendWelcomeEmail(_, _, _ string) error      { return nil }

// TestEmailedLinks follows password-reset and email-verification links through the
// HTTP API and the real database. Both used to fail because nothing stored the tokens.
func TestEmailedLinks(t *testing.T) {
	db, err := repository.InitDatabase(*testDBDriver, *testDSN, nil)
	if err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if *testDBDriver == "sqlite3" {
		// Every connection to an in-memory SQLite database gets an empty one of its
		// own, and this test uses the database from several goroutines.
		db.SetMaxOpenConns(1)
	}

	mailer := linkMailer{links: make(chan string, 10)}
	users := repository.NewSQLiteUserRepository(db)
	tokens := repository.NewAccountTokenRepository(db)
	svc := service.NewUserService(users, repository.NewSQLiteRefreshTokenRepository(db), nil, nil,
		"test-secret-key", time.Hour, time.Hour, true, mailer, "https://app.test", true, 5, time.Minute)
	svc.SetAccountTokenRepository(tokens)
	log, err := logger.New(logger.Config{Level: "error"})
	if err != nil {
		t.Fatal(err)
	}
	h := handler.NewAuthHandler(svc, log)
	router := chi.NewRouter()
	router.Post("/register", h.Register)
	router.Post("/login", h.Login)
	router.Post("/forgot", h.ForgotPassword)
	router.Post("/reset", h.ResetPassword)
	router.Post("/verify", h.VerifyEmail)
	router.Post("/resend", h.ResendVerification)

	post := func(path string, want int, body map[string]string) string {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload)))
		if w.Code != want {
			t.Fatalf("POST %s = %d, want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	nextToken := func(prefix string) string {
		t.Helper()
		select {
		case link := <-mailer.links:
			token, ok := strings.CutPrefix(link, prefix)
			if !ok {
				t.Fatalf("link %q does not start with %q", link, prefix)
			}
			return token
		case <-time.After(10 * time.Second):
			t.Fatal("no email was sent")
			return ""
		}
	}
	const resetLink, verifyLink = "https://app.test/reset-password#token=", "https://app.test/verify-email#token="

	email := fmt.Sprintf("links-%d@example.com", time.Now().UnixNano())
	post("/register", http.StatusCreated, map[string]string{"name": "Link User", "email": email, "password": "FirstPassword123"})

	// Verification
	token := nextToken(verifyLink)
	post("/reset", http.StatusBadRequest, map[string]string{"token": token, "new_password": "SecondPassword123"})
	post("/verify", http.StatusOK, map[string]string{"token": token})
	post("/verify", http.StatusBadRequest, map[string]string{"token": token})
	user, err := users.GetByEmail(email)
	if err != nil || user == nil || !user.EmailVerified {
		t.Fatalf("user is not verified: %+v, %v", user, err)
	}

	// Asking for links gives the same answer for every address
	if a, b := post("/forgot", http.StatusOK, map[string]string{"email": email}),
		post("/forgot", http.StatusOK, map[string]string{"email": "nobody@example.com"}); a != b {
		t.Errorf("forgot-password reveals whether an account exists: %q / %q", a, b)
	}
	if a, b := post("/resend", http.StatusOK, map[string]string{"email": email}),
		post("/resend", http.StatusOK, map[string]string{"email": "nobody@example.com"}); a != b {
		t.Errorf("resend-verification reveals whether an account exists: %q / %q", a, b)
	}

	// Reset
	token = nextToken(resetLink)
	if body := post("/reset", http.StatusBadRequest, map[string]string{"token": token, "new_password": "short"}); !strings.Contains(body, "password") {
		t.Errorf("no reason given for refusing a weak password: %s", body)
	}
	post("/reset", http.StatusOK, map[string]string{"token": token, "new_password": "SecondPassword123"})
	post("/reset", http.StatusBadRequest, map[string]string{"token": token, "new_password": "ThirdPassword123"})
	post("/login", http.StatusUnauthorized, map[string]string{"email": email, "password": "FirstPassword123"})
	post("/login", http.StatusOK, map[string]string{"email": email, "password": "SecondPassword123"})

	// The expiry time survives storage, whatever the server's time zone
	far := time.FixedZone("far", 11*3600)
	now := time.Now().Truncate(time.Second)
	store := func(hash string) {
		t.Helper()
		if err := tokens.Replace(&domain.AccountToken{UserID: user.ID, Purpose: domain.TokenPurposePasswordReset, TokenHash: hash,
			Email: email, ExpiresAt: now.Add(time.Hour).In(far), CreatedAt: now.In(far)}); err != nil {
			t.Fatalf("Replace: %v", err)
		}
	}
	store(email + "-1")
	store(email + "-2")
	if old, err := tokens.GetByHash(domain.TokenPurposePasswordReset, email+"-1"); err != nil || old != nil {
		t.Errorf("an earlier token still works: %+v, %v", old, err)
	}
	stored, err := tokens.GetByUser(user.ID, domain.TokenPurposePasswordReset)
	if err != nil || stored == nil || !stored.ExpiresAt.Equal(now.Add(time.Hour)) || !stored.CreatedAt.Equal(now) {
		t.Fatalf("stored token = %+v, %v; want expiry %v", stored, err, now.Add(time.Hour))
	}

	// Of many simultaneous uses, exactly one wins
	var wg sync.WaitGroup
	wins := make(chan bool, 8)
	for i := 0; i < cap(wins); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			won, err := tokens.Consume(stored.ID)
			if err != nil {
				t.Errorf("Consume: %v", err)
			}
			wins <- won
		}()
	}
	wg.Wait()
	close(wins)
	count := 0
	for won := range wins {
		if won {
			count++
		}
	}
	if count != 1 {
		t.Errorf("the token was used %d times, want 1", count)
	}

	// A link is useless once its account is gone
	leftover := email + "-leftover"
	sum := sha256.Sum256([]byte(leftover))
	store(hex.EncodeToString(sum[:]))
	if err := users.Delete(user.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	post("/reset", http.StatusBadRequest, map[string]string{"token": leftover, "new_password": "FourthPassword123"})
}
