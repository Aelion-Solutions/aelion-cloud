package schedules

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronSchedule represents a parsed 5-field cron expression
// (minute hour day-of-month month day-of-week).
type CronSchedule struct {
	minutes    [60]bool
	hours      [24]bool
	dom        [32]bool // 1..31
	months     [13]bool // 1..12
	dow        [7]bool  // 0=Sun..6=Sat
	domAny     bool
	dowAny     bool
	expression string
}

var cronMacros = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

var monthNames = map[string]int{
	"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4, "MAY": 5, "JUN": 6,
	"JUL": 7, "AUG": 8, "SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
}

var dowNames = map[string]int{
	"SUN": 0, "MON": 1, "TUE": 2, "WED": 3, "THU": 4, "FRI": 5, "SAT": 6,
}

// ParseCron parses a standard 5-field cron expression or macro (@hourly, @daily, etc.).
func ParseCron(expr string) (*CronSchedule, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return nil, errors.New("cron expression is required")
	}
	if expanded, ok := cronMacros[strings.ToLower(trimmed)]; ok {
		trimmed = expanded
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have exactly 5 fields (minute hour dom month dow), got %d", len(fields))
	}

	sched := &CronSchedule{expression: strings.Join(fields, " ")}

	minSet, _, err := parseField(fields[0], 0, 59, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid minute field %q: %w", fields[0], err)
	}
	for v := range minSet {
		sched.minutes[v] = true
	}

	hourSet, _, err := parseField(fields[1], 0, 23, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid hour field %q: %w", fields[1], err)
	}
	for v := range hourSet {
		sched.hours[v] = true
	}

	domSet, domAny, err := parseField(fields[2], 1, 31, nil, false)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-month field %q: %w", fields[2], err)
	}
	sched.domAny = domAny
	for v := range domSet {
		sched.dom[v] = true
	}

	monthSet, _, err := parseField(fields[3], 1, 12, monthNames, false)
	if err != nil {
		return nil, fmt.Errorf("invalid month field %q: %w", fields[3], err)
	}
	for v := range monthSet {
		sched.months[v] = true
	}

	dowSet, dowAny, err := parseField(fields[4], 0, 7, dowNames, true)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-week field %q: %w", fields[4], err)
	}
	sched.dowAny = dowAny
	for v := range dowSet {
		sched.dow[v%7] = true
	}

	return sched, nil
}

func parseField(field string, minVal, maxVal int, names map[string]int, wrapSeven bool) (map[int]struct{}, bool, error) {
	result := make(map[int]struct{})
	isWildcard := field == "*"
	parts := strings.Split(field, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, false, errors.New("empty list item")
		}
		step := 1
		rangePart := part
		if strings.Contains(part, "/") {
			pieces := strings.Split(part, "/")
			if len(pieces) != 2 || pieces[0] == "" || pieces[1] == "" {
				return nil, false, fmt.Errorf("malformed step %q", part)
			}
			n, err := strconv.Atoi(pieces[1])
			if err != nil || n <= 0 {
				return nil, false, fmt.Errorf("step must be a positive integer, got %q", pieces[1])
			}
			step = n
			rangePart = pieces[0]
		}

		var start, end int
		switch {
		case rangePart == "*":
			start = minVal
			end = maxVal
			if wrapSeven && end == 7 {
				end = 6
			}
		case strings.Contains(rangePart, "-"):
			bounds := strings.Split(rangePart, "-")
			if len(bounds) != 2 {
				return nil, false, fmt.Errorf("malformed range %q", rangePart)
			}
			var err error
			start, err = parseAtom(bounds[0], minVal, maxVal, names)
			if err != nil {
				return nil, false, err
			}
			end, err = parseAtom(bounds[1], minVal, maxVal, names)
			if err != nil {
				return nil, false, err
			}
			if start > end {
				return nil, false, fmt.Errorf("range start %d exceeds end %d", start, end)
			}
		default:
			v, err := parseAtom(rangePart, minVal, maxVal, names)
			if err != nil {
				return nil, false, err
			}
			start = v
			if strings.Contains(part, "/") {
				end = maxVal
				if wrapSeven && end == 7 {
					end = 6
				}
			} else {
				end = v
			}
		}

		for v := start; v <= end; v += step {
			val := v
			if wrapSeven && val == 7 {
				val = 0
			}
			result[val] = struct{}{}
		}
	}
	if len(result) == 0 {
		return nil, false, errors.New("field matched no values")
	}
	return result, isWildcard, nil
}

func parseAtom(raw string, minVal, maxVal int, names map[string]int) (int, error) {
	s := strings.TrimSpace(raw)
	if names != nil {
		if v, ok := names[strings.ToUpper(s)]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q", raw)
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("value %d out of range [%d, %d]", v, minVal, maxVal)
	}
	return v, nil
}

// matchesDay implements standard Vixie cron DOM/DOW matching semantics:
// when both DOM and DOW are restricted, either match satisfies the day.
func (c *CronSchedule) matchesDay(t time.Time) bool {
	domMatch := c.dom[t.Day()]
	dowMatch := c.dow[int(t.Weekday())]
	if c.domAny && c.dowAny {
		return true
	}
	if c.domAny {
		return dowMatch
	}
	if c.dowAny {
		return domMatch
	}
	return domMatch || dowMatch
}

// Next returns the earliest time strictly after `after` matching the schedule
// in timezone `loc` (defaults to UTC if nil).
func (c *CronSchedule) Next(after time.Time, loc *time.Location) (time.Time, error) {
	if c == nil {
		return time.Time{}, errors.New("nil cron schedule")
	}
	if loc == nil {
		loc = time.UTC
	}
	// Advance to the next full minute strictly after `after`.
	t := after.In(loc).Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0)

	for t.Before(limit) {
		if !c.months[int(t.Month())] {
			// Jump to the 1st of the next month at 00:00.
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc)
			continue
		}
		if !c.matchesDay(t) {
			// Jump to the next day at 00:00.
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
			continue
		}
		if !c.hours[t.Hour()] {
			// Jump to the next hour at :00.
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, loc)
			continue
		}
		if !c.minutes[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		return t, nil
	}
	return time.Time{}, fmt.Errorf("cron expression %q has no matching run within 5 years", c.expression)
}

// LoadLocation validates and loads an IANA timezone name (defaulting empty to UTC).
func LoadLocation(tz string) (*time.Location, string, error) {
	trimmed := strings.TrimSpace(tz)
	if trimmed == "" {
		return time.UTC, "UTC", nil
	}
	loc, err := time.LoadLocation(trimmed)
	if err != nil {
		return nil, "", fmt.Errorf("invalid timezone %q: %w", trimmed, err)
	}
	return loc, trimmed, nil
}

// ComputeNextRun parses expr and tz and returns the next scheduled run time in UTC.
func ComputeNextRun(expr, tz string, after time.Time) (time.Time, error) {
	sched, err := ParseCron(expr)
	if err != nil {
		return time.Time{}, err
	}
	loc, _, err := LoadLocation(tz)
	if err != nil {
		return time.Time{}, err
	}
	next, err := sched.Next(after, loc)
	if err != nil {
		return time.Time{}, err
	}
	return next.UTC(), nil
}
