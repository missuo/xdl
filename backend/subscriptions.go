package backend

import (
	"database/sql"
	"errors"
	"math"
	"time"
)

// Subscriptions are accounts XDL checks on a schedule, downloading what
// they posted since.

const subscriptionSchema = `
CREATE TABLE IF NOT EXISTS subscriptions (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	username       TEXT NOT NULL,
	timeline_type  TEXT NOT NULL DEFAULT 'media',
	interval_mins  INTEGER NOT NULL DEFAULT 1440,
	enabled        INTEGER NOT NULL DEFAULT 1,
	created_at     DATETIME NOT NULL,
	last_run       DATETIME,
	next_run       DATETIME NOT NULL,
	last_job       TEXT NOT NULL DEFAULT '',
	last_status    TEXT NOT NULL DEFAULT '',
	last_message   TEXT NOT NULL DEFAULT '',
	unavailable_since DATETIME,
	UNIQUE(username, timeline_type)
)`

// Subscription is one scheduled account.
type Subscription struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	TimelineType string     `json:"timeline_type"`
	IntervalMins int        `json:"interval_minutes"`
	Enabled      bool       `json:"enabled"`
	CreatedAt    time.Time  `json:"created_at"`
	LastRun      *time.Time `json:"last_run,omitempty"`
	NextRun      time.Time  `json:"next_run"`
	LastJob      string     `json:"last_job,omitempty"`
	LastStatus   string     `json:"last_status,omitempty"`
	LastMessage  string     `json:"last_message,omitempty"`
	// UnavailableSince is when checks began to find the account suspended,
	// deactivated or gone; nil while it is there.
	UnavailableSince *time.Time `json:"unavailable_since,omitempty"`
}

// StatusUnavailable is the last status of a check that found the account
// suspended, deactivated or gone.
const StatusUnavailable = "unavailable"

// ErrNoSubscription is returned for an unknown subscription.
var ErrNoSubscription = errors.New("no such subscription")

const subscriptionColumns = `id, username, timeline_type, interval_mins, enabled, created_at, last_run, next_run, last_job, last_status, last_message, unavailable_since`

func scanSubscription(row interface{ Scan(...any) error }) (Subscription, error) {
	var s Subscription
	var enabled int
	var lastRun, unavailable sql.NullTime
	err := row.Scan(&s.ID, &s.Username, &s.TimelineType, &s.IntervalMins, &enabled,
		&s.CreatedAt, &lastRun, &s.NextRun, &s.LastJob, &s.LastStatus, &s.LastMessage, &unavailable)
	if err != nil {
		return s, err
	}
	s.Enabled = enabled != 0
	if lastRun.Valid {
		t := lastRun.Time
		s.LastRun = &t
	}
	if unavailable.Valid {
		t := unavailable.Time
		s.UnavailableSince = &t
	}
	return s, nil
}

