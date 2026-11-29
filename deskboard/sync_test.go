package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// mockPlMail imitates the parts of plMail's JMAP server this helper uses,
// including the refusals its documentation calls out.
type mockPlMail struct {
	t       *testing.T
	created []map[string]any
}

const testToken = "plmail_test"

func (m *mockPlMail) handler() http.Handler {
	mux := http.NewServeMux()
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"type":"urn:ietf:params:jmap:error:unauthorized","status":401,"detail":"Invalid or revoked app password."}`))
			return false
		}
		return true
	}
	mux.HandleFunc("/.well-known/jmap", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		_, _ = w.Write([]byte(`{
		  "apiUrl": "/jmap/api",
		  "accounts": {
		    "7": {"name": "kid@school.example", "accountCapabilities": {"urn:ietf:params:jmap:mail": {}, "urn:plmail:params:jmap:calendars": {}}},
		    "12": {"name": "kid@gmail.com", "accountCapabilities": {"urn:ietf:params:jmap:mail": {}}}
		  },
		  "primaryAccounts": {"urn:ietf:params:jmap:mail": "7", "urn:plmail:params:jmap:calendars": "7"}
		}`))
	})
	mux.HandleFunc("/jmap/api", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var req struct {
			Using       []string     `json:"using"`
			MethodCalls []invocation `json:"methodCalls"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			m.t.Fatalf("bad request body: %v", err)
		}
		results := map[string]map[string]any{}
		var out []any
		for _, c := range req.MethodCalls {
			var args map[string]any
			_ = json.Unmarshal(c.Args, &args)
			if _, ok := args["accountId"].(string); !ok {
				out = append(out, []any{"error", map[string]any{"type": "invalidArguments", "description": "accountId must be a string"}, c.ID})
				continue
			}
			if ref, ok := args["#ids"].(map[string]any); ok {
				args["ids"] = results[ref["resultOf"].(string)]["ids"]
			}
			name, res := m.method(c.Name, args)
			results[c.ID] = res
			out = append(out, []any{name, res, c.ID})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"methodResponses": out})
	})
	return mux
}

