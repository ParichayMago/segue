package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// span is a run of rows: from one row up to, but not including, another.
type span struct{ from, to int }

// What it costs to end a screen in each kind of place, against 1 for each
// screen. Between two verses, or whatever else a blank row divides, costs
// nothing: that is where a foot has time for the pedal. A screen more is
// better than stopping part way through a verse, and nearly anything is
// better than stopping part way through a line.
const (
	midVerse = 2
	midLine  = 10
	midPair  = 100 // between rows that are fixed together
)

// screenfuls divides rows into runs of no more than height, each to be shown
// as one screen, with the blank rows between them dropped. Of the ways to do
// it, it takes the one that costs least by the reckoning above; of two that
// cost the same, the one that fills the earlier screen.
func screenfuls(rows []row, height int) []span {
	height = max(height, 1)
	n := len(rows)
	for n > 0 && rows[n-1].text == "" {
		n--
	}
	// skip finds the first row from i on that isn't blank.
	skip := func(i int) int {
		for i < n && rows[i].text == "" {
			i++
		}
		return i
	}

	// cost[i] is the least the rows from i on can cost when a screen starts
	// at i, and end[i] is where that screen then ends.
	cost, end := make([]int, n+1), make([]int, n+1)
	for from := n - 1; from >= 0; from-- {
		if rows[from].text == "" {
			continue
		}
		cost[from] = -1
		for to := from + 1; to <= min(from+height, n); to++ {
			if rows[to-1].text == "" {
				continue
			}
			next := skip(to)
			c := 1 + cost[next]
			switch {
			case next == n || next > to && rows[next].hold != fixed:
			case rows[next].hold == fixed:
				c += midPair
			case rows[next].hold == wrapped:
				c += midLine
			default:
				c += midVerse
			}
			if cost[from] < 0 || c <= cost[from] {
				cost[from], end[from] = c, to
			}
		}
	}

	var out []span
	for from := skip(0); from < n; from = skip(end[from]) {
		out = append(out, span{from, end[from]})
	}
	return out
}

// move is something a key asks the player to do.
type move int

const (
	stay move = iota
	onward
	back
	toStart
	toEnd
	skip     // to the start of the next song
	skipBack // to the start of the song before
	leave
)

// keyReader turns what the keyboard sends into moves. A key such as Page
// Down arrives as several bytes, which may not all come at once: pending
// holds the start of one until the rest arrives.
type keyReader struct{ pending []byte }

func (k *keyReader) read(data []byte) []move {
	buf := append(k.pending, data...)
	k.pending = nil
	var moves []move
	add := func(m move) {
		if m != stay {
			moves = append(moves, m)
		}
	}
	for i := 0; i < len(buf); {
		if buf[i] != 0x1b {
			switch buf[i] {
			case ' ', '\r', '\n':
				add(onward)
			case 0x7f, '\b':
				add(back)
			case 'n', 'N':
				add(skip)
			case 'p', 'P':
				add(skipBack)
			case 'q', 'Q', 0x03: // 0x03 is Ctrl-C
				add(leave)
			}
			i++
			continue
		}
		// Esc, then [ with any figures and a last byte that names the key,
		// or O and that byte alone.
		end := i + 2
		switch {
		case end > len(buf):
		case buf[i+1] == '[':
			for end < len(buf) && buf[end] >= 0x20 && buf[end] < 0x40 {
				end++
			}
		case buf[i+1] != 'O':
			// Esc on its own. What follows is read as itself.
			i++
			continue
		}
		if end >= len(buf) {
			if len(buf)-i < 16 {
				k.pending = bytes.Clone(buf[i:])
			}
			break
		}
		if buf[end] < 0x40 {
			// Cut short by something else, which is read as itself.
			i = end
			continue
		}
		add(keyMove(string(buf[i+2:end]), buf[end]))
		i = end + 1
	}
	return moves
}

