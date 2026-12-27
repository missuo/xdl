package backend

import "time"

// DownloadedAccount is an account with downloads and one of its timelines
// in the library.
type DownloadedAccount struct {
	Username     string `json:"username"`
	TimelineType string `json:"timeline_type"`
}

// DownloadedUnsubscribed lists the accounts XDL downloaded from that have
// no subscription, not even a paused one, once per timeline the library
// has of them.
//
// The history alone does not say whom to subscribe to: what came from
// likes and bookmarks is there under its author. So the account must be in
// the library too, and its likes don't count.
func DownloadedUnsubscribed() ([]DownloadedAccount, error) {
	if err := ensureDB(); err != nil {
		return nil, err
	}
	// "all" is how the library names the media timeline of older versions.
	rows, err := db.Query(`
		SELECT MIN(username), CASE COALESCE(media_type, 'all') WHEN 'all' THEN 'media' ELSE media_type END AS timeline
		FROM accounts
		WHERE COALESCE(media_type, 'all') IN ('all', 'media', 'timeline', 'tweets', 'with_replies')
			AND lower(username) IN (SELECT lower(username) FROM download_history)
			AND lower(username) NOT IN (SELECT lower(username) FROM subscriptions)
		GROUP BY lower(username), timeline
		ORDER BY lower(username), timeline`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DownloadedAccount
	for rows.Next() {
		var a DownloadedAccount
		if err := rows.Scan(&a.Username, &a.TimelineType); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SubscribeDownloaded subscribes to every account DownloadedUnsubscribed
// lists, all or none, and returns the new subscriptions. Their first check
// is due at once; existing subscriptions stay as they are.
func SubscribeDownloaded(intervalMins int) ([]Subscription, error) {
	accounts, err := DownloadedUnsubscribed()
	if err != nil || len(accounts) == 0 {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := time.Now()
	var out []Subscription
	for _, a := range accounts {
		res, err := tx.Exec(`INSERT OR IGNORE INTO subscriptions
			(username, timeline_type, interval_mins, enabled, created_at, next_run) VALUES (?, ?, ?, 1, ?, ?)`,
			a.Username, a.TimelineType, intervalMins, now, now)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue // subscribed meanwhile
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		s, err := scanSubscription(tx.QueryRow(`SELECT `+subscriptionColumns+` FROM subscriptions WHERE id = ?`, id))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, tx.Commit()
}
