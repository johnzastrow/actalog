package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestPrivateItemsAreHiddenFromOthers checks that custom WODs and templates can be
// read by their creator and admins only, including through indirect routes.
func TestPrivateItemsAreHiddenFromOthers(t *testing.T) {
	router, login, cleanup := setupFullRouterWithUsers(t)
	defer cleanup()
	owner, other, admin := login("owner", "user"), login("other", "user"), login("admin", "admin")

	call := func(method, path, token, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	createdID := func(key, body string) int64 {
		t.Helper()
		var response map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &response); err != nil {
			t.Fatalf("bad response %s: %v", body, err)
		}
		raw := []byte(body)
		if nested, ok := response[key]; ok {
			raw = nested
		}
		var item struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(raw, &item); err != nil || item.ID == 0 {
			t.Fatalf("no id in %s (%v)", body, err)
		}
		return item.ID
	}

	name := fmt.Sprintf("Private %d", time.Now().UnixNano())
	const secretText = "only the owner may read this"
	status, body := call("POST", "/api/wods", owner, fmt.Sprintf(
		`{"name":%q,"source":"Self-recorded","type":"Self-created","regime":"AMRAP","score_type":"Rounds+Reps","description":%q}`, name, secretText))
	if status != http.StatusCreated {
		t.Fatalf("create WOD: %d %s", status, body)
	}
	wodID := createdID("wod", body)
	status, body = call("POST", "/api/templates", owner, fmt.Sprintf(
		`{"name":%q,"notes":%q,"movements":[],"wods":[{"wod_id":%d}]}`, name, secretText, wodID))
	if status != http.StatusCreated {
		t.Fatalf("create template: %d %s", status, body)
	}
	templateID := createdID("template", body)

	for _, path := range []string{fmt.Sprintf("/api/wods/%d", wodID), fmt.Sprintf("/api/templates/%d", templateID)} {
		for _, reader := range []struct {
			name, token string
			want        int
		}{{"anonymous", "", 404}, {"other user", other, 404}, {"owner", owner, 200}, {"admin", admin, 200}} {
			status, body := call("GET", path, reader.token, "")
			if status != reader.want {
				t.Errorf("GET %s as %s: status %d, want %d", path, reader.name, status, reader.want)
			}
			if visible := strings.Contains(body, secretText); visible != (reader.want == 200) {
				t.Errorf("GET %s as %s: private text visible = %v", path, reader.name, visible)
			}
		}
	}

	search := "/api/wods/search?q=" + strings.ReplaceAll(name, " ", "+")
	for token, want := range map[string]bool{"": false, other: false, owner: true} {
		if status, body := call("GET", search, token, ""); status != 200 || strings.Contains(body, secretText) != want {
			t.Errorf("search: status %d, private WOD found = %v, want %v", status, !want, want)
		}
	}

	// Linking the WOD by ID to one's own template must not reveal its text.
	status, body = call("POST", "/api/templates", other, fmt.Sprintf(
		`{"name":%q,"movements":[],"wods":[{"wod_id":%d}]}`, name+" copy", wodID))
	if status != http.StatusCreated {
		t.Fatalf("create second template: %d %s", status, body)
	}
	if strings.Contains(body, secretText) {
		t.Error("linking a private WOD to a template revealed its description")
	}
	linked := createdID("template", body)
	if _, body := call("GET", fmt.Sprintf("/api/templates/%d", linked), other, ""); strings.Contains(body, secretText) {
		t.Error("template details revealed another user's WOD description")
	}

	// The same applies to a logged workout, for the WOD itself and its template.
	log := func(token string, templateID int64) string {
		t.Helper()
		status, body := call("POST", "/api/workouts", token, fmt.Sprintf(
			`{"workout_id":%d,"workout_date":"2026-01-02","wods":[{"wod_id":%d,"rounds":5,"reps":3}]}`, templateID, wodID))
		if status != http.StatusCreated {
			t.Fatalf("log workout: %d %s", status, body)
		}
		_, details := call("GET", fmt.Sprintf("/api/workouts/%d", createdID("workout", body)), token, "")
		_, list := call("GET", "/api/workouts", token, "")
		return body + details + list
	}
	if strings.Contains(log(other, linked), secretText) {
		t.Error("a logged workout revealed another user's WOD description")
	}
	if !strings.Contains(log(owner, templateID), secretText) {
		t.Error("the owner's logged workout lost the WOD description")
	}
}