// keyMove reads the key named by the end of an escape sequence: its figures,
// if it has any, and its last byte.
func keyMove(figures string, last byte) move {
	if last == '~' {
		first, _, _ := strings.Cut(figures, ";")
		switch first {
		case "6": // Page Down
			return onward
		case "5": // Page Up
			return back
		case "1", "7": // Home
			return toStart
		case "4", "8": // End
			return toEnd
		}
		return stay
	}
	switch last {
	case 'B', 'C': // down, right
		return onward
	case 'A', 'D': // up, left
		return back
	case 'H':
		return toStart
	case 'F':
		return toEnd
	}
	return stay
}

// playPart is one of the things shown in turn, divided into screens.
type playPart struct {
	gigPart
	screens []span
}

// player shows the charts for the night a screenful at a time. It opens on
// the gig's name and notes; after that each song starts a screen of its own,
// and so does each break between sets. The charts are the ones drawn for the
// stage, which keep the top of a song to a row.
type player struct {
	list  setlist
	st    style
	w, h  int // the size of the window
	parts []playPart
	now   func() time.Time // what the clock in the bottom row is read from

	// backOn is when each break that has been reached is over, by the
	// number of its part.
	backOn map[int]time.Time

	part, screen int // what is on show: which part, and which screen of it
}

// playKeys is said on the screen the player opens on.
var playKeys = []string{
	"Page Down moves on, Page Up goes back",
	"n jumps to the next song, p to the one before",
	"q leaves",
}

// layout fits the charts to a window w letters wide and h rows high. The
// last row is kept for the line that says what comes next. What was at the
// top of the screen before is still on the screen after.
func (p *player) layout(w, h int) {
	top := -1
	if len(p.parts) > 0 {
		if cur := p.parts[p.part]; len(cur.rows) > 0 {
			top = cur.rows[cur.screens[p.screen].from].src
		}
	}

	p.w, p.h = w, h
	width := chartWidth(screen{width: w}, options{})
	blank := func() *renderer { return &renderer{st: p.st, width: width, blank: true} }
	head, parts, _, _ := gigCharts(p.list, p.st, width, true)
	r := blank()
	r.add(head)
	r.gap()
	for _, keys := range playKeys {
		r.text(keys, p.st.faint)
	}
	p.parts = []playPart{{gigPart: gigPart{rows: r.rows, set: -1}}}
	for _, part := range parts {
		if !part.song {
			// A song's place is on the last row, with its title at the top
			// of the chart. A break has nothing else to say what it is.
			r := blank()
			r.text(part.place, p.st.section)
			if back, reached := p.backOn[len(p.parts)]; reached {
				r.text("Back on at "+p.clockAt(back), p.st.section)
			}
			r.gap()
			r.add(part.rows)
			part.place, part.rows = "", r.rows
		}
		p.parts = append(p.parts, playPart{gigPart: part})
	}
	for i := range p.parts {
		part := &p.parts[i]
		if part.screens = screenfuls(part.rows, h-1); len(part.screens) == 0 {
			part.screens = []span{{}}
		}
	}

	p.screen = 0
	cur := p.parts[p.part]
	for i, s := range cur.screens {
		if i > 0 && cur.rows[s.from].src <= top {
			p.screen = i
		}
	}
}

// open has the player start at the first song of one of the setlist's sets,
// as when the gig is taken up again after a break. Everything before the
// set is still there to go back to.
func (p *player) open(set int) {
	for i, part := range p.parts {
		if part.set == set {
			p.part, p.screen = i, 0
			return
		}
	}
}

// move does what a key asks, and reports whether that changed the screen.
func (p *player) move(m move) bool {
	part, screen := p.part, p.screen
	last := func() int { return len(p.parts[p.part].screens) - 1 }
	atEnd := false // a part come to is shown from its last screen
	switch m {
	case onward:
		switch {
		case p.screen < last():
			p.screen++
		case p.part+1 < len(p.parts):
			p.part++
		}
	case back:
		switch {
		case p.screen > 0:
			p.screen--
		case p.part > 0:
			p.part, atEnd = p.part-1, true
		}
	case toStart:
		p.part, p.screen = 0, 0
	case toEnd:
		p.part, atEnd = len(p.parts)-1, true
		p.screen = last()
	case skip:
		// A break between sets is a stop on the way, so that dropping the
		// last song of a set doesn't pass over the break and its notes.
		if p.part+1 < len(p.parts) {
			p.part++
		}
	case skipBack:
		p.part, p.screen = max(p.part-1, 0), 0
	}
	if p.part != part {
		p.screen = 0
		if p.reach(part); atEnd {
			p.screen = last()
		}
	}
	return p.part != part || p.screen != screen
}

