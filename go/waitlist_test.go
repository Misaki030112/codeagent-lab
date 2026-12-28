package calc

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var shanghai = time.FixedZone("CST", 8*60*60)

// fixedClock returns a Now function starting at hour:minute and advancing one
// minute each call, so recorded stamps are predictable.
func fixedClock(hour, minute int) func() time.Time {
	current := time.Date(2026, 12, 26, hour, minute, 0, 0, shanghai)
	return func() time.Time {
		value := current
		current = current.Add(time.Minute)
		return value
	}
}

// steadyClock always reports the same minute.
func steadyClock(hour, minute int) func() time.Time {
	return func() time.Time {
		return time.Date(2026, 12, 26, hour, minute, 0, 0, shanghai)
	}
}

func newTestDesk(t *testing.T) *WheelClassDesk {
	t.Helper()
	desk, err := NewWheelClassDesk(WheelClassOptions{Now: fixedClock(10, 20), Location: shanghai})
	if err != nil {
		t.Fatalf("new desk: %v", err)
	}
	return desk
}

func seedDesk(t *testing.T, desk *WheelClassDesk) {
	t.Helper()
	mustSession(t, desk, SessionInput{Time: "10:00", End: "11:30", Title: "拉坯入门", Coach: "阿岚", Capacity: 8})
	mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Coach: "阿岚", Capacity: 2})
}

func mustSession(t *testing.T, desk *WheelClassDesk, in SessionInput) ClassSession {
	t.Helper()
	session, err := desk.CreateSession(in)
	if err != nil {
		t.Fatalf("create session %s: %v", in.Time, err)
	}
	return session
}

func mustWaitlist(t *testing.T, desk *WheelClassDesk, in WaitlistInput) WaitlistEntry {
	t.Helper()
	entry, err := desk.AddWaitlist(in)
	if err != nil {
		t.Fatalf("add waitlist %s: %v", in.Name, err)
	}
	return entry
}

// --- sessions ---

func TestCreateSessionFormatsClockAndOrdersByTime(t *testing.T) {
	desk := newTestDesk(t)
	mustSession(t, desk, SessionInput{Time: "16:00", End: "17:30", Title: "拉坯入门", Coach: "小满", Capacity: 6})
	mustSession(t, desk, SessionInput{Time: "9:05", End: "10:35", Title: "拉坯入门", Coach: "阿岚", Capacity: 8})

	snap := desk.Snapshot()
	if snap.Date != "12月26日 周六" {
		t.Fatalf("date = %q, want 12月26日 周六", snap.Date)
	}
	if snap.Now != "10:20" {
		t.Fatalf("now = %q, want 10:20", snap.Now)
	}
	if len(snap.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(snap.Sessions))
	}
	if snap.Sessions[0].Time != "09:05" || snap.Sessions[1].Time != "16:00" {
		t.Fatalf("sessions not sorted by time: %v %v", snap.Sessions[0].Time, snap.Sessions[1].Time)
	}
	first := snap.Sessions[0]
	if first.ID != "s-0905" {
		t.Fatalf("id = %q, want s-0905", first.ID)
	}
	if first.Vacancy != 8 {
		t.Fatalf("vacancy = %d, want 8", first.Vacancy)
	}
	if first.Guests == nil {
		t.Fatal("guests should be an empty slice, not null")
	}
	if first.Cancellations == nil {
		t.Fatal("cancellations should be an empty slice, not null")
	}
}

func TestCreateSessionRejectsInvalidInput(t *testing.T) {
	desk := newTestDesk(t)
	cases := []struct {
		name   string
		in     SessionInput
		status int
	}{
		{"bad start", SessionInput{Time: "25:00", End: "26:00", Title: "拉坯", Capacity: 8}, http.StatusUnprocessableEntity},
		{"bad end", SessionInput{Time: "10:00", End: "later", Title: "拉坯", Capacity: 8}, http.StatusUnprocessableEntity},
		{"end before start", SessionInput{Time: "10:00", End: "09:00", Title: "拉坯", Capacity: 8}, http.StatusUnprocessableEntity},
		{"same time", SessionInput{Time: "10:00", End: "10:00", Title: "拉坯", Capacity: 8}, http.StatusUnprocessableEntity},
		{"blank title", SessionInput{Time: "10:00", End: "11:00", Title: "   ", Capacity: 8}, http.StatusUnprocessableEntity},
		{"long title", SessionInput{Time: "10:00", End: "11:00", Title: strings.Repeat("陶", 41), Capacity: 8}, http.StatusUnprocessableEntity},
		{"zero capacity", SessionInput{Time: "10:00", End: "11:00", Title: "拉坯", Capacity: 0}, http.StatusUnprocessableEntity},
		{"negative capacity", SessionInput{Time: "10:00", End: "11:00", Title: "拉坯", Capacity: -2}, http.StatusUnprocessableEntity},
		{"huge capacity", SessionInput{Time: "10:00", End: "11:00", Title: "拉坯", Capacity: 51}, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := desk.CreateSession(tc.in)
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if err.Status != tc.status {
				t.Fatalf("status = %d, want %d", err.Status, tc.status)
			}
		})
	}
	if len(desk.Snapshot().Sessions) != 0 {
		t.Fatal("invalid input must not create sessions")
	}
}

