package backend

import (
	"slices"
	"testing"
	"time"
)

// Subscriptions checked together spread over the interval, and each then
// keeps its time.
func TestNextSlot(t *testing.T) {
	at := time.Date(2026, 12, 28, 5, 38, 57, 0, time.UTC)
	for _, mins := range []int{15, 60, 360, 1440, 7 * 1440} {
		every := time.Duration(mins) * time.Minute
		for _, n := range []int64{10, 51, 128, 1000} {
			phases := make([]int64, 0, n)
			for id := int64(80); id < 80+n; id++ {
				next := nextSlot(id, mins, at)
				if wait := next.Sub(at); wait < every/2 || wait >= every*3/2 {
					t.Fatalf("id %d, every %v: first waits %v", id, every, wait)
				}
				// The scheduler looks once a minute, so checks start late.
				if again := nextSlot(id, mins, next.Add(59*time.Second)); again.Sub(next) != every {
					t.Fatalf("id %d, every %v: then waits %v", id, every, again.Sub(next))
				}
				phases = append(phases, next.Unix()%int64(every/time.Second))
			}
			slices.Sort(phases)
			widest := phases[0] + int64(every/time.Second) - phases[n-1]
			for i := 1; i < len(phases); i++ {
				widest = max(widest, phases[i]-phases[i-1])
			}
			if fair := int64(every/time.Second)/n + 1; widest > 3*fair {
				t.Errorf("%d checks every %v leave %ds without one, evenly it is under %ds", n, every, widest, fair)
			}
		}
	}
}

func TestChangedIntervalUsesSlot(t *testing.T) {
	isolate(t)
	sub, err := UpsertSubscription("alice", "media", 1440)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	if err := MarkSubscriptionRun(sub.ID, "j1", at); err != nil {
		t.Fatal(err)
	}
	got, err := UpdateSubscription(sub.ID, 60, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := nextSlot(sub.ID, 60, at); !got.NextRun.Equal(want) {
		t.Errorf("next check %v, want %v", got.NextRun, want)
	}
}
