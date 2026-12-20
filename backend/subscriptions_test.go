package backend

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnavailableError(t *testing.T) {
	var err error = &XUnavailableError{Handle: "alice", Reason: "suspended"}
	wrapped := fmt.Errorf("fetching: %w", err)
	if !errors.Is(wrapped, ErrXUnavailable) || errors.Is(wrapped, ErrXNotFound) {
		t.Errorf("suspended: Is(ErrXUnavailable) %v, Is(ErrXNotFound) %v",
			errors.Is(wrapped, ErrXUnavailable), errors.Is(wrapped, ErrXNotFound))
	}
	if err.Error() != "@alice is suspended" {
		t.Errorf("message %q", err)
	}
	gone := &XUnavailableError{Handle: "bob", Reason: "not found"}
	if !errors.Is(gone, ErrXUnavailable) || !errors.Is(gone, ErrXNotFound) {
		t.Error("a missing account should match ErrXUnavailable and ErrXNotFound")
	}
}

// A check that finds the account unavailable marks when that began and
// puts the next check off, without the hour's retry of other failures; a
// check that succeeds clears the mark.
func TestSubscriptionUnavailable(t *testing.T) {
	isolate(t)
	sub, err := UpsertSubscription("alice", "media", 60)
	if err != nil {
		t.Fatal(err)
	}
	run := func(job string) time.Time {
		t.Helper()
		at := time.Now()
		if err := MarkSubscriptionRun(sub.ID, job, at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	get := func() Subscription {
		t.Helper()
		s, err := GetSubscription(sub.ID)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	at := run("j1")
	if err := FinishSubscriptionRun("j1", RunOutcome{Status: StatusUnavailable, Message: "@alice is suspended"}); err != nil {
		t.Fatal(err)
	}
	s := get()
	if s.LastStatus != StatusUnavailable || s.UnavailableSince == nil {
		t.Fatalf("after the first unavailable check: status %q, since %v", s.LastStatus, s.UnavailableSince)
	}
	first := *s.UnavailableSince
	if want := at.Add(24 * time.Hour); s.NextRun.Before(want.Add(-time.Second)) {
		t.Errorf("next check %v, want a day after the check (%v), not the hourly interval", s.NextRun, want)
	}

	run("j2")
	if err := FinishSubscriptionRun("j2", RunOutcome{Status: StatusUnavailable, Message: "@alice is suspended"}); err != nil {
		t.Fatal(err)
	}
	if s := get(); s.UnavailableSince == nil || !s.UnavailableSince.Equal(first) {
		t.Errorf("a second unavailable check moved the mark from %v to %v", first, s.UnavailableSince)
	}

	// A network failure keeps the mark: the account was not seen.
	run("j3")
	if err := FinishSubscriptionRun("j3", RunOutcome{Status: "failed", Message: "timeout", Retry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if s := get(); s.UnavailableSince == nil {
		t.Error("a network failure cleared the mark")
	}

	run("j4")
	if err := FinishSubscriptionRun("j4", RunOutcome{Status: "done", Message: "2 new"}); err != nil {
		t.Fatal(err)
	}
	if s := get(); s.UnavailableSince != nil || s.LastStatus != "done" {
		t.Errorf("after a check that succeeded: status %q, since %v", s.LastStatus, s.UnavailableSince)
	}
}

func TestUnavailableInterval(t *testing.T) {
	day, week := 24*time.Hour, 7*24*time.Hour
	for _, c := range []struct {
		gone     time.Duration
		mins     int
		interval time.Duration
	}{
		{0, 60, day},
		{3 * day, 60, day},
		{week, 60, week},
		{0, 2 * 24 * 60, 2 * day},
		{30 * day, 14 * 24 * 60, 2 * week},
	} {
		if got := unavailableInterval(c.gone, c.mins); got != c.interval {
			t.Errorf("unavailableInterval(%v, %d) = %v, want %v", c.gone, c.mins, got, c.interval)
		}
	}
}

// A library from before subscriptions tracked unavailable accounts gains
// the column without losing its subscriptions.
func TestSubscriptionsGainColumn(t *testing.T) {
	isolate(t)
	path := GetDBPath()
	if err := mkdirFor(path); err != nil {
		t.Fatal(err)
	}
	conn, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE subscriptions (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL,
			timeline_type TEXT NOT NULL DEFAULT 'media', interval_mins INTEGER NOT NULL DEFAULT 1440,
			enabled INTEGER NOT NULL DEFAULT 1, created_at DATETIME NOT NULL, last_run DATETIME,
			next_run DATETIME NOT NULL, last_job TEXT NOT NULL DEFAULT '', last_status TEXT NOT NULL DEFAULT '',
			last_message TEXT NOT NULL DEFAULT '', UNIQUE(username, timeline_type))`,
		`INSERT INTO subscriptions (username, created_at, next_run) VALUES ('alice', '2026-12-01 08:00:00', '2026-12-02 08:00:00')`,
	} {
		if _, err := conn.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	conn.Close()
	subs, err := ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Username != "alice" || subs[0].UnavailableSince != nil {
		t.Fatalf("subscriptions %+v", subs)
	}
}

func mkdirFor(path string) error {
	return os.MkdirAll(filepath.Dir(path), 0o755)
}
