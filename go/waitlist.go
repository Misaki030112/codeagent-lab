package calc

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxWheelClassNameRunes = 20
	maxWheelClassTitle     = 40
	maxWheelClassCoach     = 20
	maxWheelClassSource    = 10
	maxWheelClassCapacity  = 50
	minWheelClassPhone     = 7
	maxWheelClassBody      = 64 << 10
	wheelClassNoPhone      = "未留电话"
	wheelClassSourceDesk   = "现场"
)

// APIError is a domain error that maps to an HTTP status code and a
// user-facing message.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return e.Message }

func apiError(status int, format string, args ...any) *APIError {
	return &APIError{Status: status, Message: fmt.Sprintf(format, args...)}
}

// ClassGuest is one registered guest on a class session roster.
type ClassGuest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ClassCancellation records a guest who cancelled a registration, freeing a seat.
type ClassCancellation struct {
	Name string `json:"name"`
	At   string `json:"at"`
}

// ClassSession is the read view of one wheel-throwing session and its roster.
type ClassSession struct {
	ID            string              `json:"id"`
	Time          string              `json:"time"`
	End           string              `json:"end"`
	Title         string              `json:"title"`
	Coach         string              `json:"coach"`
	Capacity      int                 `json:"capacity"`
	Guests        []ClassGuest        `json:"guests"`
	Cancellations []ClassCancellation `json:"cancellations"`
	Vacancy       int                 `json:"vacancy"`
}

// WaitlistEntry is one person waiting for a seat on a session.
type WaitlistEntry struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Phone       string  `json:"phone"`
	SessionID   string  `json:"sessionId"`
	JoinedAt    string  `json:"joinedAt"`
	Source      string  `json:"source"`
	ContactedAt *string `json:"contactedAt"`
}

// WheelClassSnapshot is the full desk state served to the front-desk page.
type WheelClassSnapshot struct {
	Date     string          `json:"date"`
	Now      string          `json:"now"`
	Sessions []ClassSession  `json:"sessions"`
	Waitlist []WaitlistEntry `json:"waitlist"`
}

// SessionInput describes a class session to schedule for today.
type SessionInput struct {
	Time     string `json:"time"`
	End      string `json:"end"`
	Title    string `json:"title"`
	Coach    string `json:"coach"`
	Capacity int    `json:"capacity"`
}

// WaitlistInput describes a person to add to one session's waitlist.
type WaitlistInput struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Source    string `json:"source"`
}

type classSessionRecord struct {
	ID            string              `json:"id"`
	Time          string              `json:"time"`
	End           string              `json:"end"`
	Title         string              `json:"title"`
	Coach         string              `json:"coach"`
	Capacity      int                 `json:"capacity"`
	Guests        []ClassGuest        `json:"guests"`
	Cancellations []ClassCancellation `json:"cancellations"`
}

type wheelClassState struct {
	Sessions       []classSessionRecord `json:"sessions"`
	Waitlist       []WaitlistEntry      `json:"waitlist"`
	NextWaitlistID int                  `json:"nextWaitlistId"`
	NextGuestID    int                  `json:"nextGuestId"`
}

// WheelClassOptions configures a WheelClassDesk.
type WheelClassOptions struct {
	// Now supplies the current time; nil means time.Now.
	Now func() time.Time
	// Location is the studio time zone; nil means Asia/Shanghai.
	Location *time.Location
	// DataPath, when set, stores the desk state as JSON and reloads it on start.
	DataPath string
}

// WheelClassDesk keeps today's wheel-throwing sessions, their registrations
// and the per-session waitlists used by the front desk.
type WheelClassDesk struct {
	mu       sync.Mutex
	now      func() time.Time
	loc      *time.Location
	dataPath string
	state    wheelClassState
}

