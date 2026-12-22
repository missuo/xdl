package backend

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// An account keeps its numeric ID when it changes its handle. The library
// stores that ID, so XDL can tell a renamed account from a new one, find it
// again when its old handle leads nowhere, and move what it holds under the
// old handle — timelines, subscriptions, history and files — to the new one.

var reBannerID = regexp.MustCompile(`/profile_banners/([0-9]+)`)

// userIDOf reads an account's ID from its saved timeline. Those saved before
// XDL kept the ID have it in the banner's URL, if the account has a banner.
func userIDOf(raw string) string {
	var doc struct {
		AccountInfo struct {
			UserID string `json:"user_id"`
			Banner string `json:"banner"`
		} `json:"account_info"`
	}
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return ""
	}
	if doc.AccountInfo.UserID != "" {
		return doc.AccountInfo.UserID
	}
	if m := reBannerID.FindStringSubmatch(doc.AccountInfo.Banner); m != nil {
		return m[1]
	}
	return ""
}

// KnownUserID is the ID the library has for a handle, "" if none.
func KnownUserID(handle string) string {
	if ensureDB() != nil {
		return ""
	}
	var id string
	_ = db.QueryRow(`SELECT user_id FROM accounts WHERE lower(username) = lower(?) AND COALESCE(user_id, '') != ''
		ORDER BY last_fetched DESC LIMIT 1`, handle).Scan(&id)
	return id
}