func (m *mockPlMail) method(name string, args map[string]any) (string, map[string]any) {
	fail := func(typ, desc string) (string, map[string]any) {
		return "error", map[string]any{"type": typ, "description": desc}
	}
	acc := args["accountId"].(string)
	switch name {
	case "Mailbox/get":
		if acc == "7" {
			return name, map[string]any{"list": []any{
				map[string]any{"id": "40", "role": "sent", "unreadThreads": 0},
				map[string]any{"id": "42", "role": "inbox", "unreadThreads": 2},
				map[string]any{"id": "43", "role": nil, "unreadThreads": 9},
			}}
		}
		return name, map[string]any{"list": []any{map[string]any{"id": "90", "role": "inbox", "unreadThreads": 0}}}
	case "Email/query":
		f, _ := args["filter"].(map[string]any)
		want := map[string]string{"7": "42", "12": "90"}[acc]
		if f["inMailbox"] != want {
			return fail("unsupportedFilter", "wrong inbox id")
		}
		if args["collapseThreads"] != true {
			return fail("invalidArguments", "expected collapseThreads")
		}
		if acc == "7" {
			return name, map[string]any{"ids": []any{"503", "501"}}
		}
		return name, map[string]any{"ids": []any{}}
	case "Email/get":
		if acc != "7" {
			return name, map[string]any{"list": []any{}}
		}
		// Database order, not query order, as the real server answers.
		return name, map[string]any{"list": []any{
			map[string]any{"id": "501", "threadId": "301", "subject": "Older", "from": []any{map[string]any{"name": "", "email": "office@school.example"}},
				"receivedAt": "2026-11-28T10:00:00Z", "preview": "old preview", "keywords": map[string]any{"$seen": true}},
			map[string]any{"id": "503", "threadId": "303", "subject": "", "from": []any{map[string]any{"name": "Ms. Alvarez", "email": "a@school.example"}},
				"receivedAt": "2026-11-29T09:00:00Z", "preview": "new preview", "keywords": map[string]any{}},
		}}
	case "Calendar/get":
		return name, map[string]any{"list": []any{
			map[string]any{"id": "1", "name": "Personal", "color": "#3e63dd", "timeZone": "America/Chicago", "isDefault": true, "myRights": map[string]any{"mayAddItems": true}},
			map[string]any{"id": "2", "name": "Canvas Feed", "color": "#e5484d", "timeZone": "America/Chicago", "isDefault": false, "myRights": map[string]any{"mayAddItems": false}},
			map[string]any{"id": "3", "name": "Holidays", "color": "#888888", "timeZone": "America/Chicago", "isDefault": false, "myRights": map[string]any{"mayAddItems": false}},
		}}
	case "CalendarEvent/query":
		f, _ := args["filter"].(map[string]any)
		after, _ := f["after"].(string)
		before, _ := f["before"].(string)
		if !strings.HasSuffix(after, "Z") || !strings.HasSuffix(before, "Z") {
			return fail("invalidArguments", "a UTC window is required")
		}
		if args["expandRecurrences"] != true {
			return fail("invalidArguments", "expected expandRecurrences")
		}
		if _, has := args["timeZone"]; has {
			return fail("invalidArguments", "timeZone is refused with expandRecurrences")
		}
		return name, map[string]any{"ids": []any{"11", "42_20261130T213000Z", "12", "13", "14", "15"}}
	case "CalendarEvent/get":
		return name, map[string]any{"list": []any{
			// Timed, in a zone east of the viewer.
			map[string]any{"id": "11", "calendarId": "1", "title": "Driving lesson", "start": "2026-11-30T16:30:00", "duration": "PT1H", "timeZone": "America/New_York", "showWithoutTime": false, "status": "confirmed",
				"locations": map[string]any{"l": map[string]any{"name": "DMV lot"}}},
			// One instance of a recurring series.
			map[string]any{"id": "42_20261130T213000Z", "seriesId": "42", "calendarId": "1", "title": "Track practice", "start": "2026-11-30T15:30:00", "duration": "PT1H30M", "timeZone": "America/Chicago", "showWithoutTime": false, "status": "confirmed"},
			// Canvas due date: zero-length, late evening.
			map[string]any{"id": "12", "calendarId": "2", "title": "Lab report", "start": "2026-11-29T23:59:00", "duration": "PT0S", "timeZone": "America/Chicago", "showWithoutTime": false, "status": "confirmed"},
			// All-day, floating.
			map[string]any{"id": "13", "calendarId": "2", "title": "Essay outline", "start": "2026-12-01T00:00:00", "duration": "P1D", "timeZone": nil, "showWithoutTime": true, "status": "confirmed"},
			map[string]any{"id": "14", "calendarId": "1", "title": "Cancelled thing", "start": "2026-11-29T12:00:00", "duration": "PT1H", "timeZone": "America/Chicago", "showWithoutTime": false, "status": "cancelled"},
			map[string]any{"id": "15", "calendarId": "3", "title": "Hidden holiday", "start": "2026-11-29T00:00:00", "duration": "P1D", "timeZone": nil, "showWithoutTime": true, "status": "confirmed"},
		}}
	case "CalendarEvent/set":
		create, _ := args["create"].(map[string]any)
		ev, _ := create["new"].(map[string]any)
		start, _ := ev["start"].(string)
		if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}$`).MatchString(start) {
			return name, map[string]any{"created": map[string]any{}, "notCreated": map[string]any{"new": map[string]any{"type": "invalidProperties", "description": "start must be a LocalDateTime"}}}
		}
		for k := range ev {
			if !strings.Contains(" @type calendarId uid title description start duration timeZone showWithoutTime locations status recurrenceRules recurrenceOverrides color ", " "+k+" ") {
				return name, map[string]any{"created": map[string]any{}, "notCreated": map[string]any{"new": map[string]any{"type": "invalidProperties", "description": "unknown property " + k}}}
			}
		}
		if ev["calendarId"] == "2" {
			return name, map[string]any{"created": map[string]any{}, "notCreated": map[string]any{"new": map[string]any{"type": "forbidden", "description": "This calendar is read-only."}}}
		}
		m.created = append(m.created, ev)
		return name, map[string]any{"created": map[string]any{"new": map[string]any{"id": "99"}}, "notCreated": map[string]any{}}
	}
	return fail("unknownMethod", name)
}

func testConfig(url string) Config {
	c := Config{BaseURL: url, Token: testToken, HideCalendars: []string{"holidays"}}
	c.applyDefaults()
	return c
}

func TestFetchState(t *testing.T) {
	m := &mockPlMail{t: t}
	srv := httptest.NewServer(m.handler())
	defer srv.Close()

	chicago, _ := time.LoadLocation("America/Chicago")
	now := time.Date(2026, 11, 29, 14, 0, 0, 0, chicago)
	st, err := fetchState(context.Background(), testConfig(srv.URL), now)
	if err != nil {
		t.Fatal(err)
	}
	if st.Error != "" {
		t.Fatalf("unexpected error: %s", st.Error)
	}

	if len(st.Mail) != 2 {
		t.Fatalf("want 2 mail accounts, got %d", len(st.Mail))
	}
	school, personal := st.Mail[0], st.Mail[1]
	if school.Label != "School" || personal.Label != "Personal" {
		t.Errorf("labels = %q, %q", school.Label, personal.Label)
	}
	if school.Unread != 2 || len(school.Items) != 2 {
		t.Fatalf("school inbox: unread=%d items=%d", school.Unread, len(school.Items))
	}
	if got := school.Items[0]; got.ThreadID != "303" || !got.Unread || got.From != "Ms. Alvarez" || got.Subject != "(no subject)" {
		t.Errorf("newest mail first, got %+v", got)
	}
	if got := school.Items[1]; got.ThreadID != "301" || got.Unread || got.From != "office@school.example" {
		t.Errorf("second mail: %+v", got)
	}
	if len(personal.Items) != 0 {
		t.Errorf("personal inbox should be empty")
	}

	var titles []string
	for _, e := range st.Events {
		titles = append(titles, e.Date+" "+e.Title)
	}
	want := []string{"2026-11-29 Lab report", "2026-11-30 Driving lesson", "2026-11-30 Track practice", "2026-12-01 Essay outline"}
	if strings.Join(titles, "|") != strings.Join(want, "|") {
		t.Fatalf("events:\n got %v\nwant %v", titles, want)
	}
	lab, drive, essay := st.Events[0], st.Events[1], st.Events[3]
	if !lab.Assignment || lab.Start.Format("15:04") != "23:59" {
		t.Errorf("lab report: %+v", lab)
	}
	// 16:30 New York is 15:30 Chicago, same time as practice; stable order keeps it first.
	if drive.Start.Format("15:04") != "15:30" || drive.Location != "DMV lot" || drive.Assignment || drive.Color != "#3e63dd" {
		t.Errorf("driving lesson: %+v", drive)
	}
	if !essay.AllDay || !essay.Assignment {
		t.Errorf("essay: %+v", essay)
	}
	if len(st.Calendars) != 3 || !st.Calendars[0].Writable || st.Calendars[1].Writable {
		t.Errorf("calendars: %+v", st.Calendars)
	}
}

func TestBadToken(t *testing.T) {
	srv := httptest.NewServer((&mockPlMail{t: t}).handler())
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.Token = "plmail_wrong"
	_, err := fetchState(context.Background(), cfg, time.Now())
	if err == nil || !strings.Contains(err.Error(), "Invalid or revoked app password") {
		t.Fatalf("want sign-in error, got %v", err)
	}
}

func TestCreateEvent(t *testing.T) {
	m := &mockPlMail{t: t}
	srv := httptest.NewServer(m.handler())
	defer srv.Close()
	cfg := testConfig(srv.URL)
	ctx := context.Background()

	err := createEvent(ctx, cfg, NewEvent{Title: " Math test ", Date: "2026-12-03", Time: "08:00", DurationMinutes: 50, CalendarID: "1", TimeZone: "America/Chicago"})
	if err != nil {
		t.Fatal(err)
	}
	got := m.created[0]
	if got["title"] != "Math test" || got["start"] != "2026-12-03T08:00:00" || got["duration"] != "PT50M" || got["timeZone"] != "America/Chicago" || got["showWithoutTime"] != false {
		t.Errorf("timed event sent as %v", got)
	}

	if err := createEvent(ctx, cfg, NewEvent{Title: "Field trip", Date: "2026-12-04", AllDay: true, CalendarID: "1"}); err != nil {
		t.Fatal(err)
	}
	got = m.created[1]
	if tz, has := got["timeZone"]; !has || tz != nil || got["start"] != "2026-12-04T00:00:00" || got["duration"] != "P1D" || got["showWithoutTime"] != true {
		t.Errorf("all-day event sent as %v", got)
	}

	if err := createEvent(ctx, cfg, NewEvent{Title: "x", Date: "2026-12-04", AllDay: true, CalendarID: "2"}); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Errorf("want read-only refusal, got %v", err)
	}
	for _, bad := range []NewEvent{
		{Title: "", Date: "2026-12-04", AllDay: true, CalendarID: "1"},
		{Title: "x", Date: "2026-02-30", AllDay: true, CalendarID: "1"},
		{Title: "x", Date: "2026-12-04", Time: "25:00", CalendarID: "1"},
		{Title: "x", Date: "2026-12-04", AllDay: true},
	} {
		if _, err := bad.jscalendar(); err == nil {
			t.Errorf("accepted bad event %+v", bad)
		}
	}
}

func TestParseDuration(t *testing.T) {
	cases := map[string]time.Duration{"PT1H": time.Hour, "PT1H30M": 90 * time.Minute, "P1D": 24 * time.Hour, "P1W": 7 * 24 * time.Hour, "PT0S": 0, "P1DT2H": 26 * time.Hour}
	for in, want := range cases {
		d, rest, err := parseDuration(in)
		if err != nil || time.Duration(d)*24*time.Hour+rest != want {
			t.Errorf("%s: got %dd %v err %v", in, d, rest, err)
		}
	}
	for _, bad := range []string{"", "P", "1H", "PT1X"} {
		if _, _, err := parseDuration(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestServerGuards(t *testing.T) {
	t.Setenv("DESKBOARD_DATA", t.TempDir())
	st, err := openStore(dataDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(st, true)
	a.syncOnce(context.Background())
	h := a.handler()
	host := "127.0.0.1:47800"

	do := func(method, path, hostHdr, key, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Host = hostHdr
		if key != "" {
			r.Header.Set("X-Deskboard-Key", key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	key := st.get().Key

	if w := do("GET", "/api/state", host, "", ""); w.Code != 403 {
		t.Errorf("no key: got %d", w.Code)
	}
	if w := do("GET", "/api/state", "evil.example:47800", key, ""); w.Code != 403 {
		t.Errorf("foreign host: got %d", w.Code)
	}
	w := do("GET", "/api/state", host, key, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"demo":true`) {
		t.Errorf("state: %d %s", w.Code, w.Body.String())
	}
	if w := do("OPTIONS", "/api/state", host, "", ""); w.Code != 204 || w.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Errorf("preflight: %d", w.Code)
	}
	if w := do("GET", "/", host, "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), key) || strings.Contains(w.Body.String(), `src="local.js"`) {
		t.Errorf("index should carry the key inline: %d", w.Code)
	}
	if w := do("GET", "/local.js", host, "", ""); strings.Contains(w.Body.String(), key) {
		t.Errorf("local.js must not serve the key over HTTP")
	}

	for _, tc := range []struct{ kind, id, date, want string }{
		{"thread", "303", "", "https://plmail.invalid/mail/thread/303"},
		{"account", "7", "", "https://plmail.invalid/mail/account/7"},
		{"compose", "", "", "https://plmail.invalid/compose/new"},
		{"day", "", "2026-11-30", "https://plmail.invalid/calendar/day/2026-11-30"},
		{"quickadd", "", "", "http://127.0.0.1:47800/quick-add"},
	} {
		got, _, err := a.target(tc.kind, tc.id, tc.date)
		if err != nil || got != tc.want {
			t.Errorf("target(%s) = %q, %v", tc.kind, got, err)
		}
	}
	for _, tc := range [][3]string{{"thread", "1/../../x", ""}, {"thread", "https://evil", ""}, {"day", "", "2026-11-30/x"}, {"url", "", ""}} {
		if _, _, err := a.target(tc[0], tc[1], tc[2]); err == nil {
			t.Errorf("target accepted %v", tc)
		}
	}
}