// NewWheelClassDesk creates an empty desk, or reloads one from opts.DataPath.
func NewWheelClassDesk(opts WheelClassOptions) (*WheelClassDesk, error) {
	d := &WheelClassDesk{
		now:      opts.Now,
		loc:      opts.Location,
		dataPath: opts.DataPath,
		state: wheelClassState{
			Sessions: []classSessionRecord{},
			Waitlist: []WaitlistEntry{},
		},
	}
	if d.now == nil {
		d.now = time.Now
	}
	if d.loc == nil {
		if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
			d.loc = loc
		} else {
			d.loc = time.FixedZone("CST", 8*60*60)
		}
	}
	if d.dataPath != "" {
		raw, err := os.ReadFile(d.dataPath)
		switch {
		case err == nil:
			var saved wheelClassState
			if err := json.Unmarshal(raw, &saved); err != nil {
				return nil, fmt.Errorf("parse %s: %w", d.dataPath, err)
			}
			d.state = saved.normalized()
		case errors.Is(err, os.ErrNotExist):
			// Nothing saved yet; start with an empty desk.
		default:
			return nil, fmt.Errorf("read %s: %w", d.dataPath, err)
		}
	}
	return d, nil
}

var studioWeekdays = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

func formatStudioDate(t time.Time) string {
	return fmt.Sprintf("%d月%d日 %s", int(t.Month()), t.Day(), studioWeekdays[t.Weekday()])
}

func (d *WheelClassDesk) clock() time.Time {
	return d.now().In(d.loc)
}

func (d *WheelClassDesk) clockString() string {
	return d.clock().Format("15:04")
}

// Snapshot returns the full desk state for the front-desk page.
func (d *WheelClassDesk) Snapshot() WheelClassSnapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.snapshotLocked(d.state)
}

func (d *WheelClassDesk) snapshotLocked(state wheelClassState) WheelClassSnapshot {
	now := d.clock()
	snap := WheelClassSnapshot{
		Date:     formatStudioDate(now),
		Now:      now.Format("15:04"),
		Sessions: make([]ClassSession, 0, len(state.Sessions)),
		Waitlist: make([]WaitlistEntry, len(state.Waitlist)),
	}
	for _, session := range state.Sessions {
		snap.Sessions = append(snap.Sessions, session.view())
	}
	copy(snap.Waitlist, state.Waitlist)
	sort.SliceStable(snap.Waitlist, func(i, j int) bool {
		a, b := snap.Waitlist[i], snap.Waitlist[j]
		if a.JoinedAt != b.JoinedAt {
			return a.JoinedAt < b.JoinedAt
		}
		return a.ID < b.ID
	})
	return snap
}

func (s classSessionRecord) view() ClassSession {
	return ClassSession{
		ID:            s.ID,
		Time:          s.Time,
		End:           s.End,
		Title:         s.Title,
		Coach:         s.Coach,
		Capacity:      s.Capacity,
		Guests:        append([]ClassGuest{}, s.Guests...),
		Cancellations: append([]ClassCancellation{}, s.Cancellations...),
		Vacancy:       s.Capacity - len(s.Guests),
	}
}

func (s wheelClassState) clone() wheelClassState {
	out := wheelClassState{
		Sessions:       make([]classSessionRecord, len(s.Sessions)),
		Waitlist:       append([]WaitlistEntry{}, s.Waitlist...),
		NextWaitlistID: s.NextWaitlistID,
		NextGuestID:    s.NextGuestID,
	}
	for i, session := range s.Sessions {
		cp := session
		cp.Guests = append([]ClassGuest{}, session.Guests...)
		cp.Cancellations = append([]ClassCancellation{}, session.Cancellations...)
		out.Sessions[i] = cp
	}
	return out
}

func (s wheelClassState) normalized() wheelClassState {
	out := s.clone()
	sort.SliceStable(out.Sessions, func(i, j int) bool {
		return out.Sessions[i].Time < out.Sessions[j].Time
	})
	return out
}

func (s wheelClassState) sessionIndex(id string) int {
	for i := range s.Sessions {
		if s.Sessions[i].ID == id {
			return i
		}
	}
	return -1
}

func (s wheelClassState) waitlistIndex(id string) int {
	for i := range s.Waitlist {
		if s.Waitlist[i].ID == id {
			return i
		}
	}
	return -1
}

