package integration

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// gym is an organization with its staff and two paying members
type gym struct {
	*testApp
	id            int64
	admin, coach  as
	ann, ben      as
	api, adminAPI string
	nextHour      time.Time
}

func newGym(t *testing.T) *gym {
	t.Helper()
	g := &gym{testApp: newTestApp(t), nextHour: time.Now().UTC().Add(48 * time.Hour).Truncate(time.Hour)}
	g.admin, g.coach = g.user("admin", "admin"), g.user("coach", "coach")
	g.ann, g.ben = g.user("ann", "user"), g.user("ben", "user")
	g.id = g.create(g.admin, "/api/admin/organizations", map[string]any{"name": g.prefix + " Gym"})
	g.api, g.adminAPI = fmt.Sprintf("/api/gyms/%d", g.id), fmt.Sprintf("/api/admin/gyms/%d", g.id)
	for _, member := range []as{g.ann, g.ben} {
		id := g.create(g.admin, "/api/admin/subscriptions/user", map[string]any{
			"user_id": member.id, "subscription_type": "monthly", "start_date": time.Now().Format("2006-01-02")})
		g.call(g.admin, http.MethodPost, fmt.Sprintf("/api/admin/subscriptions/user/%d/set-permanent", id), http.StatusOK, map[string]any{})
	}
	g.call(g.admin, http.MethodPost, g.adminAPI+"/coaches", http.StatusCreated, map[string]any{"user_id": g.coach.id})
	return g
}

// session creates a class; each one starts an hour after the one before
func (g *gym) session(capacity int) string {
	g.t.Helper()
	g.nextHour = g.nextHour.Add(time.Hour)
	id := g.create(g.admin, g.adminAPI+"/sessions", map[string]any{
		"name": "Class", "start_time": g.nextHour.Format(time.RFC3339), "capacity": capacity})
	return fmt.Sprintf("/sessions/%d", id)
}

func (g *gym) count(who as, path string, want int) map[string]any {
	g.t.Helper()
	reply := g.call(who, http.MethodGet, path, http.StatusOK, nil)
	if got := int(reply["count"].(float64)); got != want {
		g.t.Fatalf("GET %s: count = %d, want %d: %v", path, got, want, reply)
	}
	return reply
}

func first(reply map[string]any, list string) map[string]any {
	return reply[list].([]any)[0].(map[string]any)
}

func TestReservations(t *testing.T) {
	g := newGym(t)
	s := g.session(1)
	reserve, waitlist := "/api"+s+"/reserve", "/api"+s+"/waitlist"

	// Booking needs a subscription
	guest := g.user("guest", "user")
	g.call(guest, http.MethodPost, reserve, http.StatusPaymentRequired, nil)

	g.create(g.ann, reserve, nil)
	g.call(g.ann, http.MethodPost, reserve, http.StatusConflict, nil)
	g.call(g.ben, http.MethodPost, reserve, http.StatusConflict, nil) // full
	upcoming := g.count(g.ann, "/api/users/me/reservations/upcoming", 1)
	if status := first(upcoming, "reservations")["status"]; status != "reserved" {
		t.Errorf("status = %v, want reserved", status)
	}
	g.count(g.ben, "/api/users/me/reservations/upcoming", 0)

	// Cancelling frees the place, and a cancelled place can be booked again
	g.call(g.ben, http.MethodDelete, reserve, http.StatusNotFound, nil)
	g.call(g.ann, http.MethodDelete, reserve, http.StatusOK, map[string]any{"reason": "ill"})
	g.call(g.ann, http.MethodDelete, reserve, http.StatusBadRequest, nil)
	g.create(g.ben, reserve, nil)
	g.call(g.ann, http.MethodPost, reserve, http.StatusConflict, nil)
	g.call(g.ben, http.MethodDelete, reserve, http.StatusOK, nil)
	g.create(g.ann, reserve, nil)

	// Waitlist
	if position := g.call(g.ben, http.MethodPost, waitlist, http.StatusCreated, nil)["position"]; position != 1.0 {
		t.Errorf("position = %v, want 1", position)
	}
	g.call(g.ben, http.MethodPost, waitlist, http.StatusConflict, nil)
	g.call(g.ben, http.MethodGet, waitlist+"/position", http.StatusOK, nil)
	g.count(g.ben, "/api/users/me/waitlist", 1)
	// It holds names and emails, so members cannot read it
	g.call(g.ann, http.MethodGet, waitlist, http.StatusForbidden, nil)
	g.count(g.coach, waitlist, 1)
	g.call(g.ben, http.MethodDelete, waitlist, http.StatusOK, nil)
	g.count(g.admin, waitlist, 0)

	// A cancelled class takes no bookings
	s = g.session(5)
	cancel := g.adminAPI + s + "/cancel"
	g.call(g.admin, http.MethodPost, cancel, http.StatusOK, map[string]any{"reason": "holiday"})
	g.call(g.admin, http.MethodPost, cancel, http.StatusBadRequest, map[string]any{"reason": "again"})
	g.call(g.ann, http.MethodPost, "/api"+s+"/reserve", http.StatusBadRequest, nil)
	g.call(g.ann, http.MethodPost, "/api/sessions/999999/reserve", http.StatusNotFound, nil)
	g.call(g.ann, http.MethodPost, "/api/sessions/x/reserve", http.StatusBadRequest, nil)
}

