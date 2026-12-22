package backend

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func savedJSON(t *testing.T, info AccountInfo, ids ...int64) string {
	t.Helper()
	r := TwitterResponse{AccountInfo: info, TotalURLs: len(ids), Completed: true}
	for _, id := range ids {
		r.Timeline = append(r.Timeline, TimelineEntry{TweetID: TweetIDString(id), Type: "text"})
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestResolveHandle(t *testing.T) {
	user := func(id, handle string) *gqlUser {
		u := &gqlUser{RestID: id}
		u.Core.ScreenName = handle
		return u
	}
	handles := map[string]*gqlUser{"new": user("1", "New"), "taken": user("2", "taken")}
	ids := map[string]*gqlUser{"1": user("1", "New")}
	in := func(m map[string]*gqlUser) userLookup {
		return func(_ context.Context, key string) (*gqlUser, error) {
			if key == "banned" {
				return nil, &XUnavailableError{Handle: key, Reason: "suspended"}
			}
			if u := m[key]; u != nil {
				return u, nil
			}
			return nil, &XUnavailableError{Handle: key, Reason: "not found"}
		}
	}
	for _, c := range []struct {
		handle, known string
		follow        bool
		want          string
		err           error
	}{
		{"new", "", false, "New", nil},
		{"new", "1", true, "New", nil},
		{"old", "1", false, "New", nil},
		{"old", "", true, "", ErrXNotFound},
		{"old", "9", true, "", ErrXNotFound},       // the account is gone too
		{"taken", "1", true, "New", nil},           // a subscription follows the account
		{"taken", "1", false, "taken", nil},        // a typed handle is meant as it is
		{"banned", "1", true, "", ErrXUnavailable}, // suspended, not renamed
	} {
		_, got, err := resolveHandle(context.Background(), in(handles), in(ids), c.handle, c.known, c.follow)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%+v: got %q, %v", c, got, err)
		}
	}
}

func TestRenameAccount(t *testing.T) {
	home := isolate(t)
	pics := filepath.Join(home, "Pictures")
	write := func(rel, content string) string {
		t.Helper()
		p := filepath.Join(pics, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// The old copy knows the ID by its banner only, and has a post since
	// deleted; its likes were never fetched under the new handle.
	banner := AccountInfo{Name: "old", Banner: "https://pbs.twimg.com/profile_banners/42/1"}
	check(SaveAccountWithStatus("old", "O", "", 2, savedJSON(t, banner, 1, 2), "media", "", true))
	check(SaveAccountWithStatus("old", "O", "", 1, savedJSON(t, banner, 7), "tweets", "", true))
	check(SaveAccountWithStatus("new", "O", "", 2, savedJSON(t, AccountInfo{Name: "new", UserID: "42"}, 3, 2), "media", "", true))
	check(SaveAccountWithStatus("other", "X", "", 1, savedJSON(t, AccountInfo{Name: "other", UserID: "43"}, 9), "media", "", true))

	a := write("old/images/old_1.jpg", "a")
	b := write("old/images/old_2.jpg", "b")
	write("new/images/new_2.jpg", "already there")
	c := write("old/videos/old_3.mp4", "c")
	write("old/videos/.DS_Store", "")
	check(RecordDownloads([]DownloadRecord{
		{Key: "photo:a", Username: "old", Path: a}, {Key: "photo:b", Username: "old", Path: b},
		{Key: "video:c", Username: "old", Path: c}, {Key: "photo:gone", Username: "old", Path: filepath.Join(pics, "old", "images", "old_9.jpg")},
	}))
	for _, s := range [][2]string{{"old", "media"}, {"new", "media"}, {"old", "tweets"}} {
		_, err := UpsertSubscription(s[0], s[1], 60)
		check(err)
	}

	if got := KnownUserID("OLD"); got != "42" {
		t.Fatalf("KnownUserID = %q", got)
	}
	former, err := FormerHandles("42", "new")
	check(err)
	if len(former) != 1 || former[0] != "old" {
		t.Fatalf("former handles %v", former)
	}
	files, err := RenameAccount("old", "new")
	check(err)
	if files != 2 {
		t.Errorf("moved %d files, want 2", files)
	}

	media, err := GetAccountByUsernameAndMediaType("new", "media")
	check(err)
	if media.TotalMedia != 3 {
		t.Errorf("the merged timeline has %d items, want 3", media.TotalMedia)
	}
	tweets, err := GetAccountByUsernameAndMediaType("new", "tweets")
	check(err)
	var doc TwitterResponse
	check(json.Unmarshal([]byte(tweets.ResponseJSON), &doc))
	if doc.AccountInfo.Name != "new" {
		t.Errorf("the saved timeline still names @%s", doc.AccountInfo.Name)
	}
	if former, _ := FormerHandles("42", "new"); len(former) != 0 {
		t.Errorf("former handles after the rename: %v", former)
	}
	if all, _ := GetAllAccounts(); len(all) != 3 {
		t.Errorf("the library has %d rows, want 3", len(all))
	}

	subs, err := ListSubscriptions()
	check(err)
	if len(subs) != 2 || subs[0].Username != "new" || subs[1].Username != "new" {
		t.Errorf("subscriptions %+v", subs)
	}

	paths, err := DownloadedPaths([]string{"photo:a", "photo:b", "video:c", "photo:gone"})
	check(err)
	for key, want := range map[string]string{
		"photo:a": filepath.Join(pics, "new", "images", "new_1.jpg"),
		"photo:b": b, // its new name was taken
		"video:c": filepath.Join(pics, "new", "videos", "new_3.mp4"),
	} {
		if paths[key] != want {
			t.Errorf("%s is at %s, want %s", key, paths[key], want)
		}
		if _, err := os.Stat(want); err != nil {
			t.Error(err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(pics, "new", "images", "new_2.jpg")); string(data) != "already there" {
		t.Error("a file was overwritten")
	}
	if _, err := os.Stat(filepath.Join(pics, "old", "videos")); !errors.Is(err, os.ErrNotExist) {
		t.Error("the emptied folder is still there")
	}
}

func TestRenamedPath(t *testing.T) {
	for in, want := range map[string]string{
		"/p/old/images/old_1.jpg":    "/p/new/images/new_1.jpg",
		"/p/Old/images/OLD_1.jpg":    "/p/new/images/new_1.jpg",
		"/p/2026/images/old_1.jpg":   "/p/2026/images/new_1.jpg",
		"/p/older/images/older1.jpg": "/p/older/images/older1.jpg",
		"/old/x/images/1.jpg":        "/old/x/images/1.jpg",
		"":                           "",
	} {
		if got := renamedPath(filepath.FromSlash(in), "old", "new"); got != filepath.FromSlash(want) {
			t.Errorf("renamedPath(%q) = %q, want %q", in, got, want)
		}
	}
}
