package scaling

import (
	"testing"
	"time"

	platformv1alpha1 "github.com/yekbi9m67e/tide-operator/api/v1alpha1"
)

func overnight() platformv1alpha1.ScalingWindow {
	return platformv1alpha1.ScalingWindow{
		Name:     "night-batch",
		Days:     []string{"wed"},
		Start:    "22:00",
		End:      "06:00",
		Replicas: 5,
	}
}

func TestOvernightWindowCoversBothSidesOfMidnight(t *testing.T) {
	windows := compile(t, overnight())
	cases := map[string]struct {
		when time.Time
		want int32
	}{
		"before start":       {at(time.Wednesday, 21, 59), 1},
		"after start":        {at(time.Wednesday, 23, 0), 5},
		"just past midnight": {at(time.Thursday, 0, 0), 5},
		"before end":         {at(time.Thursday, 5, 59), 5},
		"at end":             {at(time.Thursday, 6, 0), 1},
		"later same day":     {at(time.Thursday, 23, 0), 1},
		"day before":         {at(time.Tuesday, 23, 0), 1},
	}
	for name, tc := range cases {
		got := Resolve(windows, 1, tc.when)
		if got.Replicas != tc.want {
			t.Errorf("%s (%s): got %d, want %d", name, tc.when.Format(time.RFC1123), got.Replicas, tc.want)
		}
	}
}

func TestOvernightWindowNameReported(t *testing.T) {
	windows := compile(t, overnight())
	if got := Resolve(windows, 1, at(time.Thursday, 3, 0)); got.Window != "night-batch" {
		t.Fatalf("got window %q, want night-batch", got.Window)
	}
}

func TestOvernightTransitionHitsBothEdges(t *testing.T) {
	windows := compile(t, overnight())
	if got := NextTransition(windows, at(time.Wednesday, 21, 0)); got != time.Hour {
		t.Fatalf("before opening: got %s, want 1h", got)
	}
	if got := NextTransition(windows, at(time.Wednesday, 23, 0)); got != 7*time.Hour {
		t.Fatalf("after opening: got %s, want 7h", got)
	}
	if got := NextTransition(windows, at(time.Thursday, 5, 0)); got != time.Hour {
		t.Fatalf("before closing: got %s, want 1h", got)
	}
	const week = 7 * 24 * time.Hour
	if got := NextTransition(windows, at(time.Thursday, 6, 0)); got != week-8*time.Hour {
		t.Fatalf("after closing: got %s, want %s", got, week-8*time.Hour)
	}
}

func TestOvernightWindowRanksWithDaytimeWindows(t *testing.T) {
	batch := overnight()
	batch.Replicas = 8
	day := platformv1alpha1.ScalingWindow{
		Name:     "thursday-day",
		Days:     []string{"thu"},
		Start:    "00:00",
		End:      "23:59",
		Replicas: 3,
	}
	windows := compile(t, day, batch)
	if got := Resolve(windows, 1, at(time.Thursday, 4, 0)); got.Replicas != 8 || got.Window != "night-batch" {
		t.Fatalf("got %+v, want 8 from night-batch", got)
	}
	if got := Resolve(windows, 1, at(time.Thursday, 12, 0)); got.Replicas != 3 || got.Window != "thursday-day" {
		t.Fatalf("got %+v, want 3 from thursday-day", got)
	}
}