// FormerHandles are the other handles the library has for the account with
// this ID.
func FormerHandles(userID, handle string) ([]string, error) {
	if userID == "" {
		return nil, nil
	}
	if err := ensureDB(); err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT DISTINCT username FROM accounts WHERE user_id = ? AND lower(username) != lower(?)`, userID, handle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ResolveHandle returns the ID and the current handle of the account a
// handle stands for. knownID is the ID the library has for it, or "": when
// the handle leads nowhere, the account is looked up by it. With follow, so
// it is when the handle now belongs to someone else.
func ResolveHandle(ctx context.Context, authToken, proxy, handle, knownID string, follow bool) (userID, current string, err error) {
	s, err := getXSession(authToken, proxy)
	if err != nil {
		return "", "", err
	}
	return resolveHandle(ctx, s.lookupUser, s.lookupUserByID, handle, knownID, follow)
}

type userLookup func(ctx context.Context, key string) (*gqlUser, error)

func resolveHandle(ctx context.Context, byHandle, byID userLookup, handle, knownID string, follow bool) (string, string, error) {
	u, err := byHandle(ctx, handle)
	switch {
	case err == nil && (knownID == "" || u.RestID == knownID || !follow):
		return u.RestID, firstNonEmpty(u.screenName(), handle), nil
	case err != nil && (knownID == "" || !errors.Is(err, ErrXNotFound)):
		return "", "", err
	}
	if err == nil {
		// Someone else has the handle now.
		err = &XUnavailableError{Handle: handle, Reason: "not found"}
	}
	moved, idErr := byID(ctx, knownID)
	if idErr != nil {
		if errors.Is(idErr, ErrXUnavailable) {
			return "", "", err
		}
		return "", "", idErr
	}
	if moved.screenName() == "" {
		return "", "", err
	}
	return moved.RestID, moved.screenName(), nil
}

// RenameAccount moves what XDL holds of an account from its old handle to
// its new one, and returns how many files it moved. Timelines saved under
// both become one, which keeps posts only the old copy has.
func RenameAccount(from, to string) (files int, err error) {
	if err := ensureDB(); err != nil {
		return 0, err
	}
	if strings.EqualFold(from, to) {
		return 0, nil
	}
	if files, err = renameDownloads(from, to); err != nil {
		return files, err
	}
	if err := renameSubscriptions(from, to); err != nil {
		return files, err
	}
	// The timelines last: they are how a rename is noticed, so one that
	// failed halfway is taken up again by the next fetch.
	return files, renameTimelines(from, to)
}

func renameTimelines(from, to string) error {
	type row struct {
		id              int64
		kind, raw, name string
	}
	read := func(handle string) ([]row, error) {
		rows, err := db.Query(`SELECT id, COALESCE(media_type, 'all'), COALESCE(response_json, ''), username
			FROM accounts WHERE lower(username) = lower(?) ORDER BY last_fetched DESC`, handle)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.kind, &r.raw, &r.name); err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, rows.Err()
	}
	olds, err := read(from)
	if err != nil {
		return err
	}
	news, err := read(to)
	if err != nil {
		return err
	}
	target := map[string]row{}
	for _, r := range news {
		if _, ok := target[r.kind]; !ok {
			target[r.kind] = r
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, old := range olds {
		into, ok := target[old.kind]
		if !ok {
			raw := renameTimelineJSON(old.raw, from, to)
			if _, err := tx.Exec(`UPDATE accounts SET username = ?, response_json = ? WHERE id = ?`, to, raw, old.id); err != nil {
				return err
			}
			old.raw = raw
			target[old.kind] = old
			continue
		}
		merged, total, err := mergeTimelines(into.raw, old.raw)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE accounts SET response_json = ?, total_media = ? WHERE id = ?`, merged, total, into.id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM accounts WHERE id = ?`, old.id); err != nil {
			return err
		}
		into.raw = merged
		target[old.kind] = into
	}
	return tx.Commit()
}

func renameTimelineJSON(raw, from, to string) string {
	raw = upgradeTimelineJSON(raw)
	var t TwitterResponse
	if json.Unmarshal([]byte(raw), &t) != nil || !strings.EqualFold(t.AccountInfo.Name, from) {
		return raw
	}
	t.AccountInfo.Name = to
	b, err := json.Marshal(t)
	if err != nil {
		return raw
	}
	return string(b)
}

// mergeTimelines adds to a timeline the items only an older copy has.
func mergeTimelines(current, older string) (string, int, error) {
	var t, o TwitterResponse
	if err := json.Unmarshal([]byte(upgradeTimelineJSON(current)), &t); err != nil {
		return "", 0, err
	}
	if err := json.Unmarshal([]byte(upgradeTimelineJSON(older)), &o); err != nil {
		return "", 0, err
	}
	key := func(e TimelineEntry) string { return MediaKey(e.URL, int64(e.TweetID), e.Type) }
	have := make(map[string]bool, len(t.Timeline))
	for _, e := range t.Timeline {
		have[key(e)] = true
	}
	for _, e := range o.Timeline {
		if k := key(e); !have[k] {
			have[k] = true
			t.Timeline = append(t.Timeline, e)
		}
	}
	t.TotalURLs = len(t.Timeline)
	b, err := json.Marshal(t)
	return string(b), len(t.Timeline), err
}

// renameSubscriptions moves subscriptions to the new handle; one the new
// handle already has stays, and the old one goes.
func renameSubscriptions(from, to string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM subscriptions WHERE lower(username) = lower(?) AND timeline_type IN
		(SELECT timeline_type FROM subscriptions WHERE lower(username) = lower(?))`, from, to); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE OR IGNORE subscriptions SET username = ? WHERE lower(username) = lower(?)`, to, from); err != nil {
		return err
	}
	return tx.Commit()
}

// renameDownloads moves the files the history has for the old handle, and
// points the history at them. A file whose new name is taken stays put, as
// does everything XDL did not download.
func renameDownloads(from, to string) (int, error) {
	rows, err := db.Query(`SELECT media_key, COALESCE(path, '') FROM download_history WHERE lower(username) = lower(?)`, from)
	if err != nil {
		return 0, err
	}
	type item struct{ key, path string }
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.key, &it.path); err != nil {
			rows.Close()
			return 0, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	moved := 0
	emptied := map[string]bool{}
	for i, it := range items {
		target := renamedPath(it.path, from, to)
		if target == it.path {
			continue
		}
		_, targetErr := os.Lstat(target)
		_, sourceErr := os.Lstat(it.path)
		switch {
		case sourceErr == nil && errors.Is(targetErr, os.ErrNotExist):
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				log.Printf("rename: %v", err)
				continue
			}
			if err := os.Rename(it.path, target); err != nil {
				log.Printf("rename: %v", err)
				continue
			}
			moved++
			emptied[filepath.Dir(it.path)] = true
		case errors.Is(sourceErr, os.ErrNotExist) && targetErr == nil:
			// Moved by a rename that stopped before saving the history.
		default:
			continue
		}
		items[i].path = target
	}
	for dir := range emptied {
		removeIfEmpty(dir)
		if strings.EqualFold(filepath.Base(filepath.Dir(dir)), from) {
			removeIfEmpty(filepath.Dir(dir))
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return moved, err
	}
	defer tx.Rollback()
	for _, it := range items {
		if _, err := tx.Exec(`UPDATE download_history SET username = ?, path = ? WHERE media_key = ?`, to, it.path, it.key); err != nil {
			return moved, err
		}
	}
	return moved, tx.Commit()
}

// renamedPath is where <old>/<kind>/<old>_….jpg goes: the account's folder
// and the start of the file's name change if they are the old handle.
func renamedPath(path, from, to string) string {
	if path == "" {
		return path
	}
	kindDir, file := filepath.Split(path)
	kindDir = filepath.Clean(kindDir)
	folder := filepath.Dir(kindDir)
	if n := len(from); len(file) > n && strings.EqualFold(file[:n], from) && strings.ContainsRune("_-. ", rune(file[n])) {
		file = to + file[n:]
	}
	if strings.EqualFold(filepath.Base(folder), from) {
		folder = filepath.Join(filepath.Dir(folder), to)
	}
	return filepath.Join(folder, filepath.Base(kindDir), file)
}

// removeIfEmpty removes a folder with nothing in it but Finder's settings.
func removeIfEmpty(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 1 || len(entries) == 1 && entries[0].Name() != ".DS_Store" {
		return
	}
	if len(entries) == 1 {
		_ = os.Remove(filepath.Join(dir, ".DS_Store"))
	}
	_ = os.Remove(dir)
}
