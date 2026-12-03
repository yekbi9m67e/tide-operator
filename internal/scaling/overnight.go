package scaling

import "time"

// wraps reports whether the window runs past midnight. Compile rejects equal
// clocks, so a reversed pair is the only wrapping case.
func (w Window) wraps() bool {
	return w.End < w.Start
}

// activeWithin reports whether an instant falls inside the window.
//
// A window that wraps belongs to its start day: the evening after Start is
// inside it, and so is the morning before End on the following day. That way
// "wed 22:00-06:00" covers Wednesday night into Thursday, not Tuesday night.
func (w Window) activeWithin(day time.Weekday, at time.Duration) bool {
	if !w.wraps() {
		return w.Days[day] && at >= w.Start && at < w.End
	}
	if at >= w.Start {
		return w.Days[day]
	}
	if at < w.End {
		return w.Days[(day+6)%7]
	}
	return false
}