func (d *WheelClassDesk) save(state wheelClassState) error {
	if d.dataPath == "" {
		return nil
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(d.dataPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".wheel-class-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, d.dataPath)
}

// commitLocked persists next and makes it the current state. The caller
// holds d.mu and has already validated the change.
func (d *WheelClassDesk) commitLocked(next wheelClassState) *APIError {
	if err := d.save(next); err != nil {
		return apiError(http.StatusInternalServerError, "保存候补数据失败：%v", err)
	}
	d.state = next
	return nil
}

// CreateSession schedules one class session for today.
func (d *WheelClassDesk) CreateSession(in SessionInput) (ClassSession, *APIError) {
	start, errStart := time.Parse("15:04", strings.TrimSpace(in.Time))
	end, errEnd := time.Parse("15:04", strings.TrimSpace(in.End))
	title := cleanText(in.Title)
	coach := cleanText(in.Coach)
	if errStart != nil || errEnd != nil {
		return ClassSession{}, apiError(http.StatusUnprocessableEntity, "时间请按 24 小时制填写，例如 13:30。")
	}
	if !end.After(start) {
		return ClassSession{}, apiError(http.StatusUnprocessableEntity, "结束时间要晚于开始时间。")
	}
	if title == "" {
		return ClassSession{}, apiError(http.StatusUnprocessableEntity, "请填写课程名称。")
	}
	if utf8.RuneCountInString(title) > maxWheelClassTitle {
		return ClassSession{}, apiError(http.StatusUnprocessableEntity, "课程名称最多 %d 个字。", maxWheelClassTitle)
	}
	if utf8.RuneCountInString(coach) > maxWheelClassCoach {
		return ClassSession{}, apiError(http.StatusUnprocessableEntity, "教练名字最多 %d 个字。", maxWheelClassCoach)
	}
	if in.Capacity < 1 || in.Capacity > maxWheelClassCapacity {
		return ClassSession{}, apiError(http.StatusUnprocessableEntity, "人数请填 1 到 %d 之间。", maxWheelClassCapacity)
	}

	startText, endText := start.Format("15:04"), end.Format("15:04")
	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	for _, session := range next.Sessions {
		if session.Time == startText {
			return ClassSession{}, apiError(http.StatusConflict, "今天已经有一场 %s 的课了。", startText)
		}
	}
	record := classSessionRecord{
		ID:            "s-" + strings.ReplaceAll(startText, ":", ""),
		Time:          startText,
		End:           endText,
		Title:         title,
		Coach:         coach,
		Capacity:      in.Capacity,
		Guests:        []ClassGuest{},
		Cancellations: []ClassCancellation{},
	}
	next.Sessions = append(next.Sessions, record)
	next = next.normalized()
	if err := d.commitLocked(next); err != nil {
		return ClassSession{}, err
	}
	return record.view(), nil
}

// RegisterGuest adds a guest to a session roster while a seat is free.
func (d *WheelClassDesk) RegisterGuest(sessionID, name string) (ClassGuest, ClassSession, *APIError) {
	name = cleanText(name)
	if name == "" {
		return ClassGuest{}, ClassSession{}, apiError(http.StatusUnprocessableEntity, "请先填写客人姓名。")
	}
	if utf8.RuneCountInString(name) > maxWheelClassNameRunes {
		return ClassGuest{}, ClassSession{}, apiError(http.StatusUnprocessableEntity, "姓名最多 %d 个字。", maxWheelClassNameRunes)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	idx := next.sessionIndex(sessionID)
	if idx < 0 {
		return ClassGuest{}, ClassSession{}, apiError(http.StatusNotFound, "没有这一场，刷新看看。")
	}
	session := &next.Sessions[idx]
	if len(session.Guests) >= session.Capacity {
		return ClassGuest{}, ClassSession{}, apiError(http.StatusConflict, "%s 场已经满员，请把客人加进候补。", session.Time)
	}
	guest := ClassGuest{ID: fmt.Sprintf("g-%06d", next.NextGuestID), Name: name}
	next.NextGuestID++
	session.Guests = append(session.Guests, guest)
	if err := d.commitLocked(next); err != nil {
		return ClassGuest{}, ClassSession{}, err
	}
	return guest, session.view(), nil
}

// CancelGuest moves a registered guest to the session's cancellation list,
// which frees their seat for the waitlist.
func (d *WheelClassDesk) CancelGuest(sessionID, guestID string) (ClassCancellation, ClassSession, *APIError) {
	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	idx := next.sessionIndex(sessionID)
	if idx < 0 {
		return ClassCancellation{}, ClassSession{}, apiError(http.StatusNotFound, "没有这一场，刷新看看。")
	}
	session := &next.Sessions[idx]
	guestIdx := -1
	for i, guest := range session.Guests {
		if guest.ID == guestID {
			guestIdx = i
			break
		}
	}
	if guestIdx < 0 {
		return ClassCancellation{}, ClassSession{}, apiError(http.StatusNotFound, "这位客人不在 %s 场的名单里。", session.Time)
	}
	guest := session.Guests[guestIdx]
	session.Guests = append(session.Guests[:guestIdx], session.Guests[guestIdx+1:]...)
	cancellation := ClassCancellation{Name: guest.Name, At: d.clockString()}
	session.Cancellations = append(session.Cancellations, cancellation)
	if err := d.commitLocked(next); err != nil {
		return ClassCancellation{}, ClassSession{}, err
	}
	return cancellation, session.view(), nil
}

// AddWaitlist puts a person at the end of one session's waitlist.
func (d *WheelClassDesk) AddWaitlist(in WaitlistInput) (WaitlistEntry, *APIError) {
	name := cleanText(in.Name)
	phone := cleanText(in.Phone)
	source := cleanText(in.Source)
	if source == "" {
		source = wheelClassSourceDesk
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	idx := next.sessionIndex(in.SessionID)
	if idx < 0 {
		return WaitlistEntry{}, apiError(http.StatusUnprocessableEntity, "没有这一场，请重新选择场次。")
	}
	session := next.Sessions[idx]
	if name == "" {
		return WaitlistEntry{}, apiError(http.StatusUnprocessableEntity, "请先填写姓名。")
	}
	if utf8.RuneCountInString(name) > maxWheelClassNameRunes {
		return WaitlistEntry{}, apiError(http.StatusUnprocessableEntity, "姓名最多 %d 个字。", maxWheelClassNameRunes)
	}
	if phone != "" && countDigits(phone) < minWheelClassPhone {
		return WaitlistEntry{}, apiError(http.StatusUnprocessableEntity, "电话位数不够，请再核对一下。")
	}
	if utf8.RuneCountInString(source) > maxWheelClassSource {
		return WaitlistEntry{}, apiError(http.StatusUnprocessableEntity, "来源最多 %d 个字。", maxWheelClassSource)
	}
	for _, w := range next.Waitlist {
		if w.SessionID == session.ID && strings.EqualFold(w.Name, name) {
			return WaitlistEntry{}, apiError(http.StatusConflict, "%s 场的候补里已经有「%s」了，别重复排。", session.Time, name)
		}
	}
	entry := WaitlistEntry{
		ID:        fmt.Sprintf("wl-%06d", next.NextWaitlistID),
		Name:      name,
		Phone:     phone,
		SessionID: session.ID,
		JoinedAt:  d.clockString(),
		Source:    source,
	}
	if entry.Phone == "" {
		entry.Phone = wheelClassNoPhone
	}
	next.NextWaitlistID++
	next.Waitlist = append(next.Waitlist, entry)
	if err := d.commitLocked(next); err != nil {
		return WaitlistEntry{}, err
	}
	return entry, nil
}

// RemoveWaitlist takes one entry out of the waitlist.
func (d *WheelClassDesk) RemoveWaitlist(id string) (WaitlistEntry, *APIError) {
	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	idx := next.waitlistIndex(id)
	if idx < 0 {
		return WaitlistEntry{}, apiError(http.StatusNotFound, "这条候补已经被移走了，刷新看看。")
	}
	removed := next.Waitlist[idx]
	next.Waitlist = append(next.Waitlist[:idx], next.Waitlist[idx+1:]...)
	if err := d.commitLocked(next); err != nil {
		return WaitlistEntry{}, err
	}
	return removed, nil
}

// RestoreWaitlist puts a previously removed entry back with its original
// registration time, so it returns to its old place in the queue.
func (d *WheelClassDesk) RestoreWaitlist(entry WaitlistEntry) (WaitlistEntry, *APIError) {
	entry.ID = strings.TrimSpace(entry.ID)
	entry.SessionID = strings.TrimSpace(entry.SessionID)
	entry.Name = cleanText(entry.Name)
	entry.Phone = cleanText(entry.Phone)
	entry.Source = cleanText(entry.Source)
	entry.JoinedAt = strings.TrimSpace(entry.JoinedAt)
	if entry.ContactedAt != nil {
		at := strings.TrimSpace(*entry.ContactedAt)
		if at == "" {
			entry.ContactedAt = nil
		} else {
			entry.ContactedAt = &at
		}
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	idx := next.sessionIndex(entry.SessionID)
	if entry.ID == "" || entry.Name == "" || idx < 0 {
		return WaitlistEntry{}, apiError(http.StatusUnprocessableEntity, "这条候补没法恢复，请重新添加。")
	}
	session := next.Sessions[idx]
	if utf8.RuneCountInString(entry.Name) > maxWheelClassNameRunes {
		return WaitlistEntry{}, apiError(http.StatusUnprocessableEntity, "姓名最多 %d 个字。", maxWheelClassNameRunes)
	}
	for _, w := range next.Waitlist {
		if w.ID == entry.ID || (w.SessionID == session.ID && strings.EqualFold(w.Name, entry.Name)) {
			return WaitlistEntry{}, apiError(http.StatusConflict, "「%s」已经在 %s 场的候补里了。", entry.Name, session.Time)
		}
	}
	if entry.Phone == "" {
		entry.Phone = wheelClassNoPhone
	}
	if entry.Source == "" {
		entry.Source = wheelClassSourceDesk
	}
	if entry.JoinedAt == "" {
		entry.JoinedAt = d.clockString()
	}
	next.Waitlist = append(next.Waitlist, entry)
	if err := d.commitLocked(next); err != nil {
		return WaitlistEntry{}, err
	}
	return entry, nil
}

// SetContacted records or clears the "already called" mark on a waitlist entry.
func (d *WheelClassDesk) SetContacted(id string, contacted bool) (WaitlistEntry, *APIError) {
	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	idx := next.waitlistIndex(id)
	if idx < 0 {
		return WaitlistEntry{}, apiError(http.StatusNotFound, "这条候补已经不在了，刷新看看。")
	}
	entry := next.Waitlist[idx]
	if contacted {
		at := d.clockString()
		entry.ContactedAt = &at
	} else {
		entry.ContactedAt = nil
	}
	next.Waitlist[idx] = entry
	if err := d.commitLocked(next); err != nil {
		return WaitlistEntry{}, err
	}
	return entry, nil
}

// SeatWaitlist gives a waitlist entry a seat on its session when one is free.
func (d *WheelClassDesk) SeatWaitlist(id string) (WaitlistEntry, ClassSession, *APIError) {
	d.mu.Lock()
	defer d.mu.Unlock()
	next := d.state.clone()
	idx := next.waitlistIndex(id)
	if idx < 0 {
		return WaitlistEntry{}, ClassSession{}, apiError(http.StatusNotFound, "这条候补已经不在了，刷新看看。")
	}
	entry := next.Waitlist[idx]
	sessionIdx := next.sessionIndex(entry.SessionID)
	if sessionIdx < 0 {
		return WaitlistEntry{}, ClassSession{}, apiError(http.StatusUnprocessableEntity, "场次不存在。")
	}
	session := &next.Sessions[sessionIdx]
	if session.Capacity-len(session.Guests) <= 0 {
		return WaitlistEntry{}, ClassSession{}, apiError(http.StatusConflict, "%s 场现在已经满员，暂时没有位置。", session.Time)
	}
	session.Guests = append(session.Guests, ClassGuest{
		ID:   fmt.Sprintf("g-%06d", next.NextGuestID),
		Name: entry.Name,
	})
	next.NextGuestID++
	next.Waitlist = append(next.Waitlist[:idx], next.Waitlist[idx+1:]...)
	if err := d.commitLocked(next); err != nil {
		return WaitlistEntry{}, ClassSession{}, err
	}
	return entry, session.view(), nil
}

// RegisterWheelClassRoutes adds the wheel-class desk API routes to mux.
func RegisterWheelClassRoutes(mux *http.ServeMux, desk *WheelClassDesk) {
	mux.HandleFunc("GET /api/wheel-class", desk.handleSnapshot)
	mux.HandleFunc("POST /api/wheel-class/sessions", desk.handleCreateSession)
	mux.HandleFunc("POST /api/wheel-class/sessions/{id}/guests", desk.handleRegisterGuest)
	mux.HandleFunc("POST /api/wheel-class/sessions/{id}/cancellations", desk.handleCancelGuest)
	mux.HandleFunc("POST /api/waitlist", desk.handleAddWaitlist)
	mux.HandleFunc("POST /api/waitlist/restore", desk.handleRestoreWaitlist)
	mux.HandleFunc("DELETE /api/waitlist/{id}", desk.handleRemoveWaitlist)
	mux.HandleFunc("POST /api/waitlist/{id}/contact", desk.handleContactWaitlist)
	mux.HandleFunc("POST /api/waitlist/{id}/seat", desk.handleSeatWaitlist)
}

func (d *WheelClassDesk) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, d.Snapshot())
}

func (d *WheelClassDesk) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var in SessionInput
	if !decodeWheelClassJSON(w, r, &in) {
		return
	}
	session, apiErr := d.CreateSession(in)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"session": session})
}

