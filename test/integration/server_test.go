package integration

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/johnzastrow/actalog/configs"
	"github.com/johnzastrow/actalog/internal/domain"
	"github.com/johnzastrow/actalog/internal/repository"
	"github.com/johnzastrow/actalog/internal/server"
	"github.com/johnzastrow/actalog/pkg/auth"
	"github.com/johnzastrow/actalog/pkg/logger"
)

// testApp is the application exactly as production wires it
type testApp struct {
	t      *testing.T
	server *server.Server
	db     *sql.DB
	users  *repository.SQLiteUserRepository
	secret string
	prefix string // makes emails unique when tests share a database
}

// as is a signed-in account, or an anonymous visitor when token is empty
type as struct {
	id    int64
	token string
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	dsn := *testDSN
	if *testDBDriver == "sqlite3" {
		// A file, because each connection to ":memory:" opens a database of its own
		dsn = filepath.Join(t.TempDir(), "test.db")
	}
	t.Setenv("APP_URL", "https://app.test")
	t.Setenv("FRONTEND_DIR", filepath.Join(t.TempDir(), "none"))
	cfg, err := configs.Load()
	if err != nil {
		t.Fatalf("configs.Load: %v", err)
	}
	cfg.Database.Driver = *testDBDriver
	cfg.Email.Enabled = false
	cfg.Scheduler.Enabled = false
	cfg.Scheduler.DaysAhead = 14
	cfg.JWT.SecretKey = fmt.Sprintf("test-%d-0123456789-0123456789", time.Now().UnixNano())

	db, err := repository.InitDatabase(*testDBDriver, dsn, cfg.Database)
	if err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	log, err := logger.New(logger.Config{Level: "fatal"})
	if err != nil {
		t.Fatal(err)
	}
	return &testApp{
		t: t, db: db, secret: cfg.JWT.SecretKey, users: repository.NewSQLiteUserRepository(db),
		server: server.New(server.Options{Config: cfg, DB: db, Logger: log}),
		prefix: fmt.Sprintf("u%d", time.Now().UnixNano()),
	}
}

// user creates an account with the given role and signs it in
func (a *testApp) user(name, role string) as {
	a.t.Helper()
	u := &domain.User{Email: a.prefix + "-" + name + "@example.com", Name: name, Role: role,
		PasswordHash: "x", EmailVerified: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := a.users.Create(u); err != nil {
		a.t.Fatalf("create user %s: %v", name, err)
	}
	token, err := auth.GenerateToken(u.ID, u.Email, role, a.secret, time.Hour)
	if err != nil {
		a.t.Fatal(err)
	}
	return as{id: u.ID, token: token}
}

func (a *testApp) send(who as, method, path string, body any) *httptest.ResponseRecorder {
	a.t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		a.t.Fatal(err)
	}
	if body == nil {
		payload = nil
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(payload))
	if who.token != "" {
		r.Header.Set("Authorization", "Bearer "+who.token)
	}
	w := httptest.NewRecorder()
	a.server.Handler.ServeHTTP(w, r)
	return w
}

// call sends a request, requires the given status and returns the decoded reply
func (a *testApp) call(who as, method, path string, want int, body any) map[string]any {
	a.t.Helper()
	w := a.send(who, method, path, body)
	if w.Code != want {
		a.t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	reply := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		a.t.Fatalf("%s %s: reply is not a JSON object: %s", method, path, w.Body.String())
	}
	return reply
}

func (a *testApp) create(who as, path string, body any) int64 {
	a.t.Helper()
	return int64(a.call(who, http.MethodPost, path, http.StatusCreated, body)["id"].(float64))
}

// publicRoutes are the only API routes that work without signing in. A new route
// that is missing from this list must ask for a login, or TestRouteAccess fails.
var publicRoutes = map[string]bool{
	"GET /api/version": true, "GET /api/docs/*": true,
	"POST /api/auth/register": true, "POST /api/auth/login": true,
	"POST /api/auth/forgot-password": true, "POST /api/auth/reset-password": true,
	"POST /api/auth/verify-email": true, "POST /api/auth/resend-verification": true,
	"POST /api/auth/refresh": true, "POST /api/auth/revoke": true,
	"GET /api/movements": true, "GET /api/movements/search": true, "GET /api/movements/{id}": true,
	"GET /api/wods": true, "GET /api/wods/standard": true, "GET /api/wods/search": true, "GET /api/wods/{id}": true,
	"GET /api/templates": true, "GET /api/templates/{id}": true,
}