func TestCreateSessionRejectsDuplicateStartTime(t *testing.T) {
	desk := newTestDesk(t)
	mustSession(t, desk, SessionInput{Time: "10:00", End: "11:30", Title: "拉坯入门", Coach: "阿岚", Capacity: 8})
	_, err := desk.CreateSession(SessionInput{Time: "10:00", End: "11:45", Title: "拉坯进阶", Capacity: 6})
	if err == nil || err.Status != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %v", err)
	}
	if !strings.Contains(err.Message, "10:00") {
		t.Fatalf("message should name the time, got %q", err.Message)
	}
}

// --- guests ---

func TestRegisterGuestFillsSeatsThenRefuses(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Coach: "阿岚", Capacity: 1})

	guest, updated, err := desk.RegisterGuest(session.ID, " 许 星洲 ")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if guest.Name != "许 星洲" {
		t.Fatalf("name = %q, want trimmed inner spacing preserved", guest.Name)
	}
	if guest.ID != "g-000000" {
		t.Fatalf("guest id = %q", guest.ID)
	}
	if updated.Vacancy != 0 || len(updated.Guests) != 1 {
		t.Fatalf("session after register = %+v", updated)
	}

	_, _, err = desk.RegisterGuest(session.ID, "白露")
	if err == nil || err.Status != http.StatusConflict {
		t.Fatalf("expected 409 when full, got %v", err)
	}
	if !strings.Contains(err.Message, "候补") {
		t.Fatalf("full message should point at the waitlist, got %q", err.Message)
	}
}

func TestRegisterGuestValidates(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})

	if _, _, err := desk.RegisterGuest("nope", "白露"); err == nil || err.Status != http.StatusNotFound {
		t.Fatalf("unknown session should be 404, got %v", err)
	}
	if _, _, err := desk.RegisterGuest(session.ID, "  "); err == nil || err.Status != http.StatusUnprocessableEntity {
		t.Fatalf("blank name should be 422, got %v", err)
	}
	if _, _, err := desk.RegisterGuest(session.ID, strings.Repeat("陶", 21)); err == nil || err.Status != http.StatusUnprocessableEntity {
		t.Fatalf("long name should be 422, got %v", err)
	}
}

func TestCancelGuestFreesSeatAndRecordsTime(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})
	guest, _, err := desk.RegisterGuest(session.ID, "陈可")
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	cancellation, updated, err := desk.CancelGuest(session.ID, guest.ID)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if cancellation.Name != "陈可" {
		t.Fatalf("cancellation name = %q", cancellation.Name)
	}
	if cancellation.At != "10:20" {
		t.Fatalf("cancellation time = %q, want 10:20", cancellation.At)
	}
	if updated.Vacancy != 2 || len(updated.Guests) != 0 || len(updated.Cancellations) != 1 {
		t.Fatalf("session after cancel = %+v", updated)
	}

	if _, _, err := desk.CancelGuest(session.ID, guest.ID); err == nil || err.Status != http.StatusNotFound {
		t.Fatalf("cancelling twice should be 404, got %v", err)
	}
	if _, _, err := desk.CancelGuest("nope", guest.ID); err == nil || err.Status != http.StatusNotFound {
		t.Fatalf("unknown session should be 404, got %v", err)
	}
}

// --- waitlist ---

