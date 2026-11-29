package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Windows has no IANA zone database of its own.
)

// State is everything the wallpaper draws. It is cached on disk so a
// restart without a connection still shows the last known picture.
type State struct {
	Configured bool          `json:"configured"`
	Demo       bool          `json:"demo,omitempty"`
	UpdatedAt  *time.Time    `json:"updatedAt"`
	Error      string        `json:"error,omitempty"`
	DaysAhead  int           `json:"daysAhead"`
	Mail       []MailAccount `json:"mail"`
	Events     []Event       `json:"events"`
	Calendars  []Calendar    `json:"calendars"`
}

type MailAccount struct {
	AccountID string     `json:"accountId"`
	Label     string     `json:"label"`
	Address   string     `json:"address"`
	Unread    int        `json:"unread"`
	Items     []MailItem `json:"items"`
}

type MailItem struct {
	ThreadID   string    `json:"threadId"`
	From       string    `json:"from"`
	Subject    string    `json:"subject"`
	Preview    string    `json:"preview"`
	ReceivedAt time.Time `json:"receivedAt"`
	Unread     bool      `json:"unread"`
}

type Event struct {
	ID string `json:"id"`
	// Date is the local day the event is listed under, YYYY-MM-DD.
	Date       string    `json:"date"`
	Title      string    `json:"title"`
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	AllDay     bool      `json:"allDay"`
	Assignment bool      `json:"assignment"`
	Calendar   string    `json:"calendar"`
	Color      string    `json:"color,omitempty"`
	Location   string    `json:"location,omitempty"`
}

type Calendar struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color,omitempty"`
	TimeZone  string `json:"timeZone,omitempty"`
	IsDefault bool   `json:"isDefault"`
	Writable  bool   `json:"writable"`
}

func numericLess(a, b string) bool {
	x, ex := strconv.Atoi(a)
	y, ey := strconv.Atoi(b)
	if ex == nil && ey == nil {
		return x < y
	}
	return a < b
}

// fetchState reads mail and calendar from plMail. A failure in one half
// leaves the other half filled in and is reported in State.Error.
func fetchState(ctx context.Context, cfg Config, now time.Time) (*State, error) {
	c := newJMAPClient(cfg.BaseURL, cfg.Token)
	sess, err := c.session(ctx)
	if err != nil {
		return nil, err
	}
	st := &State{Configured: true, DaysAhead: cfg.DaysAhead, Mail: []MailAccount{}, Events: []Event{}, Calendars: []Calendar{}}
	var errs []string

	mail, err := fetchMail(ctx, c, sess, cfg)
	if err != nil {
		errs = append(errs, "Mail: "+err.Error())
	} else {
		st.Mail = mail
	}

	if calAccount := sess.PrimaryAccounts[capCalendars]; calAccount != "" {
		cals, events, err := fetchCalendar(ctx, c, sess.APIURL, calAccount, cfg, now)
		if err != nil {
			errs = append(errs, "Calendar: "+err.Error())
		} else {
			st.Calendars, st.Events = cals, events
		}
	}

	st.UpdatedAt = &now
	st.Error = strings.Join(errs, " ")
	if len(errs) == 2 {
		return nil, errors.New(st.Error)
	}
	return st, nil
}

func accountLabels(sess *jmapSession, ids []string, cfg Config) map[string]string {
	labels := map[string]string{}
	isGmail := func(addr string) bool {
		a := strings.ToLower(addr)
		return strings.HasSuffix(a, "@gmail.com") || strings.HasSuffix(a, "@googlemail.com")
	}
	gmailCount := 0
	for _, id := range ids {
		if isGmail(sess.Accounts[id].Name) {
			gmailCount++
		}
	}
	for _, id := range ids {
		name := sess.Accounts[id].Name
		switch {
		case cfg.AccountLabels[name] != "":
			labels[id] = cfg.AccountLabels[name]
		case len(ids) == 2 && gmailCount == 1 && isGmail(name):
			labels[id] = "Personal"
		case len(ids) == 2 && gmailCount == 1:
			labels[id] = "School"
		default:
			labels[id] = name
		}
	}
	return labels
}

