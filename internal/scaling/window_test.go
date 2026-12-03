package scaling

import (
	"testing"
	"time"

	platformv1alpha1 "github.com/yekbi9m67e/tide-operator/api/v1alpha1"
)

func at(day time.Weekday, hour, minute int) time.Time {
	// 2026-12-07 is a Monday; Monday is offset 0 and Sunday is 6.
	offset := (int(day) + 6) % 7
	return time.Date(2026, time.December, 7+offset, hour, minute, 0, 0, time.UTC)
}

func compile(t *testing.T, specs ...platformv1alpha1.ScalingWindow) []Window {
	t.Helper()
	windows, err := Compile(specs)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return windows
}

func businessHours() platformv1alpha1.ScalingWindow {
	return platformv1alpha1.ScalingWindow{
		Name:     "business-hours",
		Days:     []string{"weekdays"},
		Start:    "09:00",
		End:      "17:00",
		Replicas: 3,
	}
}

func TestResolveInsideWindow(t *testing.T) {
	windows := compile(t, businessHours())
	got := Resolve(windows, 1, at(time.Monday, 10, 0))
	if got.Replicas != 3 || got.Window != "business-hours" {
		t.Fatalf("got %+v, want 3 from business-hours", got)
	}
}

func TestResolveOutsideWindow(t *testing.T) {
	windows := compile(t, businessHours())
	for _, when := range []time.Time{
		at(time.Monday, 8, 59),
		at(time.Monday, 17, 0),
		at(time.Sunday, 10, 0),
	} {
		if got := Resolve(windows, 1, when); got.Replicas != 1 || got.Window != "" {
			t.Fatalf("%s: got %+v, want fallback", when, got)
		}
	}
}

func TestResolveHighestCountWins(t *testing.T) {
	freeze := platformv1alpha1.ScalingWindow{
		Name:     "release-freeze",
		Days:     []string{"mon"},
		Start:    "09:00",
		End:      "11:00",
		Replicas: 6,
	}
	windows := compile(t, businessHours(), freeze)
	if got := Resolve(windows, 1, at(time.Monday, 10, 0)); got.Replicas != 6 || got.Window != "release-freeze" {
		t.Fatalf("got %+v, want 6 from release-freeze", got)
	}
	if got := Resolve(windows, 1, at(time.Monday, 12, 0)); got.Replicas != 3 {
		t.Fatalf("got %+v, want 3 from business-hours", got)
	}
}

func TestResolveTieIsStable(t *testing.T) {
	second := businessHours()
	second.Name = "zebra"
	first := businessHours()
	first.Name = "alpha"
	forward := compile(t, second, first)
	backward := compile(t, first, second)
	if got := Resolve(forward, 1, at(time.Monday, 10, 0)); got.Window != "alpha" {
		t.Fatalf("forward order resolved to %q", got.Window)
	}
	if got := Resolve(backward, 1, at(time.Monday, 10, 0)); got.Window != "alpha" {
		t.Fatalf("backward order resolved to %q", got.Window)
	}
}

func TestCompileRejectsBadWindows(t *testing.T) {
	cases := map[string]platformv1alpha1.ScalingWindow{
		"unknown day": {Days: []string{"funday"}, Start: "09:00", End: "10:00", Replicas: 1},
		"no days":     {Start: "09:00", End: "10:00", Replicas: 1},
		"bad clock":   {Days: []string{"mon"}, Start: "9:00", End: "10:00", Replicas: 1},
		"equal":       {Days: []string{"mon"}, Start: "09:00", End: "09:00", Replicas: 1},
		"reversed":    {Days: []string{"mon"}, Start: "17:00", End: "09:00", Replicas: 1},
		"negative":    {Days: []string{"mon"}, Start: "09:00", End: "10:00", Replicas: -1},
	}
	for name, spec := range cases {
		if _, err := Compile([]platformv1alpha1.ScalingWindow{spec}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestCompileDefaultsName(t *testing.T) {
	windows := compile(t, platformv1alpha1.ScalingWindow{
		Days: []string{"daily"}, Start: "00:00", End: "24:00", Replicas: 2,
	})
	if windows[0].Name != "window-0" {
		t.Fatalf("got name %q", windows[0].Name)
	}
}

func TestNextTransition(t *testing.T) {
	windows := compile(t, businessHours())
	if got := NextTransition(windows, at(time.Monday, 8, 30)); got != 30*time.Minute {
		t.Fatalf("before opening: got %s, want 30m", got)
	}
	if got := NextTransition(windows, at(time.Monday, 10, 0)); got != 7*time.Hour {
		t.Fatalf("inside window: got %s, want 7h", got)
	}
	if got := NextTransition(windows, at(time.Friday, 18, 0)); got != 63*time.Hour {
		t.Fatalf("after friday close: got %s, want 63h", got)
	}
	if got := NextTransition(nil, at(time.Monday, 10, 0)); got != Horizon {
		t.Fatalf("no windows: got %s, want horizon", got)
	}
}