func (d *WheelClassDesk) handleRegisterGuest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decodeWheelClassJSON(w, r, &body) {
		return
	}
	guest, session, apiErr := d.RegisterGuest(r.PathValue("id"), body.Name)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"guest": guest, "session": session})
}

func (d *WheelClassDesk) handleCancelGuest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		GuestID string `json:"guestId"`
	}
	if !decodeWheelClassJSON(w, r, &body) {
		return
	}
	cancellation, session, apiErr := d.CancelGuest(r.PathValue("id"), strings.TrimSpace(body.GuestID))
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancellation": cancellation, "session": session})
}

func (d *WheelClassDesk) handleAddWaitlist(w http.ResponseWriter, r *http.Request) {
	var in WaitlistInput
	if !decodeWheelClassJSON(w, r, &in) {
		return
	}
	entry, apiErr := d.AddWaitlist(in)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	queue := []WaitlistEntry{}
	for _, w := range d.Snapshot().Waitlist {
		if w.SessionID == entry.SessionID {
			queue = append(queue, w)
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"entry": entry, "queue": queue})
}

func (d *WheelClassDesk) handleRemoveWaitlist(w http.ResponseWriter, r *http.Request) {
	removed, apiErr := d.RemoveWaitlist(r.PathValue("id"))
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
}