func TestAddWaitlistStampsEndOfQueue(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})

	first := mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满", Phone: "138 0013 8842", Source: "纸笔"})
	second := mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "赵一诺"})

	if first.JoinedAt != "10:20" || second.JoinedAt != "10:21" {
		t.Fatalf("joined stamps = %q %q, want 10:20 10:21", first.JoinedAt, second.JoinedAt)
	}
	if second.Phone != wheelClassNoPhone {
		t.Fatalf("phone = %q, want %q", second.Phone, wheelClassNoPhone)
	}
	if second.Source != wheelClassSourceDesk {
		t.Fatalf("source = %q, want %q", second.Source, wheelClassSourceDesk)
	}
	if first.ID == second.ID {
		t.Fatal("ids must be unique")
	}
	pending := desk.Snapshot().Waitlist
	if len(pending) != 2 || pending[0].Name != "林小满" || pending[1].Name != "赵一诺" {
		t.Fatalf("queue order = %+v", pending)
	}
}

func TestAddWaitlistRejectsInvalidInput(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})
	mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满"})

	cases := []struct {
		name   string
		in     WaitlistInput
		status int
		reason string
	}{
		{"unknown session", WaitlistInput{SessionID: "nope", Name: "甲"}, http.StatusUnprocessableEntity, "场次"},
		{"blank name", WaitlistInput{SessionID: session.ID, Name: "   "}, http.StatusUnprocessableEntity, "姓名"},
		{"long name", WaitlistInput{SessionID: session.ID, Name: strings.Repeat("陶", 21)}, http.StatusUnprocessableEntity, "20"},
		{"short phone", WaitlistInput{SessionID: session.ID, Name: "乙", Phone: "123"}, http.StatusUnprocessableEntity, "电话"},
		{"duplicate", WaitlistInput{SessionID: session.ID, Name: "林小满"}, http.StatusConflict, "已经有"},
		{"duplicate ignoring case", WaitlistInput{SessionID: session.ID, Name: "林小满 "}, http.StatusConflict, "已经有"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := desk.AddWaitlist(tc.in)
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
			if err.Status != tc.status {
				t.Fatalf("status = %d, want %d (%s)", err.Status, tc.status, err.Message)
			}
			if !strings.Contains(err.Message, tc.reason) {
				t.Fatalf("message %q should mention %q", err.Message, tc.reason)
			}
		})
	}
	if len(desk.Snapshot().Waitlist) != 1 {
		t.Fatalf("invalid adds must not grow the queue")
	}
}

func TestSameNameAllowedOnDifferentSessions(t *testing.T) {
	desk := newTestDesk(t)
	seedDesk(t, desk)
	snap := desk.Snapshot()
	mustWaitlist(t, desk, WaitlistInput{SessionID: snap.Sessions[0].ID, Name: "林小满"})
	mustWaitlist(t, desk, WaitlistInput{SessionID: snap.Sessions[1].ID, Name: "林小满"})
	if got := len(desk.Snapshot().Waitlist); got != 2 {
		t.Fatalf("waitlist length = %d, want 2", got)
	}
}

func TestRemoveAndRestoreWaitlistKeepsPosition(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})
	mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满"})
	middle := mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "赵一诺"})
	mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "沈青禾"})

	removed, err := desk.RemoveWaitlist(middle.ID)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if removed.Name != "赵一诺" {
		t.Fatalf("removed = %+v", removed)
	}
	if got := len(desk.Snapshot().Waitlist); got != 2 {
		t.Fatalf("waitlist length after remove = %d, want 2", got)
	}
	if _, err := desk.RemoveWaitlist(middle.ID); err == nil || err.Status != http.StatusNotFound {
		t.Fatalf("removing twice should be 404, got %v", err)
	}

	restored, err := desk.RestoreWaitlist(removed)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.JoinedAt != middle.JoinedAt {
		t.Fatalf("restored joinedAt = %q, want %q", restored.JoinedAt, middle.JoinedAt)
	}
	names := []string{}
	for _, w := range desk.Snapshot().Waitlist {
		names = append(names, w.Name)
	}
	want := []string{"林小满", "赵一诺", "沈青禾"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("queue after restore = %v, want %v", names, want)
	}

	if _, err := desk.RestoreWaitlist(middle); err == nil || err.Status != http.StatusConflict {
		t.Fatalf("restoring a present entry should be 409, got %v", err)
	}
}

