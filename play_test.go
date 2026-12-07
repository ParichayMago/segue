package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// drawn makes rows from their text: "" is a blank row, and a row starting
// with = is fixed to the one above it, or with + carries on a broken line.
func drawn(texts ...string) []row {
	var rows []row
	for _, text := range texts {
		switch {
		case strings.HasPrefix(text, "="):
			rows = append(rows, row{text: text[1:], hold: fixed})
		case strings.HasPrefix(text, "+"):
			rows = append(rows, row{text: text[1:], hold: wrapped})
		default:
			rows = append(rows, row{text: text})
		}
	}
	return rows
}

// screens shows how rows are divided: the rows of a screen with spaces
// between them, and | between one screen and the next.
func screens(rows []row, height int) string {
	var out []string
	for _, s := range screenfuls(rows, height) {
		var texts []string
		for _, w := range rows[s.from:s.to] {
			texts = append(texts, cmpOr(w.text, "_"))
		}
		out = append(out, strings.Join(texts, " "))
	}
	return strings.Join(out, " | ")
}

func cmpOr(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

func TestScreenfuls(t *testing.T) {
	verses := drawn("Title", "Key", "", "[V1]", "=c1", "=w1", "c2", "=w2", "", "[V2]", "=c3", "=w3", "c4", "=w4", "", "(note)")
	tests := []struct {
		name   string
		rows   []row
		height int
		want   string
	}{
		{"all on one screen", verses, 16, "Title Key _ [V1] c1 w1 c2 w2 _ [V2] c3 w3 c4 w4 _ (note)"},
		{"blank rows at the ends don't count", drawn("", "a", "b", "", ""), 2, "a b"},
		{"ends between verses, though more would fit", verses, 12, "Title Key _ [V1] c1 w1 c2 w2 | [V2] c3 w3 c4 w4 _ (note)"},
		{"a screen more rather than a verse cut in two", verses, 7, "Title Key | [V1] c1 w1 c2 w2 | [V2] c3 w3 c4 w4 _ (note)"},
		{"the earlier screen is the fuller", drawn("a", "", "b", "", "c"), 3, "a _ b | c"},
		{"a verse too long is cut between its lines", verses, 4, "Title Key | [V1] c1 w1 | c2 w2 | [V2] c3 w3 | c4 w4 _ (note)"},
		{"a heading stays with what it heads", drawn("a", "b", "c", "[V]", "=c1", "=w1"), 4, "a b c | [V] c1 w1"},
		{"a heading stays with it over a blank row", drawn("a", "b", "", "[V]", "", "=c1", "=w1"), 4, "a b | [V] _ c1 w1"},
		{"a broken line is kept whole", drawn("c1", "=w1", "c2", "=w2", "+c2b", "=w2b", "c3", "=w3"), 5, "c1 w1 | c2 w2 c2b w2b | c3 w3"},
		{"or cut where it was broken", drawn("c1", "=w1", "+c1b", "=w1b", "+c1c", "=w1c"), 5, "c1 w1 c1b w1b | c1c w1c"},
		{"one row at a time, if that is all there is room for", drawn("[V]", "=c1", "=w1", "", "c2"), 1, "[V] | c1 | w1 | c2"},
		{"nothing to show", drawn("", ""), 5, ""},
	}
	for _, tt := range tests {
		if got := screens(tt.rows, tt.height); got != tt.want {
			t.Errorf("%s, in %d rows:\n got %s\nwant %s", tt.name, tt.height, got, tt.want)
		}
	}
}

// Whatever the size of the window, every row of a chart is on one screen and
// one only, in order, and words are on the same screen as their chords.
func TestScreenfulsKeepEverything(t *testing.T) {
	for _, file := range exampleSongs(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		s := parseSong(data)
		for _, width := range []int{0, 19, 24, 33, 60} {
			rows := chartRows(s, "Key: G", keyMap{}, style{}, width)
			var all []string
			for _, w := range rows {
				if w.text != "" {
					all = append(all, w.text)
				}
			}
			for height := 1; height <= len(rows)+1; height++ {
				var got []string
				for i, sc := range screenfuls(rows, height) {
					on := rows[sc.from:sc.to]
					switch {
					case len(on) == 0 || len(on) > height:
						t.Errorf("%s, %d wide, %d high: screen %d has %d rows", file, width, height, i+1, len(on))
						continue
					case on[0].text == "" || on[len(on)-1].text == "":
						t.Errorf("%s, %d wide, %d high: screen %d starts or ends on a blank row", file, width, height, i+1)
					case height >= 3 && on[0].hold == fixed:
						// A heading, a row of chords and its words are the
						// most that are fixed together.
						t.Errorf("%s, %d wide, %d high: screen %d starts with %q, parted from the row above it", file, width, height, i+1, on[0].text)
					}
					for _, w := range on {
						if w.text != "" {
							got = append(got, w.text)
						}
					}
				}
				if !slices.Equal(got, all) {
					t.Errorf("%s, %d wide, %d high: the screens show\n%q\nand the chart is\n%q", file, width, height, got, all)
				}
			}
		}
	}
}

// marked shows rows with the marks drawn takes: = before a row fixed to the
// one above it, + before one that carries on a broken line.
func marked(rows []row) string {
	var b strings.Builder
	for _, w := range rows {
		b.WriteString([]string{loose: "", wrapped: "+", fixed: "="}[w.hold] + w.text + "\n")
	}
	return b.String()
}

func TestWhichRowsOfAChartGoTogether(t *testing.T) {
	s := parseSong([]byte(lines(
		"The Long Road",
		"Key: C",
		"",
		"Verse 1",
		"[C]One and [F]two and three and four and [G]five",
		"and six, with no chords",
		"(softly)",
		"",
		"Outro",
		"",
		"| C | F | G | C | C | F | G | C |",
		"",
		"Last chorus (everybody, as loud as you like)",
		"La la la la la la la la la la la la",
	)))
	check(t, marked(chartRows(s, "Key: C", keyMap{}, style{}, 24)), lines(
		"The Long Road",
		"Key: C",
		"",
		"[Verse 1]",
		"=C       F",
		"=One and two and three",
		"+                 G",
		"=    and four and five",
		"and six, with no chords",
		"(softly)",
		"",
		"[Outro]",
		"",
		"=| C | F | G | C | C | F",
		"+    | G | C |",
		"",
		"[Last chorus (everybody,",
		"+    as loud as you",
		"+    like)]",
		"=La la la la la la la la",
		"+    la la la la",
	))
}

// The rows of each part of the gig say which line they were drawn from, so
// that the line at the top of the screen can be found again in a window of
// another size: the count goes up at each new line and never down.
func TestRowsAreCountedByTheLineTheyComeFrom(t *testing.T) {
	p := playerFor(t, playSongs, style{}, 40, 10)
	for _, width := range []int{0, 19, 30, 60, -19, -30, -60} {
		// A width below nought here stands for the charts as the stage
		// has them.
		head, parts, _, _ := gigCharts(p.list, style{}, max(width, -width), width < 0)
		for i, rows := range append([][]row{head}, func() (all [][]row) {
			for _, part := range parts {
				all = append(all, part.rows)
			}
			return all
		}()...) {
			last := 0
			for _, w := range rows {
				// A fixed row may be either: words under their chords are
				// the same line, and a line under its heading a new one.
				if w.text == "" {
					continue
				}
				if w.src < last || w.hold == wrapped && w.src != last || w.hold == loose && w.src == last {
					t.Errorf("%d wide, part %d: %q is counted as line %d after line %d", width, i, w.text, w.src, last)
				}
				last = w.src
			}
		}
	}
}

func TestKeysThatMoveThePlayer(t *testing.T) {
	tests := []struct {
		name string
		sent []string // what arrives from the keyboard, a read at a time
		want []move
	}{
		{"Page Down", []string{"\x1b[6~"}, []move{onward}},
		{"Page Up", []string{"\x1b[5~"}, []move{back}},
		{"a pedal pressed twice before it is read", []string{"\x1b[6~\x1b[6~"}, []move{onward, onward}},
		{"a key that arrives in pieces", []string{"\x1b", "[", "6", "~\x1b[5", "~"}, []move{onward, back}},
		{"Page Down with Shift or Ctrl held", []string{"\x1b[6;2~", "\x1b[6;5~"}, []move{onward, onward}},
		{"arrows", []string{"\x1b[A\x1b[B\x1b[C\x1b[D"}, []move{back, onward, onward, back}},
		{"arrows as some terminals send them", []string{"\x1bOA\x1bOB", "\x1bO", "C"}, []move{back, onward, onward}},
		{"Home and End", []string{"\x1b[H\x1b[F\x1b[1~\x1b[4~\x1b[7~\x1b[8~\x1bOH\x1bOF"}, []move{toStart, toEnd, toStart, toEnd, toStart, toEnd, toStart, toEnd}},
		{"Space, Enter and Backspace", []string{" \r\x7f\b"}, []move{onward, onward, back, back}},
		{"n and p", []string{"n", "N", "p", "P"}, []move{skip, skip, skipBack, skipBack}},
		{"q and Ctrl-C", []string{"q", "Q", "\x03"}, []move{leave, leave, leave}},
		{"keys that mean nothing here", []string{"x\x1b[2~\x1b[15~\x1bOP\tz"}, nil},
		{"Esc, then a key", []string{"\x1b", " "}, []move{onward}},
		{"Esc twice, then Page Down", []string{"\x1b\x1b[6~"}, []move{onward}},
		{"a key cut short by another", []string{"\x1b[6\x1b[5~"}, []move{back}},
		{"rubbish that never ends", []string{"\x1b[" + strings.Repeat("1;", 40), "~ "}, []move{onward}},
	}
	for _, tt := range tests {
		var reader keyReader
		var got []move
		for _, data := range tt.sent {
			got = append(got, reader.read([]byte(data))...)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s (%q): got %v, want %v", tt.name, tt.sent, got, tt.want)
		}
	}
}

func TestClip(t *testing.T) {
	tests := []struct {
		text  string
		width int
		want  string
	}{
		{"Amazing grace", 20, "Amazing grace"},
		{"Amazing grace", 13, "Amazing grace"},
		{"Amazing grace", 7, "Amazing"},
		{"Café Window", 4, "Café"},
		{"\x1b[1mEb\x1b[0m   \x1b[1mAb\x1b[0m", 7, "\x1b[1mEb\x1b[0m   \x1b[1mAb\x1b[0m"},
		{"\x1b[1mEb\x1b[0m   \x1b[1mAb\x1b[0m", 6, "\x1b[1mEb\x1b[0m   \x1b[1mA\x1b[0m"},
		{"\x1b[1mEb\x1b[0m   \x1b[1mAb\x1b[0m", 3, "\x1b[1mEb\x1b[0m \x1b[0m"},
	}
	for _, tt := range tests {
		if got := clip(tt.text, tt.width); got != tt.want {
			t.Errorf("clip(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
		}
	}
}

var playSongs = with(gigSongs, "long.txt", lines(
	"The Long Road",
	"Key: C",
	"",
	"Verse 1",
	"[C]One and [F]two",
	"[G]Three and [C]four",
	"",
	"Verse 2",
	"[C]Five and [F]six and seven and eight and nine and [G]ten and eleven",
	"",
	"Outro",
	"| C | F | G | C |",
), "gig.txt", lines(
	"The Crown",
	"doors at 8",
	"",
	"Set 1",
	"grace.txt Eb",
	"straight in",
	"The Long Road D",
	"",
	"Break 20 min",
	"",
	"Encore",
	"Jo swaps to mandolin",
	"fair.txt",
))

// playerFor makes a player for gig.txt among the given files, in a window w
// letters wide and h rows high, at 21:42 and 30 seconds.
func playerFor(t *testing.T, files map[string]string, st style, w, h int) *player {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := readSetlist([]byte(files["gig.txt"]), dir)
	if len(r.problems) > 0 {
		t.Fatalf("setlist: %q", r.problems)
	}
	p := &player{list: r.list, st: st, now: func() time.Time { return time.Date(2026, 12, 12, 21, 42, 30, 0, time.UTC) }}
	p.layout(w, h)
	return p
}

// window reads a frame as the rows of the window it draws, from the top,
// leaving out the blank ones between the chart and the last row.
func window(t *testing.T, frame string, h int) string {
	t.Helper()
	rows := strings.Split(strings.TrimPrefix(frame, "\x1b[2J"), "\x1b[K")
	if len(rows) != h+1 || rows[h] != "" {
		t.Fatalf("frame draws %d rows for a window of %d: %q", len(rows)-1, h, frame)
	}
	rows = rows[:h]
	for y := range rows {
		at := fmt.Sprintf("\x1b[%d;1H", y+1)
		if !strings.HasPrefix(rows[y], at) {
			t.Fatalf("row %d of the frame isn't put in its place: %q", y+1, rows[y])
		}
		rows[y] = strings.TrimPrefix(rows[y], at)
	}
	last := h - 1
	for last > 0 && rows[last-1] == "" {
		last--
	}
	return strings.Join(append(rows[:last:last], rows[h-1]), "\n") + "\n"
}

func TestPlayingTheGig(t *testing.T) {
	p := playerFor(t, playSongs, style{}, 40, 10)
	var got []string
	for {
		got = append(got, window(t, p.frame(), 10))
		if !p.move(onward) {
			break
		}
	}
	want := []string{
		lines(
			"The Crown",
			"doors at 8",
			"",
			"Page Down moves on, Page Up goes back",
			"n jumps to the next song, p to the one",
			"    before",
			"q leaves",
			"Set 1 next: Amazing Grace, Eb     21:42",
		),
		lines(
			"Amazing Grace   Key: Eb",
			"",
			" Eb     Ab",
			"Amazing grace",
			"",
			"(straight in)",
			"-- Next: The Long Road, D --      21:42",
		),
		lines(
			"The Long Road   Key: D",
			"",
			"[Verse 1]",
			"D       G",
			"One and two",
			"A         D",
			"Three and four",
			"-- More (screen 1 of 2) --        21:42",
		),
		lines(
			"[Verse 2]",
			"D        G",
			"Five and six and seven and eight and",
			"             A",
			"    nine and ten and eleven",
			"",
			"[Outro]",
			"| D | G | A | D |",
			"-- Next: Break - 20:00 --         21:42",
		),
		lines(
			"Break - 20:00",
			"Back on at 22:02",
			"Encore next: Scarborough Fai, Am  21:42",
		),
		lines(
			"(Jo swaps to mandolin)",
			"",
			"Scarborough Fair   Key: Am",
			"",
			"Am      G",
			"Are you going",
			"-- End of the gig --              21:42",
		),
	}
	if len(got) != len(want) {
		t.Fatalf("%d screens, want %d:\n%s", len(got), len(want), strings.Join(got, "-----\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("screen %d:\n%s\nwant:\n%s", i+1, got[i], want[i])
		}
	}

	// Page Up goes back through the same screens, to the last of a song
	// from the first of the next.
	for i := len(want) - 2; i >= 0; i-- {
		if !p.move(back) {
			t.Fatalf("no going back from screen %d", i+2)
		}
		check(t, window(t, p.frame(), 10), want[i])
	}
	if p.move(back) {
		t.Error("went back from the first screen")
	}
	p.move(toEnd)
	check(t, window(t, p.frame(), 10), want[len(want)-1])
	p.move(toStart)
	check(t, window(t, p.frame(), 10), want[0])
}

// On stage the top of a song is its title and key on one row, so that the
// first verse comes up with it: the band and the length, which nobody plays
// from, are left to the charts that are printed.
func TestTopOfASongOnStage(t *testing.T) {
	files := with(gigSongs, "gig.txt", "Set 1\nharbour.txt A\nharbour.txt\nwords.txt\nwords.txt D\nnokey.txt\n",
		"harbour.txt", lines(
			"Harbour Road",
			"The Saltmen",
			"Key: G",
			"Capo: 2",
			"Tempo: 96",
			"Time: 6/8",
			"Length: 3:40",
			"",
			"Verse 1",
			"[G]Down the harbour [C]road",
		),
		"words.txt", "Shanty\nTrad\nLength: 2:00\n\nHaul away\n",
		"nokey.txt", "[G]Rock me [D]mama\n",
	)
	// top is the first screen of each song in turn, down to the blank row
	// under its top.
	top := func(st style, w int) (tops []string) {
		p := playerFor(t, files, st, w, 20)
		for i := range p.parts[1:] {
			p.part, p.screen = i+1, 0
			text, _, _ := strings.Cut(window(t, p.frame(), 20), "\n\n")
			tops = append(tops, text)
		}
		return tops
	}
	got, want := top(style{}, 60), []string{
		"Harbour Road   Key: A\nCapo: 2   Tempo: 96   Time: 6/8",
		"Harbour Road   Key: G\nCapo: 2   Tempo: 96   Time: 6/8",
		"Shanty",
		"Shanty   Key: D",
		"G       D\nRock me mama\n-- End of the gig --" + strings.Repeat(" ", 13) + "Set 1, song 5 of 5   21:42\n",
	}
	if !slices.Equal(got, want) {
		t.Errorf("60 wide:\n got %q\nwant %q", got, want)
	}

	// The title is picked out, and the key is not.
	check(t, top(style{on: true}, 60)[0], "\x1b[1;4mHarbour Road\x1b[0m   Key: A\nCapo: 2   Tempo: 96   Time: 6/8")

	// What a row is too narrow for goes on rows of its own. The last
	// column of the window is left alone, as it is by the lines of the song.
	check(t, top(style{}, 32)[0], "Harbour Road   Key: A\nCapo: 2   Tempo: 96   Time: 6/8")
	check(t, top(style{}, 31)[0], "Harbour Road   Key: A\nCapo: 2\nTempo: 96\nTime: 6/8")
	check(t, top(style{}, 22)[0], "Harbour Road   Key: A\nCapo: 2\nTempo: 96\nTime: 6/8")
	check(t, top(style{}, 21)[0], "Harbour Road\nKey: A\nCapo: 2\nTempo: 96\nTime: 6/8")

	// However many rows the top takes, the lines under it are counted the
	// same, which is how a place in the song is kept in a window of
	// another width.
	for _, width := range []int{59, 30, 20} {
		wide := stageRows(parseSong([]byte(files["harbour.txt"])), "A", keyMap{}, style{}, 0)
		rows := stageRows(parseSong([]byte(files["harbour.txt"])), "A", keyMap{}, style{}, width)
		if a, b := wide[len(wide)-1], rows[len(rows)-1]; a.src != b.src {
			t.Errorf("%d wide the last row, %q, is line %d; with no limit it is line %d", width, b.text, b.src, a.src)
		}
	}

	// The charts that are printed have the top of the song as it was.
	out, errOut, code := charts(t, files, "-width", "60")
	if code != 0 || !strings.Contains(out, lines("Harbour Road", "The Saltmen", "Key: A (moved from G)", "Capo: 2", "Tempo: 96", "Time: 6/8", "Length: 3:40", "", "[Verse 1]")) {
		t.Errorf("code %d, stderr %q, charts:\n%s", code, errOut, out)
	}
}

// A first verse that fits under the one row comes up with the title, where
// the four rows a printed chart has over it would have taken the screen.
func TestFirstVerseComesUpWithTheTitle(t *testing.T) {
	song := lines(
		"Harbour Road",
		"The Saltmen",
		"Key: G",
		"Length: 3:40",
		"",
		"Verse 1",
		"[G]Down the harbour [C]road",
		"[G]Past the chandler's [D]door",
		"[G]Where the boats come [C]in",
		"[G]On the [D]evening [G]tide",
		"",
		"Verse 2",
		"[G]Up the harbour [C]road",
		"[G]When the nets are [D]dry",
	)
	p := playerFor(t, with(gigSongs, "harbour.txt", song, "gig.txt", "Harbour Road A\n"), style{}, 40, 12)
	p.move(onward)
	check(t, window(t, p.frame(), 12), lines(
		"Harbour Road   Key: A",
		"",
		"[Verse 1]",
		"A                D",
		"Down the harbour road",
		"A                   E",
		"Past the chandler's door",
		"A                    D",
		"Where the boats come in",
		"A      E       A",
		"On the evening tide",
		"-- More (screen 1 of 2) --        21:42",
	))
	if rows := chartRows(parseSong([]byte(song)), "Key: A (moved from G)", keyMap{}, style{}, 39); screens(rows, 11)[:44] != "Harbour Road The Saltmen Key: A (moved from " {
		t.Errorf("the printed chart is divided %s", screens(rows, 11))
	}
}

// From across a stage the setlist's notes are the first thing to miss and
// the last that can be, so they are the boldest thing on the screen: the
// only rows both heavy and on a solid block.
func TestNotesAreTheBoldestThingOnStage(t *testing.T) {
	files := with(playSongs, "gig.txt", lines(
		"The Crown",
		"",
		"Set 1",
		"capo off, and Jo swaps to mandolin for the whole of this set",
		"grace.txt Eb",
		"capo 2",
		"Break 5 min",
		"The Long Road D",
		"",
		"Break 20 min",
		"back on at ten",
		"",
		"Encore",
		"fair.txt",
	))
	p := playerFor(t, files, style{on: true}, 40, 12)
	var got []string
	for moved := true; moved; moved = p.move(onward) {
		for _, text := range strings.Split(window(t, p.frame(), 12), "\n") {
			if strings.Contains(text, ";7m") || strings.Contains(text, "[2m") {
				got = append(got, text)
			}
		}
	}
	want := []string{
		"\x1b[2mPage Down moves on, Page Up goes back\x1b[0m",
		"\x1b[2mn jumps to the next song, p to the one\x1b[0m",
		"    \x1b[2mbefore\x1b[0m",
		"\x1b[2mq leaves\x1b[0m",
		"\x1b[1;7m(capo off, and Jo swaps to mandolin for\x1b[0m",
		"    \x1b[1;7mthe whole of this set)\x1b[0m",
		"\x1b[1;7m(capo 2)\x1b[0m",
		"\x1b[1;7m(Break - 5:00)\x1b[0m",
		"\x1b[1;7m(back on at ten)\x1b[0m",
	}
	if !slices.Equal(got, want) {
		t.Errorf("faint and loud rows:\n got %q\nwant %q", got, want)
	}

	// Without the means to pick them out they are as -charts has them,
	// and -charts has them faint as before.
	p = playerFor(t, files, style{}, 40, 12)
	p.move(onward)
	if text := window(t, p.frame(), 12); !strings.Contains(text, "\n(capo 2)\n(Break - 5:00)\n") {
		t.Errorf("notes with no styling:\n%s", text)
	}
	out, _, _ := renderCharts(p.list, style{on: true}, 39)
	if !strings.Contains(out, "\x1b[2m(capo 2)\x1b[0m\n\x1b[2m(Break - 5:00)\x1b[0m\n") || strings.Contains(out, ";7m") {
		t.Errorf("printed charts:\n%q", out)
	}
}

// A song that is dropped is passed over with one key, from whichever of its
// screens is showing, and another key goes back a song.
func TestJumpingFromSongToSong(t *testing.T) {
	p := playerFor(t, playSongs, style{}, 40, 10)
	// top does what the keys ask and gives the first row then on the screen.
	top := func(moves ...move) string {
		t.Helper()
		for _, m := range moves {
			p.move(m)
		}
		return strings.SplitN(window(t, p.frame(), p.h), "\n", 2)[0]
	}
	steps := []struct {
		name  string
		moves []move
		want  string
	}{
		{"from the gig's name to the first song", []move{skip}, "Amazing Grace   Key: Eb"},
		{"to the second", []move{skip}, "The Long Road   Key: D"},
		{"on to its second screen", []move{onward}, "[Verse 2]"},
		{"back a song from there", []move{skipBack}, "Amazing Grace   Key: Eb"},
		{"and on a song", []move{skip}, "The Long Road   Key: D"},
		{"from its second screen to what follows it, a break", []move{onward, skip}, "Break - 20:00"},
		{"back to the start of the song, not its last screen", []move{skipBack}, "The Long Road   Key: D"},
		{"past the break to the encore", []move{skip, skip}, "(Jo swaps to mandolin)"},
		{"no further than the last song", []move{skip}, "(Jo swaps to mandolin)"},
		{"back to the break", []move{skipBack}, "Break - 20:00"},
		{"back to the gig's name", []move{skipBack, skipBack, skipBack}, "The Crown"},
		{"and no further", []move{skipBack}, "The Crown"},
	}
	for _, step := range steps {
		if got := top(step.moves...); got != step.want {
			t.Fatalf("%s: the screen starts %q, want %q", step.name, got, step.want)
		}
	}

	// Nothing is drawn again for a jump that goes nowhere, and one that
	// lands on the first screen of a part with several starts at its top.
	if p.move(skipBack) || !p.move(toEnd) || p.move(skip) {
		t.Error("a jump with nowhere to go says the screen changed")
	}
	p = playerFor(t, playSongs, style{}, 40, 4)
	if top(onward) == "The Crown" || top(skipBack) != "The Crown" {
		t.Errorf("p on a later screen of the gig's name and notes leaves %q at the top", top())
	}
}

// A direction in a song is as plain as the words on stage, however the song
// file writes it, and the printed chart has it as before.
func TestDirectionsInASongArePlainOnStage(t *testing.T) {
	song := lines(
		"Harbour Road",
		"Key: G",
		"",
		"Verse 1",
		"[G]Down the harbour [C]road",
		"{comment: let ring}",
		"(slow down)",
		"{ci: softly, and a good deal slower than you think it wants}",
		"G  D  Em  C  (hold)",
	)
	p := playerFor(t, with(gigSongs, "harbour.txt", song, "gig.txt", "Harbour Road\n"), style{on: true}, 40, 16)
	p.move(onward)
	check(t, window(t, p.frame(), 16), lines(
		"\x1b[1;4mHarbour Road\x1b[0m   Key: G",
		"",
		"\x1b[1m[Verse 1]\x1b[0m",
		"\x1b[1mG\x1b[0m                \x1b[1mC\x1b[0m",
		"Down the harbour road",
		"(let ring)",
		"(slow down)",
		"(softly, and a good deal slower than",
		"    you think it wants)",
		"\x1b[1mG\x1b[0m  \x1b[1mD\x1b[0m  \x1b[1mEm\x1b[0m  \x1b[1mC\x1b[0m  (hold)",
		"\x1b[7mEnd of the gig"+strings.Repeat(" ", 6)+"Song 1 of 1   21:42\x1b[0m",
	))
	out, _, _ := renderCharts(p.list, style{on: true}, 39)
	if !strings.Contains(out, "\x1b[2m(let ring)\x1b[0m\n(slow down)\n\x1b[2m(softly, and a good deal slower than\x1b[0m\n") {
		t.Errorf("printed chart:\n%q", out)
	}
}

// The screen for a break says when the band is back on: the length of the
// break after the screen is reached.
func TestBreakSaysWhenTheBandIsBackOn(t *testing.T) {
	at := time.Date(2026, 12, 12, 21, 42, 30, 0, time.Local)
	clock := func(hour, minute, second int) { at = time.Date(2026, 12, 12, hour, minute, second, 0, time.Local) }
	playing := func(setlist string) *player {
		t.Helper()
		p := playerFor(t, with(playSongs, "gig.txt", setlist), style{}, 40, 10)
		p.now = func() time.Time { return at }
		return p
	}
	// shown does what the keys ask and gives the screen without its last row.
	shown := func(p *player, moves ...move) string {
		t.Helper()
		for _, m := range moves {
			p.move(m)
		}
		rows := strings.Split(window(t, p.frame(), p.h), "\n")
		return strings.Join(rows[:len(rows)-2], "\n")
	}

	p := playing(playSongs["gig.txt"])
	check(t, shown(p, skip, skip, skip), "Break - 20:00\nBack on at 22:02")

	// The time is from when the screen was reached, however long it has
	// been up since and whatever size the window is made.
	clock(21, 50, 0)
	check(t, shown(p), "Break - 20:00\nBack on at 22:02")
	p.layout(30, 8)
	check(t, shown(p), "Break - 20:00\nBack on at 22:02")

	// A tap too many and a tap back leave it alone.
	check(t, shown(p, onward), "(Jo swaps to mandolin)\n\nScarborough Fair   Key: Am\n\nAm      G\nAre you going")
	clock(21, 51, 0)
	check(t, shown(p, back), "Break - 20:00\nBack on at 22:02")
	check(t, shown(p, skip, skipBack), "Break - 20:00\nBack on at 22:02")

	// Reached again from the song before, the break starts again: the
	// first time was a tap too many before the song was over.
	check(t, shown(p, back), "[Outro]\n| D | G | A | D |")
	clock(21, 55, 10)
	check(t, shown(p, onward), "Break - 20:00\nBack on at 22:15")
	clock(21, 58, 0)
	check(t, shown(p, skipBack, skip), "Break - 20:00\nBack on at 22:18")

	// Come to first from the set after, it starts then.
	clock(21, 42, 30)
	p = playing(playSongs["gig.txt"])
	check(t, shown(p, toEnd, back), "Break - 20:00\nBack on at 22:02")

	// The time is on the clock the setlist gives its start on, and goes
	// round past twelve or midnight.
	clock(23, 50, 0)
	check(t, shown(playing("On at 9:15\ngrace.txt\nBreak 20 min\nEncore\nfair.txt\n"), skip, skip), "Break - 20:00\nBack on at 12:10")
	check(t, shown(playing("On at 21:15\ngrace.txt\nBreak 20 min\nEncore\nfair.txt\n"), skip, skip), "Break - 20:00\nBack on at 0:10")
	clock(12, 50, 59)
	check(t, shown(playing("On at 9:15\ngrace.txt\nBreak 12:30\nEncore\nfair.txt\n"), skip, skip), "Break - 12:30\nBack on at 1:03")

	// Its notes come under it, and in a terminal it is as heavy as the
	// line over it.
	p = playing("grace.txt\nBreak 20 min\nback on sharp, the bar shuts at eleven\nEncore\nfair.txt\n")
	p.st = style{on: true}
	p.layout(40, 10)
	check(t, shown(p, skip, skip), "\x1b[1mBreak - 20:00\x1b[0m\n\x1b[1mBack on at 13:10\x1b[0m\n\n\x1b[1;7m(back on sharp, the bar shuts at\x1b[0m\n    \x1b[1;7meleven)\x1b[0m")

	// Only a break between sets has a screen and a time of its own. One in
	// the middle of a set is a note after the song before it, and a set of
	// notes with no songs isn't a break.
	p = playing("Set 1\ngrace.txt\nBreak 5 min\nThe Long Road\n\n[Raffle]\nwinners called from the stage\n\nEncore\nfair.txt\n")
	for moved := true; moved; moved = p.move(onward) {
		if text := shown(p); strings.Contains(text, "Back on") {
			t.Errorf("a time to be back on with no break between sets:\n%s", text)
		}
	}
	check(t, shown(p, toStart, skip, skip, skip), "Raffle\n\n(winners called from the stage)")

	// The printed charts have the break as before.
	out, _, _ := renderCharts(playing(playSongs["gig.txt"]).list, style{}, 39)
	if !strings.Contains(out, "\n-- Break - 20:00 --\n\n-- Encore, song 1 of 1 --\n") {
		t.Errorf("printed charts:\n%s", out)
	}
}

// After a break the gig can be taken up at a set, asked for by its name or
// by its number among the sets.
func TestOpeningAtASet(t *testing.T) {
	setlist := lines(
		"The Crown",
		"",
		"grace.txt",
		"",
		"Set 2  45:00",
		"Jo swaps to mandolin",
		"The Long Road D",
		"grace.txt Eb",
		"Break 5 min",
		"fair.txt",
		"",
		"Break 20 min",
		"back on sharp",
		"",
		"[Late Show]",
		"",
		"[Raffle]",
		"winners called from the stage",
		"",
		"Encore:",
		"fair.txt",
	)
	tests := []struct {
		asked string
		want  string // the top row of the screen it opens on, or nothing if there is no such set
	}{
		{"Set 2", "(Jo swaps to mandolin)"},
		{"set 2", "(Jo swaps to mandolin)"},
		{" SET  2 ", "(Jo swaps to mandolin)"},
		{"2", "(Jo swaps to mandolin)"}, // by name, which is the number it has on the screen
		{"1", "Amazing Grace   Key: G"},
		{"3", "Raffle"}, // the set with nothing in it isn't counted, nor are the breaks
		{"raffle", "Raffle"},
		{"4", "Scarborough Fair   Key: Am"},
		{"Encore", "Scarborough Fair   Key: Am"},
		{"encore:", "Scarborough Fair   Key: Am"},
		{"5", ""},
		{"0", ""},
		{"-1", ""},
		{"Set 3", ""},
		{"Late Show", ""},
		{"Break", ""},
		{"Set", ""},
		{"two", ""},
		{"!", ""}, // which is not the name of the set with no name
	}
	for _, tt := range tests {
		p := playerFor(t, with(playSongs, "gig.txt", setlist), style{}, 40, 12)
		set, names, found := p.list.findSet(tt.asked)
		if !slices.Equal(names, []string{"", "Set 2", "Raffle", "Encore"}) {
			t.Fatalf("-set %q: the sets to ask for are %q", tt.asked, names)
		}
		if !found {
			if tt.want != "" {
				t.Errorf("-set %q: no such set", tt.asked)
			}
			continue
		}
		p.open(set)
		if got := strings.SplitN(window(t, p.frame(), 12), "\n", 2)[0]; got != tt.want {
			t.Errorf("-set %q opens on %q, want %q", tt.asked, got, tt.want)
		}
	}

	// What comes before the set is there to go back to, and the set runs
	// on from its first song as it would have.
	p := playerFor(t, with(playSongs, "gig.txt", setlist), style{}, 40, 12)
	set, _, _ := p.list.findSet("2")
	p.open(set)
	rows := strings.Split(window(t, p.frame(), 12), "\n")
	check(t, rows[len(rows)-2], "-- More (screen 1 of 2) --        21:42")
	p.move(back)
	rows = strings.Split(window(t, p.frame(), 12), "\n")
	check(t, rows[0]+"\n"+rows[len(rows)-2], "Amazing Grace   Key: G\nSet 2 next: The Long Road, D      21:42")
	p.move(toStart)
	check(t, strings.SplitN(window(t, p.frame(), 12), "\n", 2)[0], "The Crown")
}

func TestLastRowOfThePlayer(t *testing.T) {
	// last is the bottom row once the keys have been pressed.
	last := func(st style, w int, moves ...move) string {
		t.Helper()
		p := playerFor(t, playSongs, st, w, 14)
		for _, m := range moves {
			p.move(m)
		}
		rows := strings.Split(window(t, p.frame(), 14), "\n")
		return rows[len(rows)-2]
	}
	// The time of day is at the far end, with which song this is in front
	// of it where there is room for both.
	check(t, last(style{}, 60, onward, onward), "-- More (screen 1 of 2) --"+strings.Repeat(" ", 7)+"Set 1, song 2 of 2   21:42")
	check(t, last(style{}, 55, onward, onward), "-- More (screen 1 of 2) --"+strings.Repeat(" ", 2)+"Set 1, song 2 of 2   21:42")
	check(t, last(style{}, 54, onward, onward), "-- More (screen 1 of 2) --"+strings.Repeat(" ", 22)+"21:42")

	// In a terminal the row is picked out the whole way across, short of
	// the last column.
	check(t, last(style{on: true}, 60, onward), "\x1b[7mNext: The Long Road, D"+strings.Repeat(" ", 11)+"Set 1, song 1 of 2   21:42\x1b[0m")
	check(t, last(style{on: true}, 40, onward), "\x1b[7mNext: The Long Road, D"+strings.Repeat(" ", 12)+"21:42\x1b[0m")

	// The time stays when the row is too long for the window. What gives
	// is the marks round what the row says, then the title of the next
	// song, and never the key after the title.
	check(t, last(style{}, 36, onward), "-- Next: The Long Road, D --  21:42")
	check(t, last(style{}, 35, onward), "Next: The Long Road, D"+strings.Repeat(" ", 7)+"21:42")
	check(t, last(style{}, 30, onward), "Next: The Long Road, D  21:42")
	check(t, last(style{}, 29, onward), "Next: The Long Roa, D  21:42")
	check(t, last(style{on: true}, 24, onward), "\x1b[7mNext: The Lon, D  21:42\x1b[0m")
	check(t, last(style{on: true}, 20), "\x1b[7mSet 1 ne, Eb  21:42\x1b[0m")
	check(t, last(style{}, 40, toEnd, skipBack), "Encore next: Scarborough Fai, Am  21:42")
	for w := 1; w < 20; w++ {
		if got := last(style{}, w); len(got) >= max(w, 2) {
			t.Errorf("%d wide, the last row is %q", w, got)
		}
	}
}

// The time is on the clock the setlist gives its start on.
func TestClockOfThePlayer(t *testing.T) {
	tests := []struct {
		start        string // the setlist's line, if it has one
		hour, minute int
		want         string
	}{
		{"", 21, 42, "21:42"},
		{"", 9, 5, "9:05"},
		{"", 0, 5, "0:05"},
		{"On at 9:15", 21, 42, "9:42"},
		{"On at 9:15", 9, 42, "9:42"},
		{"On at 9.15pm", 21, 42, "9:42"},
		{"On at 9:15", 0, 5, "12:05"},
		{"On at 9:15", 12, 0, "12:00"},
		{"On at 21:15", 21, 42, "21:42"},
		{"On at 21:15", 0, 5, "0:05"},
	}
	for _, tt := range tests {
		p := playerFor(t, with(gigSongs, "gig.txt", tt.start+"\ngrace.txt\n"), style{}, 40, 10)
		p.now = func() time.Time { return time.Date(2026, 12, 12, tt.hour, tt.minute, 59, 0, time.Local) }
		rows := strings.Split(window(t, p.frame(), 10), "\n")
		if got := rows[len(rows)-2]; !strings.HasSuffix(got, "  "+tt.want) {
			t.Errorf("%q at %d:%02d: the last row is %q, want it to end %q", tt.start, tt.hour, tt.minute, got, tt.want)
		}
	}
}

// A window of any size shows every row of every chart, none of them longer
// than the window is wide.
func TestPlayerFitsTheWindow(t *testing.T) {
	want := ""
	for _, w := range []int{80, 40, 25, 12} {
		for _, h := range []int{40, 12, 6, 2, 1} {
			p := playerFor(t, playSongs, style{}, w, h)
			var words []string
			for moved := true; moved; moved = p.move(onward) {
				rows := strings.Split(strings.TrimSuffix(window(t, p.frame(), h), "\n"), "\n")
				if h > 1 {
					rows = rows[:len(rows)-1]
				}
				for _, text := range rows {
					if n := len([]rune(text)); n >= w {
						t.Errorf("%d by %d: a row %d letters long: %q", w, h, n, text)
					}
					words = append(words, strings.Fields(text)...)
				}
			}
			// Where a line is broken changes the order its chords and
			// its words come in, and nothing else.
			slices.Sort(words)
			got := strings.Join(words, " ")
			if want == "" {
				want = got
			}
			if w >= 25 && got != want {
				// Narrower than that, long rows are cut off.
				t.Errorf("%d by %d shows\n%s\nand 80 by 40 shows\n%s", w, h, got, want)
			}
		}
	}
}

func TestPlayerKeepsItsPlaceInANewSizeOfWindow(t *testing.T) {
	p := playerFor(t, playSongs, style{}, 40, 10)
	for range 3 {
		p.move(onward)
	}
	p.layout(30, 7)
	check(t, window(t, p.frame(), 7), lines(
		"[Verse 2]",
		"D        G",
		"Five and six and seven and",
		"                       A",
		"    eight and nine and ten",
		"    and eleven",
		"More (screen 3 of 4)    21:42",
	))
	p.move(onward)
	p.layout(80, 30)
	check(t, window(t, p.frame(), 30), lines(
		"The Long Road   Key: D",
		"",
		"[Verse 1]",
		"D       G",
		"One and two",
		"A         D",
		"Three and four",
		"",
		"[Verse 2]",
		"D        G                                    A",
		"Five and six and seven and eight and nine and ten and eleven",
		"",
		"[Outro]",
		"| D | G | A | D |",
		"-- Next: Break - 20:00 --"+strings.Repeat(" ", 28)+"Set 1, song 2 of 2   21:42",
	))
}

type writerFunc func([]byte)

func (f writerFunc) Write(data []byte) (int, error) {
	f(data)
	return len(data), nil
}

func TestPlayerIsRunByTheKeyboard(t *testing.T) {
	p := playerFor(t, playSongs, style{}, 40, 10)
	w, h := 40, 10
	frames := make(chan string, 8)
	keys, tick, done := make(chan []byte), make(chan time.Time), make(chan error, 1)
	go func() {
		done <- p.run(writerFunc(func(data []byte) { frames <- string(data) }), keys, nil, tick,
			func() (int, int, bool) { return w, h, true })
	}()
	// top is the first row of the next frame to be drawn.
	top := func() string {
		t.Helper()
		select {
		case frame := <-frames:
			return strings.SplitN(window(t, frame, h), "\n", 2)[0]
		case <-time.After(5 * time.Second):
			t.Fatal("nothing was drawn")
			return ""
		}
	}
	press := func(key string) { keys <- []byte(key) }

	check(t, top(), "The Crown")
	press("\x1b[6~")
	check(t, top(), "Amazing Grace   Key: Eb")
	press("\x1b[6~")
	check(t, top(), "The Long Road   Key: D")
	press("\x1b[5~")
	check(t, top(), "Amazing Grace   Key: Eb")

	// Two presses read at once are both acted on, and the screen is drawn
	// once.
	press("\x1b[6~\x1b[6~")
	check(t, top(), "[Verse 2]")

	// Nothing is drawn when the window is the size it was, nor past the
	// last screen. A new size is fitted at the next tick.
	tick <- time.Now()
	press("\x1b[F")
	check(t, top(), "(Jo swaps to mandolin)")
	press("\x1b[6~")
	press("\x1b[5~")
	check(t, top(), "Break - 20:00")
	press("\x1b[5~")
	check(t, top(), "[Verse 2]")
	w, h = 30, 7
	tick <- time.Now()
	select {
	case frame := <-frames:
		if !strings.HasPrefix(frame, "\x1b[2J") {
			t.Errorf("the window isn't cleared for its new size: %q", frame)
		}
		check(t, strings.SplitN(window(t, frame, h), "\n", 2)[0], "[Verse 2]")
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was drawn for the new size of window")
	}
	press("\x1b[6~")
	check(t, top(), "[Outro]")

	// The bottom row alone is drawn again once the minute has changed,
	// and not at a tick before that.
	start := p.now()
	var later atomic.Int64
	p.now = func() time.Time { return start.Add(time.Duration(later.Load()) * time.Second) }
	tick <- time.Now()
	later.Store(29)
	tick <- time.Now()
	later.Store(30)
	tick <- time.Now()
	select {
	case row := <-frames:
		check(t, row, "\x1b[7;1HNext: Break - 20:00     21:43\x1b[K")
	case <-time.After(5 * time.Second):
		t.Fatal("the time wasn't drawn again")
	}
	tick <- time.Now()

	press("q")
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("leaving: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("q didn't leave")
	}
	if len(frames) != 0 {
		t.Errorf("drawn after leaving: %q", <-frames)
	}
}

func TestPlayerStopsWhenTheKeyboardIsGone(t *testing.T) {
	p := playerFor(t, playSongs, style{}, 40, 10)
	keys := make(chan []byte)
	close(keys)
	if err := p.run(writerFunc(func([]byte) {}), keys, nil, nil, nil); err != nil {
		t.Error(err)
	}
	stop := make(chan os.Signal, 1)
	stop <- os.Interrupt
	if err := p.run(writerFunc(func([]byte) {}), nil, stop, nil, nil); err != nil {
		t.Error(err)
	}
}

func TestPlayInvocations(t *testing.T) {
	dir := t.TempDir()
	for name, text := range with(gigSongs, "gig.txt", "grace.txt Eb\n", "bad.txt", "grace.txt Xb\n", "sets.txt", "grace.txt Eb\n\nBreak 20 min\n\nSet 2\nfair.txt\n") {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list := filepath.Join(dir, "gig.txt")
	tests := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-play"}, 2, "-play goes with -setlist"},
		{[]string{filepath.Join(dir, "grace.txt"), "-play"}, 2, "-play goes with -setlist"},
		{[]string{"-setlist", "-", "-play"}, 2, "give the setlist's file"},
		{[]string{"-setlist", list, "-play", "-width", "40"}, 2, "-width doesn't go with -play"},
		{[]string{"-setlist", list, "-play", "-key", "G"}, 2, "-key doesn't go with -setlist"},
		{[]string{"-setlist", list, "-set", "2"}, 2, "-set goes with -play"},
		{[]string{"-setlist", list, "-charts", "-set", "2"}, 2, "-set goes with -play"},
		{[]string{filepath.Join(dir, "grace.txt"), "-set", "2"}, 2, "-set goes with -play"},
		{[]string{"-setlist", filepath.Join(dir, "sets.txt"), "-play", "-set", "3"}, 1, `there is no set called "3" in ` + filepath.Join(dir, "sets.txt") + `. Its sets, in order: one with no name, "Set 2". A set can also be asked for by its number in that order, as in "-set 2".`},
		{[]string{"-setlist", filepath.Join(dir, "sets.txt"), "-play", "-set", "Set 2"}, 1, "has to be run in a terminal window"},
		{[]string{"-set", "1", "-setlist", filepath.Join(dir, "sets.txt"), "-play"}, 1, "has to be run in a terminal window"},
		{[]string{"-setlist", list, "-play"}, 1, "has to be run in a terminal window"},
		{[]string{"-setlist", list, "-charts", "-play"}, 1, "has to be run in a terminal window"},
		// What is wrong with the setlist is said as it is without -play.
		{[]string{"-setlist", filepath.Join(dir, "bad.txt"), "-play"}, 1, "can't make a running order"},
	}
	for _, tt := range tests {
		var out, errOut bytes.Buffer
		code := run(tt.args, strings.NewReader(""), &out, &errOut, screen{})
		if code != tt.code || out.Len() != 0 || !strings.Contains(errOut.String(), tt.want) {
			t.Errorf("segue %v: code %d, stdout %q, stderr %q", tt.args, code, out.String(), errOut.String())
		}
	}
}
