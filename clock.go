package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// clockTime is a time of day as a setlist gives it.
type clockTime struct {
	minutes int // since midnight, or since noon for all "9:15" says

	// sure reports that the half of the day is known, as it is for "9:15pm"
	// and "21:15" but not for "9:15".
	sure bool

	// day24 reports that the time was written on the 24-hour clock, so the
	// times worked out from it are shown on that clock too.
	day24 bool
}

var (
	clockRE    = regexp.MustCompile(`(?i)^(\d{1,2})(?:[:.](\d\d))?\s*(?:([ap])\.?m\.?)?$`)
	durationRE = regexp.MustCompile(`(?i)^(?:(\d{1,3}:[0-5]\d(?::[0-5]\d)?)|(\d{1,3})\s*(?:minutes?|mins?|m))$`)

	// The lines that set a gig's clock. Each takes whatever follows its
	// opening words, so that a time typed wrong can be reported instead of
	// the line passing for a note.
	startRE      = regexp.MustCompile(`(?i)^(?:we['’]?re\s+)?(?:on(?:\s+stage)?\s+at\b|starts?\s+at\b|(?:on|start|starts)\s*:)[\s,–-]*(.+)$`)
	finishRE     = regexp.MustCompile(`(?i)^(?:done\s+by\b|(?:finish|finishes|end|ends|off|off\s+stage|out)\s+(?:by|at)\b|(?:finish|end|curfew)\s*:|curfew(?:\s+(?:at|is))?\b)[\s,–-]*(.+)$`)
	breakRE      = regexp.MustCompile(`(?i)^(break|interval|intermission)\b[\s:,(–-]*(.+?)\s*\)?$`)
	breakAfterRE = regexp.MustCompile(`(?i)^(\d.*?)\s+(break|interval|intermission)$`)
)

// parseClock reads a time of day: "9:15", "9.15pm", "21:15" or "9pm".
func parseClock(s string) (clockTime, bool) {
	m := clockRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return clockTime{}, false
	}
	hour, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	switch {
	case minute > 59 || hour > 23:
		return clockTime{}, false
	case m[3] != "":
		if hour < 1 || hour > 12 {
			return clockTime{}, false
		}
		hour %= 12
		if strings.EqualFold(m[3], "p") {
			hour += 12
		}
		return clockTime{minutes: hour*60 + minute, sure: true}, true
	case hour == 0 || hour > 12:
		return clockTime{minutes: hour*60 + minute, sure: true, day24: true}, true
	}
	return clockTime{minutes: hour*60 + minute}, true
}

// parseDuration reads a stretch of time: "45:00", "1:15:00" or "45 min".
func parseDuration(s string) (seconds int, ok bool) {
	m := durationRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	if m[1] != "" {
		return parseLength(m[1])
	}
	minutes, _ := strconv.Atoi(m[2])
	return minutes * 60, true
}

// after gives the time on the clock so many seconds after c, as a clock
// showing hours and minutes would have it.
func (c clockTime) after(seconds int) string {
	minutes := c.minutes + seconds/60
	hour := minutes / 60 % 24
	if !c.day24 {
		if hour %= 12; hour == 0 {
			hour = 12
		}
	}
	return fmt.Sprintf("%d:%02d", hour, minutes%60)
}

// until gives the seconds from c to the next time the clock shows end. When
// the half of the day is not known for both, that is within twelve hours:
// on at 9:15 and done by 11:30 is two and a quarter hours.
func (c clockTime) until(end clockTime) int {
	round := 12 * 60
	if c.sure && end.sure {
		round = 24 * 60
	}
	minutes := ((end.minutes-c.minutes)%round + round) % round
	if minutes == 0 {
		minutes = round
	}
	return minutes * 60
}

func hasDigit(s string) bool { return strings.IndexFunc(s, unicode.IsDigit) >= 0 }

// timing reads a line that sets the gig's clock: when it starts, when it has
// to be done by, or a break. It reports whether the line was one. A line that
// opens like one and goes on to a figure that can't be read is a problem; one
// that goes on to words alone ("Break a leg") is left to be a note.
func (r *setlistReader) timing(line int, ln string) bool {
	const note = "a note that starts like this goes in round brackets"
	if m := startRE.FindStringSubmatch(ln); m != nil {
		switch at, ok := parseClock(m[1]); {
		case !ok && !hasDigit(m[1]):
			return false
		case !ok:
			r.problem(line, "can't tell what time %q is. When the gig starts goes like \"On at 9:15\"; %s", m[1], note)
		case r.list.hasStart:
			r.problem(line, "the gig already starts at %s. Only the first set is given a start; a break before the next goes on a line such as \"Break 20 min\"", r.list.start.after(0))
		default:
			r.list.start, r.list.hasStart = at, true
		}
		return true
	}
	if m := finishRE.FindStringSubmatch(ln); m != nil {
		switch at, ok := parseClock(m[1]); {
		case !ok && !hasDigit(m[1]):
			return false
		case !ok:
			r.problem(line, "can't tell what time %q is. When the gig has to be done goes like \"Done by 11:30\"; %s", m[1], note)
		case r.list.hasFinish:
			r.problem(line, "the gig already has a time to be done by")
		default:
			r.list.finish, r.list.hasFinish, r.finishLine = at, true, line
		}
		return true
	}

	name, length := "", ""
	if m := breakRE.FindStringSubmatch(ln); m != nil {
		name, length = m[1], m[2]
	} else if m := breakAfterRE.FindStringSubmatch(ln); m != nil {
		// "20 minute break". Only a real length makes a break of this, so
		// that "16 bar break" stays a note.
		if _, ok := parseDuration(m[1]); !ok {
			return false
		}
		name, length = m[2], m[1]
	} else {
		return false
	}
	seconds, ok := parseDuration(length)
	switch {
	case !ok && !hasDigit(length):
		return false
	case !ok:
		r.problem(line, "can't tell how long the %s is from %q. It goes like \"Break 20 min\" or \"Break 20:00\"; %s", strings.ToLower(name), length, note)
	default:
		name = strings.ToUpper(name[:1]) + strings.ToLower(name[1:])
		r.list.sets = append(r.list.sets, gigSet{name: name, isBreak: true, pause: seconds})
	}
	return true
}

// timetable is when things happen on the night, in seconds after the gig
// starts, with -1 for what can't be known because a song before it has no
// length.
type timetable struct {
	starts [][]int // for each set, when each of its songs starts
	ends   []int   // when each set's last song ends
	done   int     // when the last song of the night ends
}

// timetable works out the night's clock. Half a minute is allowed between
// one song and the next, across the join of two sets as well as within a
// set; a break takes its own time and nothing more.
func (l setlist) timetable() timetable {
	tt := timetable{done: -1}
	now, known, fresh := 0, true, true
	for _, set := range l.sets {
		starts, end := make([]int, len(set.songs)), -1
		if set.isBreak {
			now, fresh = now+set.pause, true
		}
		for i, s := range set.songs {
			if !fresh {
				now += songGap
			}
			fresh = false
			starts[i] = -1
			if known {
				starts[i] = now
			}
			if known = known && s.timed; known {
				now += s.seconds
				end, tt.done = now, now
			} else {
				end, tt.done = -1, -1
			}
		}
		tt.starts = append(tt.starts, starts)
		tt.ends = append(tt.ends, end)
	}
	return tt
}