func TestRestoreWaitlistValidates(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})
	mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满"})

	cases := []struct {
		name  string
		entry WaitlistEntry
		code  int
	}{
		{"missing id", WaitlistEntry{Name: "甲", SessionID: session.ID}, http.StatusUnprocessableEntity},
		{"missing name", WaitlistEntry{ID: "wl-9", SessionID: session.ID}, http.StatusUnprocessableEntity},
		{"unknown session", WaitlistEntry{ID: "wl-9", Name: "甲", SessionID: "nope"}, http.StatusUnprocessableEntity},
		{"duplicate name", WaitlistEntry{ID: "wl-9", Name: "林小满", SessionID: session.ID}, http.StatusConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := desk.RestoreWaitlist(tc.entry); err == nil || err.Status != tc.code {
				t.Fatalf("got %v, want status %d", err, tc.code)
			}
		})
	}
}

func TestSetContactedToggles(t *testing.T) {
	desk, deskErr := NewWheelClassDesk(WheelClassOptions{Now: steadyClock(10, 20), Location: shanghai})
	if deskErr != nil {
		t.Fatalf("new desk: %v", deskErr)
	}
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})
	entry := mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满"})
	if entry.ContactedAt != nil {
		t.Fatalf("new entry should be uncontacted, got %v", *entry.ContactedAt)
	}

	marked, err := desk.SetContacted(entry.ID, true)
	if err != nil {
		t.Fatalf("mark: %v", err)
	}
	if marked.ContactedAt == nil || *marked.ContactedAt != "10:20" {
		t.Fatalf("contactedAt = %v, want 10:20", marked.ContactedAt)
	}
	cleared, err := desk.SetContacted(entry.ID, false)
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	if cleared.ContactedAt != nil {
		t.Fatalf("contactedAt should be null, got %v", *cleared.ContactedAt)
	}
	if _, err := desk.SetContacted("nope", true); err == nil || err.Status != http.StatusNotFound {
		t.Fatalf("unknown id should be 404, got %v", err)
	}
}

func TestSeatWaitlistNeedsVacancy(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 1})
	filled, _, err := desk.RegisterGuest(session.ID, "陈可")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	entry := mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满"})

	if _, _, err := desk.SeatWaitlist(entry.ID); err == nil || err.Status != http.StatusConflict {
		t.Fatalf("full session should be 409, got %v", err)
	}
	if got := len(desk.Snapshot().Waitlist); got != 1 {
		t.Fatalf("waitlist length = %d, want 1 after refused seat", got)
	}

	if _, _, err := desk.CancelGuest(session.ID, filled.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, updated, err := desk.SeatWaitlist(entry.ID); err != nil {
		t.Fatalf("seat after cancel: %v", err)
	} else if updated.Vacancy != 0 {
		t.Fatalf("vacancy after seat = %d, want 0", updated.Vacancy)
	}
}

func TestSeatWaitlistAddsGuestAndRemovesEntry(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})
	guest, _, err := desk.RegisterGuest(session.ID, "陈可")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, _, err := desk.CancelGuest(session.ID, guest.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	first := mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满"})
	second := mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "赵一诺"})

	seated, updated, err := desk.SeatWaitlist(first.ID)
	if err != nil {
		t.Fatalf("seat: %v", err)
	}
	if seated.Name != "林小满" {
		t.Fatalf("seated = %+v", seated)
	}
	if updated.Vacancy != 1 {
		t.Fatalf("vacancy = %d, want 1", updated.Vacancy)
	}
	names := []string{}
	for _, g := range updated.Guests {
		names = append(names, g.Name)
	}
	if strings.Join(names, ",") != "林小满" {
		t.Fatalf("roster = %v", names)
	}
	if got := desk.Snapshot().Waitlist; len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("waitlist after seat = %+v", got)
	}
	if _, _, err := desk.SeatWaitlist(first.ID); err == nil || err.Status != http.StatusNotFound {
		t.Fatalf("seating a removed entry should be 404, got %v", err)
	}
}

// --- persistence ---

func TestDeskStateSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "wheel-class.json")
	desk, err := NewWheelClassDesk(WheelClassOptions{Now: fixedClock(10, 20), Location: shanghai, DataPath: path})
	if err != nil {
		t.Fatalf("new desk: %v", err)
	}
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Coach: "阿岚", Capacity: 2})
	mustWaitlist(t, desk, WaitlistInput{SessionID: session.ID, Name: "林小满", Phone: "138 0013 8842"})
	if _, _, err := desk.RegisterGuest(session.ID, "许星洲"); err != nil {
		t.Fatalf("register: %v", err)
	}

	reloaded, err := NewWheelClassDesk(WheelClassOptions{Now: fixedClock(11, 0), Location: shanghai, DataPath: path})
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	snap := reloaded.Snapshot()
	if len(snap.Sessions) != 1 || len(snap.Sessions[0].Guests) != 1 {
		t.Fatalf("reloaded sessions = %+v", snap.Sessions)
	}
	if snap.Sessions[0].Vacancy != 1 {
		t.Fatalf("reloaded vacancy = %d, want 1", snap.Sessions[0].Vacancy)
	}
	if len(snap.Waitlist) != 1 || snap.Waitlist[0].Name != "林小满" {
		t.Fatalf("reloaded waitlist = %+v", snap.Waitlist)
	}
	// The waitlist id counter must continue, not restart and collide.
	next := mustWaitlist(t, reloaded, WaitlistInput{SessionID: session.ID, Name: "赵一诺"})
	if next.ID == snap.Waitlist[0].ID {
		t.Fatalf("id counter restarted: %q", next.ID)
	}
}