var routeParam = regexp.MustCompile(`\{[^}]+\}`)

// TestRouteAccess checks the access rule of every route the application serves.
// It only sends requests that must be refused, so it changes nothing.
func TestRouteAccess(t *testing.T) {
	app := newTestApp(t)
	member, coach := app.user("member", "user"), app.user("coach", "coach")
	seen, checked := map[string]bool{}, 0

	err := chi.Walk(app.server.Handler, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		route = strings.ReplaceAll(route, "/*/", "/")
		if len(route) > 1 {
			route = strings.TrimSuffix(route, "/")
		}
		if !strings.HasPrefix(route, "/api/") {
			return nil
		}
		name := method + " " + route
		if publicRoutes[name] {
			seen[name] = true
			return nil
		}
		checked++
		path := routeParam.ReplaceAllString(route, "1")
		expect := func(who as, role string, want int) {
			if got := app.send(who, method, path, nil).Code; got != want {
				t.Errorf("%s as %s = %d, want %d", name, role, got, want)
			}
		}
		expect(as{}, "visitor", http.StatusUnauthorized)
		expect(as{token: "not.a.token"}, "holder of an invalid token", http.StatusUnauthorized)
		switch {
		case strings.HasPrefix(route, "/api/admin/"):
			expect(member, "member", http.StatusForbidden)
			expect(coach, "coach", http.StatusForbidden)
		case strings.HasPrefix(route, "/api/coaches/"):
			expect(member, "member", http.StatusForbidden)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range publicRoutes {
		if !seen[name] {
			t.Errorf("public route %s no longer exists; remove it from the list", name)
		}
	}
	if checked < 150 {
		t.Errorf("only %d routes were checked; is the walk still complete?", checked)
	}
}

// TestRoleChangesApplyAtOnce: the role comes from the account, not from the token
func TestRoleChangesApplyAtOnce(t *testing.T) {
	app := newTestApp(t)
	admin := app.user("admin", "admin")
	app.call(admin, http.MethodGet, "/api/admin/organizations", http.StatusOK, nil)

	user, err := app.users.GetByID(admin.id)
	if err != nil {
		t.Fatal(err)
	}
	user.Role = "user"
	if err := app.users.Update(user); err != nil {
		t.Fatal(err)
	}
	app.call(admin, http.MethodGet, "/api/admin/organizations", http.StatusForbidden, nil)

	if err := app.users.DisableAccount(admin.id, admin.id, "test"); err != nil {
		t.Fatal(err)
	}
	if code := app.send(admin, http.MethodGet, "/api/users/profile", nil).Code; code != http.StatusUnauthorized && code != http.StatusForbidden {
		t.Errorf("disabled account still gets its profile: %d", code)
	}
}

// TestDegradedModeRefusesAdminWrites: after a failed protected-user check the
// server may run, but must say so and refuse admin changes
func TestDegradedModeRefusesAdminWrites(t *testing.T) {
	app := newTestApp(t)
	admin := app.user("admin", "admin")
	cfg, err := configs.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver, cfg.JWT.SecretKey, cfg.Scheduler.Enabled, cfg.Email.Enabled = *testDBDriver, app.secret, false, false
	log, err := logger.New(logger.Config{Level: "fatal"})
	if err != nil {
		t.Fatal(err)
	}
	app.call(admin, http.MethodGet, "/health", http.StatusOK, nil)
	app.server = server.New(server.Options{Config: cfg, DB: app.db, Logger: log, DegradedCause: fmt.Errorf("triggers missing")})
	app.call(admin, http.MethodGet, "/health", http.StatusServiceUnavailable, nil)
	app.call(admin, http.MethodGet, "/api/admin/organizations", http.StatusOK, nil)
	app.call(admin, http.MethodPost, "/api/admin/organizations", http.StatusServiceUnavailable, map[string]any{"name": "Gym"})
}