// reach is called when the part on show has changed from another, and
// starts the clock on a break: its screen says when the band is back on,
// which is the length of the break after the screen is reached from the
// song before it. Coming back to the screen from the set after it leaves
// that time alone, so that a tap too many and a tap back don't move it.
func (p *player) reach(from int) {
	pause := p.parts[p.part].pause
	if _, started := p.backOn[p.part]; pause == 0 || started && from > p.part {
		return
	}
	if p.backOn == nil {
		p.backOn = map[int]time.Time{}
	}
	p.backOn[p.part] = p.now().Add(time.Duration(pause) * time.Second)
	p.layout(p.w, p.h)
}

// clock is the time of day as the bottom row shows it: on the clock the
// setlist gives its start on, twelve-hour or twenty-four, and on the
// twenty-four-hour one when the setlist gives no start.
func (p *player) clock() string { return p.clockAt(p.now()) }

func (p *player) clockAt(t time.Time) string {
	c := clockTime{minutes: t.Hour()*60 + t.Minute(), day24: !p.list.hasStart || p.list.start.day24}
	return c.after(0)
}

// last is the bottom row of the screen. It says whether the song goes on
// past this screen or, when it ends here, what comes next. At its far end
// is the time of day and, where there is room, which song of the set this
// is.
func (p *player) last() string {
	cur := p.parts[p.part]
	// What the row says, and the key at its end if it names a song in one.
	var text, key string
	switch {
	case p.screen+1 < len(cur.screens):
		text = fmt.Sprintf("More (screen %d of %d)", p.screen+1, len(cur.screens))
	case p.part+1 < len(p.parts):
		next := p.parts[p.part+1]
		text = "Next: " + next.next
		if next.opens != "" {
			text = next.opens + " next: " + next.next
		}
		if next.key != "" {
			key = ", " + next.key
		}
	default:
		text = "End of the gig"
	}
	// The last column is left alone, as it is by the charts.
	width := max(p.w-1, 1)
	count := utf8.RuneCountInString
	end := p.clock()
	room := width - count(end) - 2
	if !p.st.on && count(text+key)+6 <= room {
		// With nothing else to set it apart from the words above it.
		text, key = "-- "+text, key+" --"
	}
	// The time is kept whatever has to give for it. What is too long to go
	// in front of it is cut short before the key and not in it: Am cut to
	// A would be another key.
	if over := count(text+key) - room; over > 0 {
		text = strings.TrimRight(clip(text, max(count(text)-over, 0)), " ")
	}
	text = clip(text+key, max(room, 0))
	if cur.place != "" && count(text)+2+count(cur.place)+len(stageGap)+count(end) <= width {
		end = cur.place + stageGap + end
	}
	text += strings.Repeat(" ", max(width-count(text)-count(end), 0)) + end
	return p.st.footer(clip(text, width))
}

// bottom is what to write to the terminal to show the last row alone, which
// is nothing in a window with no room for one.
func (p *player) bottom() string {
	if p.h < 2 {
		return ""
	}
	return "\x1b[" + strconv.Itoa(p.h) + ";1H" + p.last() + "\x1b[K"
}

// clip cuts a row short at width letters, not counting the codes that style
// it, so that it can't run on into the row below.
func clip(s string, width int) string {
	n, code := 0, false
	for i, r := range s {
		switch {
		case code:
			code = r != 'm'
		case r == '\x1b':
			code = true
		case n == width:
			if strings.Contains(s[:i], "\x1b[") {
				return s[:i] + "\x1b[0m"
			}
			return s[:i]
		default:
			n++
		}
	}
	return s
}