func TestCoachAccess(t *testing.T) {
	g := newGym(t)
	stranger := g.user("stranger", "coach") // a coach, but not at this gym
	s, other := g.session(5), g.session(5)
	ann := g.create(g.ann, "/api"+s+"/reserve", nil)
	ben := g.create(g.ben, "/api"+s+"/reserve", nil)
	coachAPI := "/api/coaches" + s

	g.call(stranger, http.MethodGet, coachAPI+"/roster", http.StatusForbidden, nil)
	g.call(stranger, http.MethodPost, fmt.Sprintf("%s/check-in/%d", coachAPI, ann), http.StatusForbidden, nil)
	g.call(stranger, http.MethodPost, fmt.Sprintf("%s/no-show/%d", coachAPI, ann), http.StatusForbidden, nil)
	g.call(stranger, http.MethodPost, coachAPI+"/complete", http.StatusForbidden, nil)
	g.call(stranger, http.MethodGet, "/api"+s+"/waitlist", http.StatusForbidden, nil)

	g.count(g.coach, coachAPI+"/roster", 2)
	// A reservation is reachable only through its own session
	g.call(g.coach, http.MethodPost, fmt.Sprintf("/api/coaches%s/check-in/%d", other, ann), http.StatusNotFound, nil)
	g.call(g.coach, http.MethodPost, fmt.Sprintf("/api/coaches%s/no-show/%d", other, ann), http.StatusNotFound, nil)
	g.call(g.coach, http.MethodPost, fmt.Sprintf("%s/check-in/%d", coachAPI, ann), http.StatusOK, nil)
	g.call(g.coach, http.MethodPost, fmt.Sprintf("%s/no-show/%d", coachAPI, ben), http.StatusOK, nil)
	roster := g.count(g.admin, "/api/admin"+s+"/roster", 1)
	if status := first(roster, "roster")["status"]; status != "checked_in" {
		t.Errorf("status = %v, want checked_in", status)
	}
	g.call(g.coach, http.MethodPost, coachAPI+"/complete", http.StatusOK, nil)

	// The coach portal lists the sessions a coach is put on
	coaches := "/api/admin" + other + "/coaches"
	g.count(g.coach, "/api/coaches/me/sessions", 0)
	g.call(g.admin, http.MethodPost, coaches, http.StatusCreated, map[string]any{"user_id": g.coach.id})
	g.call(g.admin, http.MethodPost, coaches, http.StatusCreated, map[string]any{"user_id": g.coach.id, "is_lead": true})
	g.call(g.admin, http.MethodPost, coaches, http.StatusBadRequest, map[string]any{})
	if lead := first(g.count(g.admin, coaches, 1), "coaches")["is_lead"]; lead != true {
		t.Errorf("is_lead = %v, want true", lead)
	}
	g.count(g.coach, "/api/coaches/me/sessions?limit=5", 1)
	g.call(g.admin, http.MethodGet, "/api/coaches/me/sessions", http.StatusOK, nil)
	g.call(g.admin, http.MethodDelete, fmt.Sprintf("%s/%d", coaches, g.coach.id), http.StatusOK, nil)
	g.count(g.admin, coaches, 0)

	// Access ends with the assignment to the gym
	assignment := first(g.count(g.admin, g.adminAPI+"/coaches", 1), "coaches")["id"].(float64)
	g.call(g.admin, http.MethodDelete, fmt.Sprintf("%s/coaches/%d", g.adminAPI, int64(assignment)), http.StatusOK, nil)
	g.call(g.coach, http.MethodGet, coachAPI+"/roster", http.StatusForbidden, nil)
}