func TestNewDeskReportsUnreadableState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := NewWheelClassDesk(WheelClassOptions{DataPath: path}); err == nil {
		t.Fatal("expected an error for malformed saved state")
	}
}

// --- HTTP API ---

func newTestServer(t *testing.T, desk *WheelClassDesk) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	RegisterWheelClassRoutes(mux, desk)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func decodeBody(t *testing.T, resp *http.Response, dst any) {
	t.Helper()
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type = %q", ct)
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func doJSON(t *testing.T, method, url string, body any) *http.Response {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	return resp
}

func TestAPISnapshotShape(t *testing.T) {
	desk := newTestDesk(t)
	seedDesk(t, desk)
	server := newTestServer(t, desk)

	resp, err := http.Get(server.URL + "/api/wheel-class")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var snap WheelClassSnapshot
	decodeBody(t, resp, &snap)
	if snap.Date != "12月26日 周六" || snap.Now != "10:20" {
		t.Fatalf("snapshot header = %q %q", snap.Date, snap.Now)
	}
	if len(snap.Sessions) != 2 || snap.Sessions[0].Time != "10:00" {
		t.Fatalf("sessions = %+v", snap.Sessions)
	}
	if snap.Waitlist == nil {
		t.Fatal("waitlist should encode as [] not null")
	}
}

func TestAPIWaitlistLifecycle(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 2})
	server := newTestServer(t, desk)

	resp := doJSON(t, http.MethodPost, server.URL+"/api/waitlist", map[string]any{
		"sessionId": session.ID, "name": "林小满", "phone": "138 0013 8842",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var created struct {
		Entry WaitlistEntry   `json:"entry"`
		Queue []WaitlistEntry `json:"queue"`
	}
	decodeBody(t, resp, &created)
	if created.Entry.Name != "林小满" || len(created.Queue) != 1 {
		t.Fatalf("created = %+v", created)
	}
	id := created.Entry.ID

	resp = doJSON(t, http.MethodPost, server.URL+"/api/waitlist/"+id+"/contact", map[string]any{"contacted": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("contact status = %d", resp.StatusCode)
	}
	var contacted struct{ Entry WaitlistEntry }
	decodeBody(t, resp, &contacted)
	if contacted.Entry.ContactedAt == nil {
		t.Fatal("contactedAt should be set")
	}

	resp = doJSON(t, http.MethodDelete, server.URL+"/api/waitlist/"+id, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d", resp.StatusCode)
	}
	var removed struct{ Removed WaitlistEntry }
	decodeBody(t, resp, &removed)

	resp = doJSON(t, http.MethodPost, server.URL+"/api/waitlist/restore", map[string]any{"entry": removed.Removed})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("restore status = %d", resp.StatusCode)
	}

	resp = doJSON(t, http.MethodPost, server.URL+"/api/waitlist", map[string]any{"sessionId": session.ID, "name": "林小满"})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate status = %d, want 409", resp.StatusCode)
	}
	var conflict struct{ Error string }
	decodeBody(t, resp, &conflict)
	if !strings.Contains(conflict.Error, "已经有") {
		t.Fatalf("conflict error = %q", conflict.Error)
	}
}

