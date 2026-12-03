// Package scaling turns declarative scaling windows into a replica count for
// a point in time. It has no Kubernetes dependencies beyond the API types so
// the resolution rules can be tested without a cluster.
package scaling

import (
	"fmt"
	"sort"
	"strings"
	"time"

	platformv1alpha1 "github.com/yekbi9m67e/tide-operator/api/v1alpha1"
)

const (
	minutesPerDay = 24 * 60
	// Horizon bounds how far ahead NextTransition looks.
	Horizon = 7 * 24 * time.Hour
)

var dayNames = map[string]time.Weekday{
	"sun": time.Sunday,
	"mon": time.Monday,
	"tue": time.Tuesday,
	"wed": time.Wednesday,
	"thu": time.Thursday,
	"fri": time.Friday,
	"sat": time.Saturday,
}

// Window is a compiled ScalingWindow with clocks resolved to day offsets.
type Window struct {
	Name     string
	Days     map[time.Weekday]bool
	Start    time.Duration
	End      time.Duration
	Replicas int32
}

// Target is the outcome of resolving windows for an instant.
type Target struct {
	Replicas int32
	Window   string
}

// Compile validates specs and resolves their day and clock syntax. An end
// clock before the start clock means the window runs past midnight.
func Compile(specs []platformv1alpha1.ScalingWindow) ([]Window, error) {
	windows := make([]Window, 0, len(specs))
	for i, spec := range specs {
		name := spec.Name
		if name == "" {
			name = fmt.Sprintf("window-%d", i)
		}
		days, err := parseDays(spec.Days)
		if err != nil {
			return nil, fmt.Errorf("window %q: %w", name, err)
		}
		start, err := parseClock(spec.Start)
		if err != nil {
			return nil, fmt.Errorf("window %q: start: %w", name, err)
		}
		end, err := parseClock(spec.End)
		if err != nil {
			return nil, fmt.Errorf("window %q: end: %w", name, err)
		}
		switch {
		case spec.Replicas < 0:
			return nil, fmt.Errorf("window %q: replicas must not be negative", name)
		case start == end:
			return nil, fmt.Errorf("window %q: start and end are equal", name)
		}
		windows = append(windows, Window{
			Name:     name,
			Days:     days,
			Start:    start,
			End:      end,
			Replicas: spec.Replicas,
		})
	}
	return windows, nil
}

func parseDays(values []string) (map[time.Weekday]bool, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("no days given")
	}
	days := make(map[time.Weekday]bool, len(values))
	for _, value := range values {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "daily":
			for day := time.Sunday; day <= time.Saturday; day++ {
				days[day] = true
			}
		case "weekdays":
			for day := time.Monday; day <= time.Friday; day++ {
				days[day] = true
			}
		case "weekends":
			days[time.Saturday] = true
			days[time.Sunday] = true
		default:
			day, ok := dayNames[strings.ToLower(strings.TrimSpace(value))]
			if !ok {
				return nil, fmt.Errorf("unknown day %q", value)
			}
			days[day] = true
		}
	}
	return days, nil
}

func parseClock(value string) (time.Duration, error) {
	if value == "24:00" {
		return minutesPerDay * time.Minute, nil
	}
	if len(value) != 5 {
		return 0, fmt.Errorf("want padded HH:MM, got %q", value)
	}
	parsed, err := time.Parse("15:04", value)
	if err != nil {
		return 0, fmt.Errorf("want HH:MM, got %q", value)
	}
	return time.Duration(parsed.Hour())*time.Hour + time.Duration(parsed.Minute())*time.Minute, nil
}

// Resolve returns the highest replica count among open windows, or fallback
// when none is open. Ties resolve to the earlier window name for stability.
func Resolve(windows []Window, fallback int32, now time.Time) Target {
	ordered := make([]Window, len(windows))
	copy(ordered, windows)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Replicas != ordered[j].Replicas {
			return ordered[i].Replicas > ordered[j].Replicas
		}
		return ordered[i].Name < ordered[j].Name
	})

	at := time.Duration(now.Hour())*time.Hour + time.Duration(now.Minute())*time.Minute
	for _, window := range ordered {
		if window.activeWithin(now.Weekday(), at) {
			return Target{Replicas: window.Replicas, Window: window.Name}
		}
	}
	return Target{Replicas: fallback}
}

// NextTransition reports how long until a window opens or closes. Callers use
// it as a requeue interval; it never returns zero or more than Horizon.
func NextTransition(windows []Window, now time.Time) time.Duration {
	next := Horizon
	for _, window := range windows {
		for offset := 0; offset <= 7; offset++ {
			day := now.AddDate(0, 0, offset)
			midnight := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, now.Location())
			if window.Days[day.Weekday()] {
				next = closer(next, midnight.Add(window.Start), now)
				if !window.wraps() {
					next = closer(next, midnight.Add(window.End), now)
				}
			}
			// A window that wraps closes on the morning after a selected day.
			if window.wraps() && window.Days[day.AddDate(0, 0, -1).Weekday()] {
				next = closer(next, midnight.Add(window.End), now)
			}
		}
	}
	return next
}

func closer(current time.Duration, edge, now time.Time) time.Duration {
	if delta := edge.Sub(now); delta > 0 && delta < current {
		return delta
	}
	return current
}
