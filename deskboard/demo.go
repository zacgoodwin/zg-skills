package main

import "time"

// demoState is sample data for trying the wallpaper before plMail is set up.
func demoState(now time.Time, daysAhead int) *State {
	day := startOfDay(now)
	at := func(d, h, m int) time.Time {
		return day.AddDate(0, 0, d).Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	ev := func(id string, d, h, m, mins int, title, cal, color string, assignment, allDay bool, loc string) Event {
		s := at(d, h, m)
		return Event{ID: id, Date: s.Format("2006-01-02"), Title: title, Start: s, End: s.Add(time.Duration(mins) * time.Minute),
			AllDay: allDay, Assignment: assignment, Calendar: cal, Color: color, Location: loc}
	}
	mail := func(id string, minsAgo int, from, subject, preview string, unread bool) MailItem {
		return MailItem{ThreadID: id, From: from, Subject: subject, Preview: preview, ReceivedAt: now.Add(-time.Duration(minsAgo) * time.Minute), Unread: unread}
	}
	return &State{
		Configured: true, Demo: true, UpdatedAt: &now, DaysAhead: daysAhead,
		Mail: []MailAccount{
			{AccountID: "1", Label: "School", Address: "student@school.example", Unread: 2, Items: []MailItem{
				mail("101", 18, "Ms. Alvarez", "Lab report rubric attached", "Here is the rubric for Friday's lab report. Note the change to the analysis section.", true),
				mail("102", 95, "Counseling Office", "Course selection opens Monday", "Course requests for next year open Monday at 8am. Bring your signed form to", true),
				mail("103", 60*26, "Coach Bennett", "Saturday meet: bus leaves 6:45", "Bus leaves from the north lot at 6:45 sharp. Bring your uniform and a water bottle.", false),
				mail("104", 60*50, "Canvas", "Graded: Unit 4 quiz", "Your submission for Unit 4 quiz has been graded.", false),
			}},
			{AccountID: "2", Label: "Personal", Address: "student@gmail.com", Unread: 1, Items: []MailItem{
				mail("201", 42, "Grandma", "Sunday dinner", "Are you coming over Sunday? Let me know if you want the lemon cake again.", true),
				mail("202", 60*7, "Driving School", "Lesson confirmed", "Your lesson is confirmed for Thursday at 4:30pm. Please bring your permit.", false),
				mail("203", 60*31, "Library", "Hold ready for pickup", "The item you requested is ready for pickup at the front desk until", false),
			}},
		},
		Events: []Event{
			ev("1", 0, 0, 0, 0, "History essay outline", "Canvas", "#e5484d", true, true, ""),
			ev("2", 0, 15, 30, 90, "Track practice", "Personal", "#3e63dd", false, false, "Field house"),
			ev("3", 0, 23, 59, 0, "Chem: stoichiometry problem set", "Canvas", "#e5484d", true, false, ""),
			ev("4", 1, 8, 0, 50, "Math test: chapter 6", "School", "#f5a524", false, false, "Room 214"),
			ev("5", 1, 23, 59, 0, "Spanish vocab quiz (online)", "Canvas", "#e5484d", true, false, ""),
			ev("6", 2, 16, 30, 60, "Driving lesson", "Personal", "#3e63dd", false, false, ""),
			ev("7", 4, 23, 59, 0, "Lab report: reaction rates", "Canvas", "#e5484d", true, false, ""),
			ev("8", 5, 6, 45, 480, "Track meet", "Personal", "#3e63dd", false, false, "Bus from north lot"),
			ev("9", 6, 17, 0, 120, "Dinner at Grandma's", "Personal", "#3e63dd", false, false, ""),
		},
		Calendars: []Calendar{
			{ID: "1", Name: "Personal", Color: "#3e63dd", IsDefault: true, Writable: true},
			{ID: "2", Name: "School", Color: "#f5a524", Writable: true},
			{ID: "3", Name: "Canvas", Color: "#e5484d", Writable: false},
		},
	}
}