func TestAPIErrorsCarryJSONMessages(t *testing.T) {
	desk := newTestDesk(t)
	session := mustSession(t, desk, SessionInput{Time: "13:30", End: "15:00", Title: "拉坯进阶", Capacity: 1})
	server := newTestServer(t, desk)

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		status int
	}{
		{"missing entry", http.MethodDelete, "/api/waitlist/wl-404", nil, http.StatusNotFound},
		{"unknown session", http.MethodPost, "/api/waitlist", map[string]any{"sessionId": "nope", "name": "甲"}, http.StatusUnprocessableEntity},
		{"blank name", http.MethodPost, "/api/waitlist", map[string]any{"sessionId": session.ID, "name": " "}, http.StatusUnprocessableEntity},
		{"unknown seat", http.MethodPost, "/api/waitlist/wl-404/seat", nil, http.StatusNotFound},
		{"unknown contact", http.MethodPost, "/api/waitlist/wl-404/contact", map[string]any{"contacted": true}, http.StatusNotFound},
		{"bad json", http.MethodPost, "/api/waitlist", nil, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := doJSON(t, tc.method, server.URL+tc.path, tc.body)
			if resp.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.status)
			}
			var payload struct{ Error string }
			decodeBody(t, resp, &payload)
			if payload.Error == "" {
				t.Fatal("error message must not be empty")
			}
		})
	}
}

func TestAPIRoutesSeparateMethods(t *testing.T) {
	desk := newTestDesk(t)
	server := newTestServer(t, desk)
	resp, err := http.Get(server.URL + "/api/waitlist")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/waitlist = %d, want 405", resp.StatusCode)
	}

	resp, err = http.Get(server.URL + "/api/wheel-class/sessions")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/wheel-class/sessions = %d, want 405", resp.StatusCode)
	}
}

func TestSessionWaterZonesUnaffectedByHostZone(t *testing.T) {
	// The studio clock must be Asia/Shanghai regardless of the host zone.
	desk, err := NewWheelClassDesk(WheelClassOptions{
		Location: shanghai,
		Now: func() time.Time {
			return time.Date(2026, 12, 26, 18, 30, 0, 0, time.UTC)
		},
	})
	if err != nil {
		t.Fatalf("new desk: %v", err)
	}
	snap := desk.Snapshot()
	if snap.Now != "02:30" {
		t.Fatalf("now = %q, want 02:30 in +08:00", snap.Now)
	}
	if snap.Date != "12月27日 周日" {
		t.Fatalf("date = %q, want 12月27日 周日", snap.Date)
	}
}

func TestAPISessionsGuestsAndCancellations(t *testing.T) {
	desk := newTestDesk(t)
	server := newTestServer(t, desk)

	resp := doJSON(t, http.MethodPost, server.URL+"/api/wheel-class/sessions", map[string]any{
		"time": "13:30", "end": "15:00", "title": "拉坯进阶", "coach": "阿岚", "capacity": 1,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create session status = %d", resp.StatusCode)
	}
	var created struct{ Session ClassSession }
	decodeBody(t, resp, &created)
	session := created.Session
	if session.ID != "s-1330" || session.Vacancy != 1 {
		t.Fatalf("created session = %+v", session)
	}

	resp = doJSON(t, http.MethodPost, server.URL+"/api/wheel-class/sessions", map[string]any{
		"time": "13:30", "end": "15:30", "title": "拉坯进阶", "capacity": 2,
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate session status = %d, want 409", resp.StatusCode)
	}

	resp = doJSON(t, http.MethodPost, server.URL+"/api/wheel-class/sessions/"+session.ID+"/guests", map[string]any{"name": "许星洲"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register guest status = %d", resp.StatusCode)
	}
	var registered struct {
		Guest   ClassGuest   `json:"guest"`
		Session ClassSession `json:"session"`
	}
	decodeBody(t, resp, &registered)
	if registered.Session.Vacancy != 0 || len(registered.Session.Guests) != 1 {
		t.Fatalf("session after register = %+v", registered.Session)
	}

	resp = doJSON(t, http.MethodPost, server.URL+"/api/wheel-class/sessions/"+session.ID+"/guests", map[string]any{"name": "白露"})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("register on full session = %d, want 409", resp.StatusCode)
	}

	resp = doJSON(t, http.MethodPost, server.URL+"/api/wheel-class/sessions/"+session.ID+"/cancellations", map[string]any{"guestId": registered.Guest.ID})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cancel guest status = %d", resp.StatusCode)
	}
	var cancelled struct {
		Cancellation ClassCancellation `json:"cancellation"`
		Session      ClassSession      `json:"session"`
	}
	decodeBody(t, resp, &cancelled)
	if cancelled.Cancellation.Name != "许星洲" || cancelled.Session.Vacancy != 1 {
		t.Fatalf("session after cancel = %+v", cancelled)
	}
	if len(cancelled.Session.Cancellations) != 1 {
		t.Fatalf("cancellations = %+v", cancelled.Session.Cancellations)
	}
}
