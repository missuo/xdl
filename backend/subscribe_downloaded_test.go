package backend

import (
	"slices"
	"testing"
)

func TestSubscribeDownloaded(t *testing.T) {
	isolate(t)
	save := func(user, timeline string) {
		t.Helper()
		if err := SaveAccountWithStatus(user, user, "", 1, `{}`, timeline, "", true); err != nil {
			t.Fatal(err)
		}
	}
	save("Alice", "media")
	save("alice", "all") // the same timeline, as an older version saved it
	save("bob", "all")
	save("carol", "tweets")
	save("carol", "likes")
	save("fetched_only", "media")
	save("paused", "media")
	save("weekly", "tweets")
	save("bookmarks", "bookmarks")
	var records []DownloadRecord
	// liked_author's post came from someone's likes.
	for _, user := range []string{"alice", "bob", "carol", "paused", "weekly", "liked_author"} {
		records = append(records, DownloadRecord{Key: "photo:" + user, Username: user})
	}
	if err := RecordDownloads(records); err != nil {
		t.Fatal(err)
	}
	paused, err := UpsertSubscription("Paused", "media", 60)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateSubscription(paused.ID, 0, false); err != nil {
		t.Fatal(err)
	}
	if _, err := UpsertSubscription("weekly", "media", 10080); err != nil {
		t.Fatal(err)
	}

	subs, err := SubscribeDownloaded(1440)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range subs {
		got = append(got, s.Username+"/"+s.TimelineType)
		if !s.Enabled || s.IntervalMins != 1440 {
			t.Errorf("@%s: enabled %v, every %d minutes", s.Username, s.Enabled, s.IntervalMins)
		}
	}
	if want := []string{"Alice/media", "bob/media", "carol/tweets"}; !slices.Equal(got, want) {
		t.Errorf("subscribed to %v, want %v", got, want)
	}
	if s, err := GetSubscription(paused.ID); err != nil || s.Enabled || s.IntervalMins != 60 {
		t.Errorf("the paused subscription changed: %+v, %v", s, err)
	}
	if again, err := SubscribeDownloaded(1440); err != nil || len(again) != 0 {
		t.Errorf("a second time subscribed to %v, %v", again, err)
	}
	if all, _ := ListSubscriptions(); len(all) != 5 {
		t.Errorf("%d subscriptions, want 5", len(all))
	}
}