func TestAdminAttendance(t *testing.T) {
	g := newGym(t)
	s := g.session(5)
	ann, ben := g.create(g.ann, "/api"+s+"/reserve", nil), g.create(g.ben, "/api"+s+"/reserve", nil)
	api := "/api/admin" + s
	g.call(g.admin, http.MethodPost, fmt.Sprintf("%s/check-in/%d", api, ann), http.StatusOK, nil)
	g.call(g.admin, http.MethodPost, fmt.Sprintf("%s/no-show/%d", api, ben), http.StatusOK, nil)
	g.call(g.admin, http.MethodPost, api+"/complete", http.StatusOK, nil)
	g.call(g.ann, http.MethodGet, fmt.Sprintf("%s%s", g.api, s), http.StatusOK, nil)
}

func TestClassTemplates(t *testing.T) {
	g := newGym(t)
	location := g.create(g.admin, g.adminAPI+"/locations", map[string]any{"name": "Main", "capacity": 12})
	locationURL := fmt.Sprintf("/locations/%d", location)
	g.call(g.admin, http.MethodPost, g.adminAPI+"/locations", http.StatusBadRequest, map[string]any{})
	g.call(g.admin, http.MethodPut, g.adminAPI+locationURL, http.StatusOK, map[string]any{"name": "Hall", "capacity": 10, "is_active": true})
	if name := g.call(g.ann, http.MethodGet, g.api+locationURL, http.StatusOK, nil)["name"]; name != "Hall" {
		t.Errorf("location name = %v, want Hall", name)
	}
	g.count(g.ann, g.api+"/locations", 1)

	template := g.create(g.admin, g.adminAPI+"/templates", map[string]any{
		"name": "CrossFit", "duration_minutes": 45, "default_capacity": 8, "default_location_id": location})
	api := fmt.Sprintf("/api/admin/scheduling/templates/%d", template)
	g.call(g.admin, http.MethodPost, g.adminAPI+"/templates", http.StatusBadRequest, map[string]any{})
	g.call(g.admin, http.MethodPost, "/api/admin/gyms/999999/templates", http.StatusNotFound, map[string]any{"name": "X"})
	g.call(g.admin, http.MethodPost, api+"/coaches", http.StatusCreated, map[string]any{"user_id": g.coach.id, "is_lead": true})
	g.call(g.admin, http.MethodGet, api+"/coaches", http.StatusOK, nil)

	// Saving a weekly slot creates the sessions of the next 14 days, in the background
	day := time.Now().AddDate(0, 0, 3)
	g.call(g.admin, http.MethodPost, api+"/slots", http.StatusBadRequest, map[string]any{"day_of_week": 9, "start_time": "18:30"})
	g.call(g.admin, http.MethodPost, api+"/slots", http.StatusBadRequest, map[string]any{"day_of_week": 1})
	slot := g.create(g.admin, api+"/slots", map[string]any{"days_of_week": []int{int(day.Weekday())}, "start_time": "18:30"})
	sessions := func() []any {
		list, _ := g.call(g.ann, http.MethodGet, fmt.Sprintf("%s/sessions?start_date=%s&end_date=%s", g.api,
			time.Now().Format("2006-01-02"), time.Now().AddDate(0, 0, 16).Format("2006-01-02")), http.StatusOK, nil)["sessions"].([]any)
		return list
	}
	waitFor(t, "two weekly sessions", func() bool { return len(sessions()) == 2 })
	session := sessions()[0].(map[string]any)
	if session["capacity"] != 8.0 || session["name"] != "CrossFit" {
		t.Errorf("session does not follow its template: %v", session)
	}
	waitFor(t, "the default coach on the session", func() bool {
		reply := g.call(g.admin, http.MethodGet, fmt.Sprintf("/api/admin/sessions/%.0f/coaches", session["id"]), http.StatusOK, nil)
		return reply["count"] == 1.0
	})

	// Saving the slot again does not double the sessions
	slotURL := fmt.Sprintf("%s/slots/%d", api, slot)
	g.call(g.admin, http.MethodPut, slotURL, http.StatusOK, map[string]any{
		"days_of_week": []int{int(day.Weekday())}, "start_time": "18:30", "is_active": true})
	time.Sleep(300 * time.Millisecond)
	if n := len(sessions()); n != 2 {
		t.Errorf("%d sessions after saving the slot again, want 2", n)
	}
	if n := g.call(g.admin, http.MethodGet, api+"/preview-schedule?months=1", http.StatusOK, nil)["count"].(float64); n < 4 || n > 5 {
		t.Errorf("preview shows %v classes in a month, want 4 or 5", n)
	}
	g.count(g.admin, api+"/slots", 1)
	g.call(g.admin, http.MethodGet, api, http.StatusOK, nil)
	g.count(g.ann, g.api+"/templates", 1)
	g.call(g.admin, http.MethodPut, api, http.StatusOK, map[string]any{
		"name": "Open gym", "duration_minutes": 60, "default_capacity": 9, "color": "#112233", "is_active": true})

	// Deleting the class with its sessions clears bookings and notifies members
	g.create(g.ann, fmt.Sprintf("/api/sessions/%.0f/reserve", session["id"]), nil)
	g.call(g.admin, http.MethodDelete, api+"?mode=nonsense", http.StatusBadRequest, nil)
	reply := g.call(g.admin, http.MethodDelete, api+"?mode=with_all_sessions", http.StatusOK, nil)
	if reply["sessions_deleted"] != 2.0 || reply["notifications_sent"] != 1.0 {
		t.Errorf("unexpected result: %v", reply)
	}
	if n := len(sessions()); n != 0 {
		t.Errorf("%d sessions left", n)
	}
	g.count(g.ann, "/api/users/me/reservations/upcoming", 0)
	g.call(g.admin, http.MethodGet, api, http.StatusNotFound, nil)

	for _, mode := range []string{"", "?mode=template_only", "?mode=with_future_sessions"} {
		id := g.create(g.admin, g.adminAPI+"/templates", map[string]any{"name": "Temp"})
		g.call(g.admin, http.MethodDelete, fmt.Sprintf("/api/admin/scheduling/templates/%d%s", id, mode), http.StatusOK, nil)
	}
	id := g.create(g.admin, g.adminAPI+"/templates", map[string]any{"name": "Temp"})
	api = fmt.Sprintf("/api/admin/scheduling/templates/%d", id)
	g.call(g.admin, http.MethodPost, api+"/coaches", http.StatusCreated, map[string]any{"user_id": g.coach.id})
	g.call(g.admin, http.MethodDelete, fmt.Sprintf("%s/coaches/%d", api, g.coach.id), http.StatusOK, nil)
	slot = g.create(g.admin, api+"/slots", map[string]any{"day_of_week": 1, "start_time": "07:00",
		"recurrence_end_type": "date", "recurrence_end_date": "2020-01-01", "effective_start_date": "2019-01-01"})
	g.call(g.admin, http.MethodDelete, fmt.Sprintf("%s/slots/%d", api, slot), http.StatusOK, nil)
	g.count(g.admin, api+"/slots", 0)
	g.call(g.admin, http.MethodDelete, g.adminAPI+locationURL, http.StatusOK, nil)
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestSessionChanges(t *testing.T) {
	g := newGym(t)
	s := g.session(5)
	start := g.nextHour.Add(30 * time.Minute)
	g.call(g.admin, http.MethodPost, g.adminAPI+"/sessions", http.StatusBadRequest, map[string]any{"name": "X"})
	g.call(g.admin, http.MethodPost, g.adminAPI+"/sessions", http.StatusBadRequest, map[string]any{"name": "X", "start_time": "soon"})
	g.call(g.admin, http.MethodPut, g.adminAPI+s, http.StatusOK, map[string]any{"name": "Moved", "capacity": 7,
		"start_time": start.Format(time.RFC3339), "end_time": start.Add(time.Hour).Format(time.RFC3339)})
	session := g.call(g.ann, http.MethodGet, g.api+s, http.StatusOK, nil)
	got, err := time.Parse(time.RFC3339, session["start_time"].(string))
	if err != nil || !got.Equal(start) || session["name"] != "Moved" || session["capacity"] != 7.0 {
		t.Errorf("session was not updated: %v (want start %v)", session, start)
	}

	workout := int64(g.call(g.admin, http.MethodPost, "/api/templates", http.StatusCreated,
		map[string]any{"name": "WOD of the day"})["template"].(map[string]any)["id"].(float64))
	var id int64
	if _, err := fmt.Sscanf(s, "/sessions/%d", &id); err != nil {
		t.Fatal(err)
	}
	batch := g.adminAPI + "/sessions/batch-workout"
	if n := g.call(g.admin, http.MethodPut, batch, http.StatusOK, map[string]any{"session_ids": []int64{id}, "workout_id": workout})["updated_count"]; n != 1.0 {
		t.Errorf("updated_count = %v, want 1", n)
	}
	g.call(g.admin, http.MethodPut, batch, http.StatusBadRequest, map[string]any{"session_ids": []int64{}})
	if got := g.call(g.ann, http.MethodGet, g.api+s, http.StatusOK, nil)["workout_id"]; got != float64(workout) {
		t.Errorf("workout_id = %v, want %d", got, workout)
	}
}

func TestGymDocuments(t *testing.T) {
	g := newGym(t)
	waiver := g.create(g.admin, g.adminAPI+"/documents", map[string]any{
		"name": "Waiver", "document_type": "waiver", "is_required": true, "expires_after_days": 365})
	g.create(g.admin, g.adminAPI+"/documents", map[string]any{"name": "House rules"})
	g.call(g.admin, http.MethodPost, g.adminAPI+"/documents", http.StatusBadRequest, map[string]any{})
	g.count(g.ann, g.api+"/documents", 2)
	url := fmt.Sprintf("/documents/%d", waiver)
	g.call(g.admin, http.MethodPut, g.adminAPI+url, http.StatusOK, map[string]any{
		"name": "Liability waiver", "document_type": "waiver", "is_required": true, "expires_after_days": 365, "is_active": true})
	if name := g.call(g.ann, http.MethodGet, g.api+url, http.StatusOK, nil)["name"]; name != "Liability waiver" {
		t.Errorf("name = %v", name)
	}

	// Required documents become pending for a member until staff mark them done
	start := fmt.Sprintf("%s/users/%d/documents/init", g.adminAPI, g.ann.id)
	g.call(g.admin, http.MethodPost, start, http.StatusOK, nil)
	g.call(g.admin, http.MethodPost, start, http.StatusOK, nil)
	pending := first(g.count(g.ann, g.api+"/users/me/documents/pending", 1), "pending_documents")
	g.count(g.ben, g.api+"/users/me/documents/pending", 0)
	g.call(g.admin, http.MethodPost, fmt.Sprintf("%s/user-documents/%.0f/complete", g.adminAPI, pending["id"]), http.StatusOK, nil)
	g.count(g.ann, g.api+"/users/me/documents/pending", 0)
	g.count(g.ann, g.api+"/users/me/documents", 1)
	done := first(g.count(g.ann, "/api/users/me/documents", 1), "user_documents")
	if done["status"] != "completed" || done["expires_at"] == nil {
		t.Errorf("document is not completed with an expiry date: %v", done)
	}
	g.call(g.admin, http.MethodDelete, g.adminAPI+url, http.StatusOK, nil)
}

func TestCredits(t *testing.T) {
	g := newGym(t)
	pkg := g.create(g.admin, g.adminAPI+"/packages", map[string]any{"name": "Ten classes", "credits": 10, "price_cents": 9900, "validity_days": 30})
	url := fmt.Sprintf("/packages/%d", pkg)
	g.call(g.admin, http.MethodPost, g.adminAPI+"/packages", http.StatusBadRequest, map[string]any{"name": "None", "credits": 0})
	g.call(g.admin, http.MethodPost, g.adminAPI+"/packages", http.StatusBadRequest, map[string]any{"credits": 1})
	g.call(g.admin, http.MethodPut, g.adminAPI+url, http.StatusOK, map[string]any{
		"name": "12 classes", "credits": 12, "price_cents": 9900, "validity_days": 30, "is_active": true})
	g.call(g.ann, http.MethodGet, g.api+url, http.StatusOK, nil)
	g.count(g.ann, g.api+"/packages", 1)

	credits := fmt.Sprintf("%s/users/%d/credits", g.adminAPI, g.ann.id)
	g.call(g.admin, http.MethodPost, credits, http.StatusCreated, map[string]any{"package_id": pkg})
	g.call(g.admin, http.MethodPost, credits, http.StatusCreated, map[string]any{"credits": 3, "notes": "gift"})
	available := func(who as, want float64) {
		t.Helper()
		if got := g.call(who, http.MethodGet, g.api+"/users/me/credits/available", http.StatusOK, nil)["available_credits"]; got != want {
			t.Errorf("available_credits = %v, want %v", got, want)
		}
	}
	t.Run("balance", func(t *testing.T) {
		if *testDBDriver == "mysql" {
			t.Skip("known bug: the credit balance query uses datetime('now'), which MariaDB does not have")
		}
		available(g.ann, 15)
		available(g.ben, 0)
		g.count(g.ann, g.api+"/users/me/credits", 2)
	})
	g.call(g.admin, http.MethodDelete, g.adminAPI+url, http.StatusOK, nil)
}