func (d *WheelClassDesk) handleRestoreWaitlist(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Entry WaitlistEntry `json:"entry"`
	}
	if !decodeWheelClassJSON(w, r, &body) {
		return
	}
	entry, apiErr := d.RestoreWaitlist(body.Entry)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"entry": entry})
}

func (d *WheelClassDesk) handleContactWaitlist(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Contacted bool `json:"contacted"`
	}
	if !decodeWheelClassJSON(w, r, &body) {
		return
	}
	entry, apiErr := d.SetContacted(r.PathValue("id"), body.Contacted)
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": entry})
}

func (d *WheelClassDesk) handleSeatWaitlist(w http.ResponseWriter, r *http.Request) {
	entry, session, apiErr := d.SeatWaitlist(r.PathValue("id"))
	if apiErr != nil {
		writeAPIError(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": entry, "session": session})
}

func decodeWheelClassJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxWheelClassBody)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeJSONError(w, http.StatusBadRequest, "请求内容不是有效的 JSON。")
		return false
	}
	return true
}

func writeAPIError(w http.ResponseWriter, err *APIError) {
	writeJSONError(w, err.Status, err.Message)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// cleanText trims the value and collapses inner whitespace to single spaces.
func cleanText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func countDigits(value string) int {
	count := 0
	for _, r := range value {
		if unicode.IsDigit(r) {
			count++
		}
	}
	return count
}