// ListSubscriptions returns every subscription, by account.
func ListSubscriptions() ([]Subscription, error) {
	if err := ensureDB(); err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT ` + subscriptionColumns + ` FROM subscriptions ORDER BY lower(username), timeline_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		s, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetSubscription returns one subscription.
func GetSubscription(id int64) (Subscription, error) {
	if err := ensureDB(); err != nil {
		return Subscription{}, err
	}
	s, err := scanSubscription(db.QueryRow(`SELECT `+subscriptionColumns+` FROM subscriptions WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNoSubscription
	}
	return s, err
}

// UpsertSubscription subscribes to an account's timeline, or changes the
// interval of an existing subscription and enables it. The first check is
// due at once.
func UpsertSubscription(username, timelineType string, intervalMins int) (Subscription, error) {
	if err := ensureDB(); err != nil {
		return Subscription{}, err
	}
	now := time.Now()
	_, err := db.Exec(`INSERT INTO subscriptions (username, timeline_type, interval_mins, enabled, created_at, next_run)
		VALUES (?, ?, ?, 1, ?, ?)
		ON CONFLICT(username, timeline_type) DO UPDATE SET interval_mins = excluded.interval_mins, enabled = 1`,
		username, timelineType, intervalMins, now, now)
	if err != nil {
		return Subscription{}, err
	}
	return scanSubscription(db.QueryRow(`SELECT `+subscriptionColumns+` FROM subscriptions
		WHERE lower(username) = lower(?) AND timeline_type = ?`, username, timelineType))
}

// UpdateSubscription changes a subscription's interval and whether it runs.
// A zero interval keeps the current one.
func UpdateSubscription(id int64, intervalMins int, enabled bool) (Subscription, error) {
	s, err := GetSubscription(id)
	if err != nil {
		return s, err
	}
	if intervalMins <= 0 {
		intervalMins = s.IntervalMins
	}
	next := s.NextRun
	if s.LastRun != nil {
		next = nextSlot(id, intervalMins, *s.LastRun)
	}
	if _, err := db.Exec(`UPDATE subscriptions SET interval_mins = ?, enabled = ?, next_run = ? WHERE id = ?`,
		intervalMins, boolInt(enabled), next, id); err != nil {
		return s, err
	}
	return GetSubscription(id)
}

// nextSlot is when a subscription checked at last is due again. Each has a
// time of its own within the interval, so that accounts subscribed to
// together, or checked together when XDL starts, spread out over the day
// (or hour, or week) instead of all being due at once ever after.
//
// The slots follow the golden ratio, which spreads consecutive ids evenly
// however many there are. The first slot after a check outside it comes
// half an interval to one and a half later; from then on, one interval.
func nextSlot(id int64, intervalMins int, last time.Time) time.Time {
	every := int64(intervalMins) * 60
	if every <= 0 {
		return last
	}
	_, frac := math.Modf(float64(id) * (math.Phi - 1))
	slot := int64(frac * float64(every))
	earliest := last.Unix() + every/2
	wait := ((slot-earliest)%every + every) % every
	return time.Unix(earliest+wait, 0)
}

// MarkSubscriptionRun records that a check started as job jobID and when the
// next one is due.
func MarkSubscriptionRun(id int64, jobID string, at time.Time) error {
	sub, err := GetSubscription(id)
	if err != nil {
		return err
	}
	next := nextSlot(id, sub.IntervalMins, at)
	_, err = db.Exec(`UPDATE subscriptions SET last_run = ?, next_run = ?, last_job = ?, last_status = 'running',
		last_message = '' WHERE id = ?`, at, next, jobID, id)
	return err
}

// RunOutcome is how a subscription's check ended.
type RunOutcome struct {
	Status  string // the job's state, or StatusUnavailable
	Message string
	// Retry, when non-zero, brings the next check forward to then, when
	// it is sooner.
	Retry time.Time
}

// FinishSubscriptionRun records how the check of job jobID ended. A check
// that finds the account unavailable marks when that began, if it is new,
// and puts the next check off (see unavailableInterval); one that succeeds
// clears the mark.
func FinishSubscriptionRun(jobID string, out RunOutcome) error {
	if err := ensureDB(); err != nil || jobID == "" {
		return err
	}
	rows, err := db.Query(`SELECT `+subscriptionColumns+` FROM subscriptions WHERE last_job = ?`, jobID)
	if err != nil {
		return err
	}
	var subs []Subscription
	for rows.Next() {
		if s, err := scanSubscription(rows); err == nil {
			subs = append(subs, s)
		}
	}
	rows.Close()
	now := time.Now()
	for _, s := range subs {
		next, since := s.NextRun, s.UnavailableSince
		switch out.Status {
		case StatusUnavailable:
			if since == nil {
				since = &now
			}
			from := now
			if s.LastRun != nil {
				from = *s.LastRun
			}
			if later := from.Add(unavailableInterval(now.Sub(*since), s.IntervalMins)); later.After(next) {
				next = later
			}
		case "done":
			since = nil
		}
		if !out.Retry.IsZero() && next.After(out.Retry) {
			next = out.Retry
		}
		var sinceArg any
		if since != nil {
			sinceArg = *since
		}
		if _, err := db.Exec(`UPDATE subscriptions SET last_status = ?, last_message = ?, next_run = ?, unavailable_since = ?
			WHERE id = ?`, out.Status, out.Message, next, sinceArg, s.ID); err != nil {
			return err
		}
	}
	return nil
}

// unavailableInterval is how long to wait between checks of an account
// that has been unavailable for gone: at least a day, and at least a week
// once it has been gone for a week, since it may never come back.
func unavailableInterval(gone time.Duration, intervalMins int) time.Duration {
	every := time.Duration(intervalMins) * time.Minute
	floor := 24 * time.Hour
	if gone >= 7*24*time.Hour {
		floor = 7 * 24 * time.Hour
	}
	return max(every, floor)
}

// DeleteSubscription unsubscribes.
func DeleteSubscription(id int64) error {
	if err := ensureDB(); err != nil {
		return err
	}
	res, err := db.Exec(`DELETE FROM subscriptions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSubscription
	}
	return nil
}

// DueSubscriptions returns the enabled subscriptions due at now.
func DueSubscriptions(now time.Time) ([]Subscription, error) {
	all, err := ListSubscriptions()
	if err != nil {
		return nil, err
	}
	var due []Subscription
	for _, s := range all {
		if s.Enabled && !s.NextRun.After(now) {
			due = append(due, s)
		}
	}
	return due, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
