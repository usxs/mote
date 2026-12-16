package autobackup

import (
	"strings"
	"time"
)

// LoadLocation resolves a site timezone, falling back to Asia/Shanghai.
func LoadLocation(name string) *time.Location {
	name = strings.TrimSpace(name)
	if name == "" {
		name = DefaultTimezone
	}
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	if loc, err := time.LoadLocation(DefaultTimezone); err == nil {
		return loc
	}
	return time.UTC
}

// NextRun computes the first scheduled run strictly after now. It returns the
// zero time when automatic backups are disabled.
func (c Config) NextRun(now time.Time, loc *time.Location) time.Time {
	if !c.Enabled {
		return time.Time{}
	}
	loc = ensureLocation(loc)
	switch c.Frequency {
	case FrequencyInterval:
		return now.Add(time.Duration(c.IntervalHours) * time.Hour)
	case FrequencyDaily:
		h, m, err := parseClock(c.DailyTime)
		if err != nil {
			return time.Time{}
		}
		return nextDaily(now, loc, h, m, time.Time{})
	case FrequencyWeekly:
		h, m, err := parseClock(c.WeeklyTime)
		if err != nil {
			return time.Time{}
		}
		return nextWeekly(now, loc, c.WeeklyDay, h, m, time.Time{})
	default:
		return time.Time{}
	}
}

// NextRunAfter computes the next run after a scheduled job that was due at
// scheduledFor (or was skipped). For daily/weekly schedules a repeated local
// wall-clock time on the same date is never chosen twice.
func (c Config) NextRunAfter(now time.Time, loc *time.Location, scheduledFor time.Time) time.Time {
	if !c.Enabled {
		return time.Time{}
	}
	if scheduledFor.IsZero() || c.Frequency == FrequencyInterval {
		return c.NextRun(now, loc)
	}
	loc = ensureLocation(loc)
	switch c.Frequency {
	case FrequencyDaily:
		h, m, err := parseClock(c.DailyTime)
		if err != nil {
			return time.Time{}
		}
		return nextDaily(now, loc, h, m, scheduledFor)
	case FrequencyWeekly:
		h, m, err := parseClock(c.WeeklyTime)
		if err != nil {
			return time.Time{}
		}
		return nextWeekly(now, loc, c.WeeklyDay, h, m, scheduledFor)
	default:
		return time.Time{}
	}
}

func ensureLocation(loc *time.Location) *time.Location {
	if loc == nil {
		return LoadLocation(DefaultTimezone)
	}
	return loc
}

func nextDaily(now time.Time, loc *time.Location, h, m int, due time.Time) time.Time {
	nowLocal := now.In(loc)
	var dueY, dueM, dueD int
	hasDue := !due.IsZero()
	if hasDue {
		dl := due.In(loc)
		dueY, dueM, dueD = dl.Year(), int(dl.Month()), dl.Day()
	}
	for offset := 0; offset <= 3; offset++ {
		day := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day()+offset, 12, 0, 0, 0, loc)
		y, mo, d := day.Date()
		if hasDue && !dateAfter(y, int(mo), d, dueY, dueM, dueD) {
			continue
		}
		for _, cand := range clockCandidates(y, int(mo), d, h, m, loc) {
			if cand.After(now) {
				return cand
			}
		}
	}
	return time.Time{}
}

func nextWeekly(now time.Time, loc *time.Location, weekday, h, m int, due time.Time) time.Time {
	nowLocal := now.In(loc)
	var dueY, dueM, dueD int
	hasDue := !due.IsZero()
	if hasDue {
		dl := due.In(loc)
		dueY, dueM, dueD = dl.Year(), int(dl.Month()), dl.Day()
	}
	for offset := 0; offset <= 21; offset++ {
		day := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day()+offset, 12, 0, 0, 0, loc)
		wd := int(day.Weekday())
		if wd == 0 {
			wd = 7
		}
		if wd != weekday {
			continue
		}
		y, mo, d := day.Date()
		if hasDue && !dateAfter(y, int(mo), d, dueY, dueM, dueD) {
			continue
		}
		for _, cand := range clockCandidates(y, int(mo), d, h, m, loc) {
			if cand.After(now) {
				return cand
			}
		}
	}
	return time.Time{}
}

func dateAfter(y, m, d, oy, om, od int) bool {
	if y != oy {
		return y > oy
	}
	if m != om {
		return m > om
	}
	return d > od
}

// clockCandidates returns every instant on the local calendar day whose wall
// clock equals h:m. Repeated fall-back wall-clock times yield both occurrences;
// a skipped DST wall-clock time yields the first valid local instant after it.
func clockCandidates(y, m, d, h, min int, loc *time.Location) []time.Time {
	target := h*60 + min
	start := time.Date(y, time.Month(m), d, 0, 0, 0, 0, loc).Add(-3 * time.Hour)
	endDay := time.Date(y, time.Month(m), d+1, 0, 0, 0, 0, loc)
	end := endDay.Add(3 * time.Hour)
	var out []time.Time
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		lt := t.In(loc)
		if lt.Year() != y || int(lt.Month()) != m || lt.Day() != d {
			continue
		}
		if lt.Hour()*60+lt.Minute() == target {
			out = append(out, t)
		}
	}
	if len(out) > 0 {
		return out
	}
	// DST gap: no instant has the requested wall-clock time. Use the first
	// valid instant after the skipped time on that day.
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		lt := t.In(loc)
		if lt.Year() != y || int(lt.Month()) != m || lt.Day() != d {
			continue
		}
		if lt.Hour()*60+lt.Minute() > target {
			return []time.Time{t}
		}
	}
	return nil
}
