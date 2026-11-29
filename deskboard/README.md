# Deskboard

A clickable Windows 11 desktop wallpaper for a student. It lists today plus the next 7 days from the calendar, the newest mail from each inbox, and has buttons for a new event and a new email. Mail and calendar come from a [plMail](https://github.com/karatektus/pl_mail) server.

![The wallpaper with sample data](docs/wallpaper.png)

## How it works

There are two parts.

- `deskboard.exe` runs in the background on the PC. It signs in to plMail with an app password, reads mail and calendar over JMAP every 2 minutes, and serves the result on `127.0.0.1:47800`.
- `wallpaper/` is a web page that Wallpaper Engine runs as the desktop background. It reads from the helper and reports clicks to it. The helper opens the browser.

| Click | What opens |
|---|---|
| An email | That conversation in plMail (`/mail/thread/{id}`) |
| "School" or "Personal" heading | That inbox in plMail |
| An event or assignment | That day in the plMail calendar (`/calendar/day/{date}`) |
| New email | plMail compose (`/compose/new`) |
| New event | A small form window; saving writes the event to plMail |

Wallpaper Engine does not pass typing to web wallpapers, so the New event form opens in a small Edge window and not on the desktop itself.

![The new event form](docs/quick-add.png)

## plMail side, once

1. Create a plMail user for the student.
2. Add the school mailbox and the Gmail mailbox to that user.
3. In Canvas, open Calendar and copy the Calendar Feed link. In plMail, subscribe to that link as a calendar and put "Canvas" in its name. Deskboard marks every event from a calendar named like that as DUE.
4. In plMail, go to Settings, App passwords, and create one named Deskboard. It is shown once.
5. Sign in to plMail in the PC's default browser and stay signed in, so links open straight to the email or day.

## Install on the PC

1. Unzip the release to a folder that will stay put, for example `C:\Deskboard`.
2. Run `deskboard.exe --install`. This registers it to start at Windows sign-in and opens the setup page. Enter the plMail address and the app password.
3. In Wallpaper Engine, open the Wallpaper Editor and create a new wallpaper from `C:\Deskboard\wallpaper\index.html`. Do this after step 2: the first run writes `wallpaper\local.js`, which is how the page finds the helper.
4. Wallpaper options: Panel side, Text size, Space for taskbar, and the background colour.

To see it with sample data and no plMail, run `deskboard.exe --demo` and open <http://127.0.0.1:47800> in a browser.

Other commands: `--setup` reopens the setup page, `--uninstall` removes the sign-in entry, `--port N` moves the helper to another port (import the wallpaper again afterwards).

## Settings

`%APPDATA%\Deskboard\config.json`. Restart the helper after editing.

| Field | Default | Meaning |
|---|---|---|
| `baseUrl`, `token` | set by the setup page | plMail address and app password |
| `refreshSeconds` | 120 | Seconds between syncs. Minimum 30. |
| `mailPerAccount` | 5 | Conversations listed per inbox |
| `daysAhead` | 7 | Days after today in the agenda |
| `assignmentCalendars` | `canvas\|assignment\|homework` | Pattern matched against calendar names; matches are shown as DUE |
| `hideCalendars` | `[]` | Calendar names to leave off |
| `accountLabels` | `{}` | Heading per mailbox, e.g. `{"kid@school.org": "School"}`. With exactly one Gmail and one other mailbox, the headings default to Personal and School. |

A log is written to `%APPDATA%\Deskboard\deskboard.log`.

## Security

- The app password sits in plain text in `config.json` inside the student's Windows profile. It can read and write that one plMail user. Revoke it in plMail if the PC is lost.
- The helper listens on `127.0.0.1` only. Every API call needs a random secret that only the wallpaper and the helper's own pages hold, so other web pages on the PC cannot read mail through it.
- The wallpaper sends a click type and an id, never a URL. The helper builds the plMail link itself.

## Limits

- The Canvas feed does not say whether work was handed in, so there is no overdue list.
- An assignment click opens the day in plMail, not the assignment page in Canvas.
- If plMail is unreachable, the wallpaper keeps the last sync and says so.

## What has and has not been tested

Tested on Linux: the Go tests run the helper against a mock plMail server written from plMail's JMAP docs, and the wallpaper, form and click handling were run in Chromium with sample data.

Not tested yet: a real plMail server, Windows itself (browser launch, sign-in entry, the Edge form window), and Wallpaper Engine.

## Build

```
go test ./...
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" -o deskboard.exe .
```

Ship `deskboard.exe` with the `wallpaper` folder beside it. Pushing a tag like `v0.1.0` makes GitHub Actions build that zip and attach it to a release.