func fetchMail(ctx context.Context, c *jmapClient, sess *jmapSession, cfg Config) ([]MailAccount, error) {
	var ids []string
	for id, acc := range sess.Accounts {
		if _, ok := acc.AccountCapabilities[capMail]; ok {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return numericLess(ids[i], ids[j]) })
	if len(ids) > 8 {
		ids = ids[:8]
	}
	if len(ids) == 0 {
		return []MailAccount{}, nil
	}
	using := []string{capCore, capMail}

	// Round 1: find each account's inbox and its unread count.
	var calls []invocation
	for _, id := range ids {
		calls = append(calls, call("Mailbox/get", map[string]any{
			"accountId": id, "ids": nil,
			"properties": []string{"id", "role", "unreadThreads"},
		}, "m"+id))
	}
	res, err := c.request(ctx, sess.APIURL, using, calls)
	if err != nil {
		return nil, err
	}
	type inbox struct {
		id     string
		unread int
	}
	inboxes := map[string]inbox{}
	for _, id := range ids {
		var out struct {
			List []struct {
				ID            string  `json:"id"`
				Role          *string `json:"role"`
				UnreadThreads int     `json:"unreadThreads"`
			} `json:"list"`
		}
		if err := res.result("m"+id, &out); err != nil {
			return nil, err
		}
		for _, mb := range out.List {
			if mb.Role != nil && *mb.Role == "inbox" {
				inboxes[id] = inbox{mb.ID, mb.UnreadThreads}
			}
		}
	}

	// Round 2: the newest conversations in each inbox.
	calls = nil
	for _, id := range ids {
		in, ok := inboxes[id]
		if !ok {
			continue
		}
		calls = append(calls,
			call("Email/query", map[string]any{
				"accountId":       id,
				"filter":          map[string]any{"inMailbox": in.id},
				"sort":            []map[string]any{{"property": "receivedAt", "isAscending": false}},
				"collapseThreads": true,
				"limit":           cfg.MailPerAccount,
			}, "q"+id),
			call("Email/get", map[string]any{
				"accountId":  id,
				"#ids":       map[string]string{"resultOf": "q" + id, "name": "Email/query", "path": "/ids"},
				"properties": []string{"id", "threadId", "subject", "from", "receivedAt", "preview", "keywords"},
			}, "g"+id),
		)
	}
	res = jmapResults{}
	if len(calls) > 0 {
		if res, err = c.request(ctx, sess.APIURL, using, calls); err != nil {
			return nil, err
		}
	}

	labels := accountLabels(sess, ids, cfg)
	out := []MailAccount{}
	for _, id := range ids {
		acc := MailAccount{AccountID: id, Label: labels[id], Address: sess.Accounts[id].Name, Items: []MailItem{}}
		in, ok := inboxes[id]
		if !ok {
			out = append(out, acc)
			continue
		}
		acc.Unread = in.unread
		var q struct {
			IDs []string `json:"ids"`
		}
		if err := res.result("q"+id, &q); err != nil {
			return nil, err
		}
		var g struct {
			List []struct {
				ID       string `json:"id"`
				ThreadID string `json:"threadId"`
				Subject  string `json:"subject"`
				From     []struct {
					Name  string `json:"name"`
					Email string `json:"email"`
				} `json:"from"`
				ReceivedAt time.Time       `json:"receivedAt"`
				Preview    string          `json:"preview"`
				Keywords   map[string]bool `json:"keywords"`
			} `json:"list"`
		}
		if err := res.result("g"+id, &g); err != nil {
			return nil, err
		}
		// Email/get answers in database order; put it back in query order.
		order := map[string]int{}
		for i, eid := range q.IDs {
			order[eid] = i
		}
		sort.SliceStable(g.List, func(i, j int) bool { return order[g.List[i].ID] < order[g.List[j].ID] })
		for _, e := range g.List {
			from := ""
			if len(e.From) > 0 {
				from = e.From[0].Name
				if from == "" {
					from = e.From[0].Email
				}
			}
			subject := e.Subject
			if strings.TrimSpace(subject) == "" {
				subject = "(no subject)"
			}
			acc.Items = append(acc.Items, MailItem{
				ThreadID: e.ThreadID, From: from, Subject: subject, Preview: e.Preview,
				ReceivedAt: e.ReceivedAt, Unread: !e.Keywords["$seen"],
			})
		}
		out = append(out, acc)
	}
	return out, nil
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

const localDateTime = "2006-01-02T15:04:05"

var durationRe = regexp.MustCompile(`^P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// parseDuration reads the ISO 8601 durations JSCalendar uses (P1D, PT1H30M).
func parseDuration(s string) (days int, rest time.Duration, err error) {
	m := durationRe.FindStringSubmatch(s)
	if m == nil || s == "P" {
		return 0, 0, fmt.Errorf("bad duration %q", s)
	}
	n := func(v string) int { i, _ := strconv.Atoi(v); return i }
	days = n(m[1])*7 + n(m[2])
	rest = time.Duration(n(m[3]))*time.Hour + time.Duration(n(m[4]))*time.Minute + time.Duration(n(m[5]))*time.Second
	return days, rest, nil
}

type jsEvent struct {
	ID              string  `json:"id"`
	CalendarID      *string `json:"calendarId"`
	Title           string  `json:"title"`
	Start           string  `json:"start"`
	Duration        string  `json:"duration"`
	TimeZone        *string `json:"timeZone"`
	ShowWithoutTime bool    `json:"showWithoutTime"`
	Status          string  `json:"status"`
	Color           string  `json:"color"`
	Locations       map[string]struct {
		Name string `json:"name"`
	} `json:"locations"`
}

func fetchCalendar(ctx context.Context, c *jmapClient, apiURL, account string, cfg Config, now time.Time) ([]Calendar, []Event, error) {
	loc := now.Location()
	from := startOfDay(now)
	to := from.AddDate(0, 0, cfg.DaysAhead+1)
	using := []string{capCore, capCalendars}
	res, err := c.request(ctx, apiURL, using, []invocation{
		call("Calendar/get", map[string]any{"accountId": account, "ids": nil}, "c"),
		call("CalendarEvent/query", map[string]any{
			"accountId": account,
			"filter": map[string]any{
				"after":  from.UTC().Format(time.RFC3339),
				"before": to.UTC().Format(time.RFC3339),
			},
			"expandRecurrences": true,
			"limit":             100,
		}, "q"),
		call("CalendarEvent/get", map[string]any{
			"accountId": account,
			"#ids":      map[string]string{"resultOf": "q", "name": "CalendarEvent/query", "path": "/ids"},
		}, "g"),
	})
	if err != nil {
		return nil, nil, err
	}
	var cg struct {
		List []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Color     string `json:"color"`
			TimeZone  string `json:"timeZone"`
			IsDefault bool   `json:"isDefault"`
			MyRights  struct {
				MayAddItems bool `json:"mayAddItems"`
			} `json:"myRights"`
		} `json:"list"`
	}
	if err := res.result("c", &cg); err != nil {
		return nil, nil, err
	}
	assignRe, err := regexp.Compile("(?i)" + cfg.AssignmentCalendars)
	if err != nil {
		return nil, nil, fmt.Errorf("assignmentCalendars is not a valid pattern: %w", err)
	}
	hidden := map[string]bool{}
	for _, h := range cfg.HideCalendars {
		hidden[strings.ToLower(strings.TrimSpace(h))] = true
	}
	cals := []Calendar{}
	byID := map[string]Calendar{}
	for _, k := range cg.List {
		cal := Calendar{ID: k.ID, Name: k.Name, Color: k.Color, TimeZone: k.TimeZone, IsDefault: k.IsDefault, Writable: k.MyRights.MayAddItems}
		byID[k.ID] = cal
		cals = append(cals, cal)
	}

	var eg struct {
		List []jsEvent `json:"list"`
	}
	if err := res.result("g", &eg); err != nil {
		return nil, nil, err
	}
	events := []Event{}
	for _, e := range eg.List {
		if e.Status == "cancelled" || e.Start == "" {
			continue
		}
		var cal Calendar
		if e.CalendarID != nil {
			cal = byID[*e.CalendarID]
		}
		if hidden[strings.ToLower(cal.Name)] {
			continue
		}
		ev := Event{ID: e.ID, Title: e.Title, AllDay: e.ShowWithoutTime, Calendar: cal.Name, Color: e.Color}
		if strings.TrimSpace(ev.Title) == "" {
			ev.Title = "(untitled)"
		}
		if ev.Color == "" {
			ev.Color = cal.Color
		}
		ev.Assignment = cal.Name != "" && assignRe.MatchString(cal.Name)
		for _, l := range e.Locations {
			ev.Location = l.Name
			break
		}
		// An all-day event is a calendar date, not an instant: read it in
		// the viewer's zone so it never slides to the neighbouring day.
		zone := loc
		if !e.ShowWithoutTime && e.TimeZone != nil && *e.TimeZone != "" {
			if z, err := time.LoadLocation(*e.TimeZone); err == nil {
				zone = z
			}
		} else if !e.ShowWithoutTime {
			zone = time.UTC // plMail reads a floating start as UTC.
		}
		start, err := time.ParseInLocation(localDateTime, e.Start, zone)
		if err != nil {
			continue
		}
		dur := e.Duration
		if dur == "" {
			dur = map[bool]string{true: "P1D", false: "PT1H"}[e.ShowWithoutTime]
		}
		days, rest, err := parseDuration(dur)
		if err != nil {
			continue
		}
		ev.Start = start.In(loc)
		ev.End = start.AddDate(0, 0, days).Add(rest).In(loc)
		endedBeforeToday := ev.End.Before(from) || (ev.End.Equal(from) && ev.Start.Before(from))
		if endedBeforeToday || !ev.Start.Before(to) {
			continue
		}
		day := ev.Start
		if day.Before(from) {
			day = from // already running: list it under today
		}
		ev.Date = day.Format("2006-01-02")
		events = append(events, ev)
	}
	sort.SliceStable(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.AllDay != b.AllDay {
			return a.AllDay
		}
		return a.Start.Before(b.Start)
	})
	return cals, events, nil
}

// NewEvent is what the quick-add form posts.
type NewEvent struct {
	Title           string `json:"title"`
	Date            string `json:"date"` // YYYY-MM-DD
	Time            string `json:"time"` // HH:MM, ignored when AllDay
	AllDay          bool   `json:"allDay"`
	DurationMinutes int    `json:"durationMinutes"`
	CalendarID      string `json:"calendarId"`
	TimeZone        string `json:"timeZone"` // IANA zone of the browser
}

var (
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	timeRe = regexp.MustCompile(`^\d{2}:\d{2}$`)
)

func (n NewEvent) jscalendar() (map[string]any, error) {
	title := strings.TrimSpace(n.Title)
	if title == "" {
		return nil, errors.New("Give the event a title.")
	}
	if _, err := time.Parse("2006-01-02", n.Date); err != nil || !dateRe.MatchString(n.Date) {
		return nil, errors.New("Pick a date.")
	}
	if n.CalendarID == "" {
		return nil, errors.New("Pick a calendar.")
	}
	ev := map[string]any{"@type": "Event", "calendarId": n.CalendarID, "title": title}
	if n.AllDay {
		ev["start"] = n.Date + "T00:00:00"
		ev["duration"] = "P1D"
		ev["showWithoutTime"] = true
		ev["timeZone"] = nil
		return ev, nil
	}
	if _, err := time.Parse("15:04", n.Time); err != nil || !timeRe.MatchString(n.Time) {
		return nil, errors.New("Pick a start time, or tick All day.")
	}
	mins := n.DurationMinutes
	if mins <= 0 || mins > 24*60 {
		mins = 60
	}
	ev["start"] = n.Date + "T" + n.Time + ":00"
	ev["duration"] = fmt.Sprintf("PT%dM", mins)
	ev["showWithoutTime"] = false
	if n.TimeZone != "" {
		if _, err := time.LoadLocation(n.TimeZone); err == nil {
			ev["timeZone"] = n.TimeZone
		}
	}
	return ev, nil
}

func createEvent(ctx context.Context, cfg Config, n NewEvent) error {
	ev, err := n.jscalendar()
	if err != nil {
		return err
	}
	c := newJMAPClient(cfg.BaseURL, cfg.Token)
	sess, err := c.session(ctx)
	if err != nil {
		return err
	}
	account := sess.PrimaryAccounts[capCalendars]
	if account == "" {
		return errors.New("This plMail user has no calendar account.")
	}
	res, err := c.request(ctx, sess.APIURL, []string{capCore, capCalendars}, []invocation{
		call("CalendarEvent/set", map[string]any{"accountId": account, "create": map[string]any{"new": ev}}, "s"),
	})
	if err != nil {
		return err
	}
	var out struct {
		Created    map[string]json.RawMessage `json:"created"`
		NotCreated map[string]struct {
			Type        string `json:"type"`
			Description string `json:"description"`
		} `json:"notCreated"`
	}
	if err := res.result("s", &out); err != nil {
		return err
	}
	if nc, ok := out.NotCreated["new"]; ok {
		if nc.Description != "" {
			return fmt.Errorf("plMail did not save the event: %s", nc.Description)
		}
		return fmt.Errorf("plMail did not save the event (%s)", nc.Type)
	}
	if _, ok := out.Created["new"]; !ok {
		return errors.New("plMail did not confirm the event was saved.")
	}
	return nil
}