// frame is what to write to the terminal to show the screen: every row of
// the window, each put in its place and cleared past its end, so that
// nothing of the screen before is left.
func (p *player) frame() string {
	cur := p.parts[p.part]
	on := cur.rows[cur.screens[p.screen].from:cur.screens[p.screen].to]
	var b strings.Builder
	for y := range max(p.h-1, 1) {
		b.WriteString("\x1b[" + strconv.Itoa(y+1) + ";1H")
		if y < len(on) {
			b.WriteString(clip(on[y].text, max(p.w-1, 1)))
		}
		b.WriteString("\x1b[K")
	}
	b.WriteString(p.bottom())
	return b.String()
}

// run shows the charts on out until a key asks to leave, the keyboard is
// gone or stop says to: keys brings what the keyboard sends, and size is
// asked at each tick how big the window is now. The bottom row is drawn
// again at the first tick after the time of day on it has moved on.
func (p *player) run(out io.Writer, keys <-chan []byte, stop <-chan os.Signal, tick <-chan time.Time, size func() (w, h int, ok bool)) error {
	clock := "" // the time of day on the screen
	draw := func(before string) error {
		clock = p.clock()
		_, err := io.WriteString(out, before+p.frame())
		return err
	}
	if err := draw(""); err != nil {
		return err
	}
	var reader keyReader
	for {
		select {
		case data, ok := <-keys:
			if !ok {
				return nil
			}
			moved := false
			for _, m := range reader.read(data) {
				if m == leave {
					return nil
				}
				moved = p.move(m) || moved
			}
			if moved {
				if err := draw(""); err != nil {
					return err
				}
			}
		case <-stop:
			return nil
		case <-tick:
			if w, h, ok := size(); ok && (w != p.w || h != p.h) {
				p.layout(w, h)
				if err := draw("\x1b[2J"); err != nil {
					return err
				}
			} else if now := p.clock(); now != clock && p.h > 1 {
				clock = now
				if _, err := io.WriteString(out, p.bottom()); err != nil {
					return err
				}
			}
		}
	}
}

// playCharts takes over the terminal window to show the charts of the gig
// full screen, and gives it back as it was found when the player is left.
// It opens at the set that is set'th among the setlist's, or on the gig's
// name when set is -1.
func playCharts(l setlist, st style, set int, stdin io.Reader, stdout io.Writer) error {
	in, _ := stdin.(*os.File)
	out, _ := stdout.(*os.File)
	if in == nil || out == nil || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return errors.New("-play shows the charts full screen and is moved on from the keyboard, so it has to be run in a terminal window, with nothing piped in or out")
	}
	size := func() (w, h int, ok bool) {
		w, h, err := term.GetSize(int(out.Fd()))
		return w, h, err == nil && w > 0 && h > 0
	}
	w, h, ok := size()
	if !ok {
		return errors.New("-play can't tell how big the terminal window is")
	}

	// Keys are to come one at a time as they are pressed, without showing.
	was, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return err
	}
	defer term.Restore(int(in.Fd()), was)
	defer obeyCodes(out)()
	// A screen of its own, so that what was in the window comes back
	// afterwards, and no cursor on it.
	if _, err := io.WriteString(out, "\x1b[?1049h\x1b[?25l"); err != nil {
		return err
	}
	defer io.WriteString(out, "\x1b[?25h\x1b[?1049l")

	keys := make(chan []byte)
	go func() {
		defer close(keys)
		buf := make([]byte, 64)
		for {
			n, err := in.Read(buf)
			if n > 0 {
				keys <- bytes.Clone(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(stop)
	// The window is measured again a few times a second, which is how a
	// change of its size or its font is noticed on every system, and how
	// the time of day on the bottom row is kept right.
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()

	p := &player{list: l, st: st, now: time.Now}
	p.layout(w, h)
	p.open(set)
	return p.run(out, keys, stop, tick.C, size)
}
