package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// gig writes the given files into a fresh folder and runs segue -setlist on
// the one called gig.txt.
func gig(t *testing.T, files map[string]string) (stdout, stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code = run([]string{"-setlist", filepath.Join(dir, "gig.txt")}, nil, &out, &errOut, screen{})
	return out.String(), strings.ReplaceAll(errOut.String(), dir+string(filepath.Separator), ""), code
}

func runningOrder(t *testing.T, files map[string]string) string {
	t.Helper()
	out, errOut, code := gig(t, files)
	if code != 0 || errOut != "" {
		t.Fatalf("segue -setlist: code %d, stderr %q", code, errOut)
	}
	return out
}

var gigSongs = map[string]string{
	"grace.txt":       "Amazing Grace\nKey: G\nLength: 3:30\n\nA[G]mazing [C]grace\n",
	"fair.txt":        "Scarborough Fair\nKey: Am\nLength: 4:10\n\n[Am]Are you [G]going\n",
	"wagon wheel.txt": "{title: Wagon Wheel}\n{key: A}\n{duration: 252}\n[A]Rock me [E]mama\n",
	"blues in a":      "Key: A\nLength: 12:05\n[A7]Woke up [D7]this morning\n",
}

func with(files map[string]string, more ...string) map[string]string {
	out := map[string]string{}
	for name, text := range files {
		out[name] = text
	}
	for i := 0; i+1 < len(more); i += 2 {
		out[more[i]] = more[i+1]
	}
	return out
}

func TestRunningOrder(t *testing.T) {
	setlist := lines(
		"Saturday at the Crown",
		"12/12, doors at 8",
		"",
		"# first set is the quiet one",
		"Set 1",
		"grace.txt        Eb",
		"fair.txt",
		"",
		"wagon wheel.txt\tA#\t5:00",
		"",
		"Set 2 (electric):",
		"blues in a",
		"fair.txt  3:59  e",
		"[Encore]",
		"grace.txt",
	)
	check(t, runningOrder(t, with(gigSongs, "gig.txt", setlist)), lines(
		"Saturday at the Crown",
		"12/12, doors at 8",
		"",
		"Set 1 - 12:40",
		"  1  Amazing Grace     Eb   3:30",
		"  2  Scarborough Fair  Am   4:10",
		"  3  Wagon Wheel       Bb   5:00",
		"",
		"Set 2 (electric) - 16:04",
		"  1  blues in a        A   12:05",
		"  2  Scarborough Fair  Em   3:59",
		"",
		"Encore - 3:30",
		"  1  Amazing Grace     G    3:30",
	))
}

func TestRunningOrderWithoutTitleOrSets(t *testing.T) {
	// Windows line endings, and a song file named with its full path.
	dir := t.TempDir()
	song := filepath.Join(dir, "elsewhere.txt")
	if err := os.WriteFile(song, []byte(gigSongs["grace.txt"]), 0o644); err != nil {
		t.Fatal(err)
	}
	setlist := "\ufefffair.txt Dm\r\n" + song + " F\r\n"
	check(t, runningOrder(t, with(gigSongs, "gig.txt", setlist)), lines(
		"Set - 7:40",
		"  1  Scarborough Fair  Dm  4:10",
		"  2  Amazing Grace     F   3:30",
	))
}

func TestSetTimeSaysWhatItLeavesOut(t *testing.T) {
	files := with(gigSongs,
		"nolength.txt", "No Length\nKey: D\n\n[D]La [G]la\n",
		"badlength.txt", "Bad Length\nKey: D\nLength: four minutes\n\n[D]La [G]la\n",
		"words.txt", "Just Words\n\nLa la la\nla la la\n",
		"gig.txt", lines(
			"Set 1", "grace.txt", "nolength.txt", "badlength.txt",
			"Set 2", "nolength.txt",
			"Set 3", "words.txt", "words.txt G",
			"Set 4",
		))
	out, errOut, code := gig(t, files)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	check(t, out, lines(
		"Set 1 - 3:30 and 2 songs with no length",
		"  1  Amazing Grace  G  3:30",
		"  2  No Length      D     ?",
		"  3  Bad Length     D     ?",
		"",
		"Set 2 - 1 song with no length",
		"  1  No Length      D     ?",
		"",
		"Set 3 - 2 songs with no length",
		// Nothing says what key the first is in; the second has the
		// setlist's word for it.
		"  1  Just Words     ?     ?",
		"  2  Just Words     G     ?",
		"",
		"Set 4 - no songs",
	))
	if want := "segue: gig.txt, line 4: can't read the length \"four minutes\" that badlength.txt gives"; !strings.HasPrefix(errOut, want) || strings.Count(errOut, "\n") != 1 {
		t.Errorf("stderr %q, want it to start %q", errOut, want)
	}
}

func TestSetlistKeysAreReadTheWayKeyOptionReadsThem(t *testing.T) {
	unkeyedMinor := "Unkeyed Minor\n\n[Am]La [Dm]la [E7]la [Am]la\n"
	unkeyedMajor := "Unkeyed Major\n\n[G]La [C]la [D]la [G]la\n"

	// A bare key name follows the song, and a key nobody writes gets its
	// usual name.
	out := runningOrder(t, with(gigSongs, "gig.txt", lines("fair.txt C", "fair.txt Gb", "grace.txt D#", "grace.txt Cmaj")))
	check(t, out, lines(
		"Set - 15:20",
		"  1  Scarborough Fair  Cm   4:10",
		"  2  Scarborough Fair  F#m  4:10",
		"  3  Amazing Grace     Eb   3:30",
		"  4  Amazing Grace     C    3:30",
	))

	// Major for a minor song, or the other way about, is a mistake.
	out, errOut, code := gig(t, with(gigSongs, "gig.txt", lines("Set 1", "grace.txt Em", "fair.txt Am", "fair.txt Cmaj")))
	if code != 1 || out != "" {
		t.Errorf("code %d, stdout %q", code, out)
	}
	check(t, errOut, lines(
		"segue: can't make a running order from gig.txt:",
		"  line 2: Amazing Grace is in G major, but Em is a minor key; write E to keep it major",
		"  line 4: Scarborough Fair is in A minor, but C is a major key; write Cm to keep it minor",
	))

	// When the song file doesn't name its key, the guess made from its
	// chords is owned up to wherever it decides something.
	out, errOut, code = gig(t, map[string]string{"minor.txt": unkeyedMinor, "major.txt": unkeyedMajor,
		"gig.txt": lines("minor.txt E", "minor.txt Em", "major.txt A", "major.txt")})
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	check(t, out, lines(
		"Set - 4 songs with no length",
		"  1  Unkeyed Minor  Em  ?",
		"  2  Unkeyed Minor  Em  ?",
		"  3  Unkeyed Major  A   ?",
		"  4  Unkeyed Major  ?   ?",
	))
	if !strings.HasPrefix(errOut, "segue: gig.txt, line 1: E is shown as Em, because going by its chords Unkeyed Minor is in a minor key.") || strings.Count(errOut, "\n") != 1 {
		t.Errorf("stderr %q", errOut)
	}
	_, errOut, code = gig(t, map[string]string{"major.txt": unkeyedMajor, "gig.txt": "major.txt Bm\n"})
	if code != 1 || !strings.Contains(errOut, "line 1: Bm is a minor key, but going by its chords Unkeyed Major is in G major.") || !strings.Contains(errOut, `"Key: Em"`) {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

func TestSetlistLinesThatCannotBeRead(t *testing.T) {
	out, errOut, code := gig(t, with(gigSongs, "gig.txt", lines(
		"The Crown",
		"Saturday",
		"grase.txt Eb",
		"",
		"Set 1",
		"grace.txt H",
		"fair.txt Em 4:10 loud",
		"wagon wheel.txt G Em",
		"Interval",
		"grace.txt 3:5",
		"grace.txt",
	)))
	if code != 1 || out != "" {
		t.Errorf("code %d, stdout %q", code, out)
	}
	song := func(file string) string {
		return `. A song's line is the song, then the key, then the length, as in "` + file + ` Eb 3:40"; a note that starts with a song's name goes in round brackets`
	}
	check(t, errOut, lines(
		"segue: can't make a running order from gig.txt:",
		`  line 3: there is no song called "grase.txt"; the nearest is grace.txt. If the line is a note, put it in round brackets`,
		`  line 6: can't tell what "H" is after grace.txt`+song("grace.txt"),
		`  line 7: can't tell what "Em 4:10 loud" is after fair.txt`+song("fair.txt"),
		`  line 8: can't tell what "G" is after wagon wheel.txt`+song("wagon wheel.txt"),
		`  line 10: can't tell what "3:5" is after grace.txt`+song("grace.txt"),
	))

	// A mistyped first line is not passed off as the gig's name.
	_, errOut, code = gig(t, with(gigSongs, "gig.txt", lines("grase.txt Eb", "grace.txt")))
	if code != 1 || !strings.Contains(errOut, `line 1: there is no song called "grase.txt"; the nearest is grace.txt`) {
		t.Errorf("mistyped first song: code %d, stderr %q", code, errOut)
	}

	for _, text := range []string{"", "The Crown\n\nSet 1\n\nSet 2\n", "The Crown\n\nSet 1\nJo on fiddle\n"} {
		out, errOut, code = gig(t, map[string]string{"gig.txt": text})
		if code != 1 || out != "" || !strings.Contains(errOut, "no songs in gig.txt") {
			t.Errorf("setlist %q: code %d, stdout %q, stderr %q", text, code, out, errOut)
		}
	}
}

func TestSetlistInvocations(t *testing.T) {
	dir := t.TempDir()
	for name, text := range with(gigSongs, "gig.txt", "grace.txt Eb\n") {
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
		{[]string{"-setlist", list, filepath.Join(dir, "grace.txt")}, 2, "without a song file"},
		{[]string{filepath.Join(dir, "grace.txt"), "-setlist", list}, 2, "without a song file"},
		{[]string{"-setlist", list, "-key", "G"}, 2, "-key doesn't go with -setlist"},
		{[]string{"-up", "0", "-setlist", list}, 2, "-up doesn't go with -setlist"},
		{[]string{"-setlist", list, "-charts", "-save", filepath.Join(dir, "new.txt")}, 2, "-save doesn't go with -setlist"},
		{[]string{"-setlist", list, "-width", "60"}, 2, "-width goes with -charts"},
		{[]string{"-setlist", list, "-charts", "-width", "-5"}, 2, "has to be a number of letters"},
		{[]string{filepath.Join(dir, "grace.txt"), "-charts"}, 2, "-charts goes with -setlist"},
		{[]string{"-setlist"}, 2, "-setlist"},
		{[]string{"-setlist", filepath.Join(dir, "friday.txt")}, 1, "there is no setlist at"},
		{[]string{"-setlist", dir}, 1, dir},
	}
	for _, tt := range tests {
		var out, errOut bytes.Buffer
		code := run(tt.args, strings.NewReader(""), &out, &errOut, screen{})
		if code != tt.code || out.Len() != 0 || !strings.Contains(errOut.String(), tt.want) {
			t.Errorf("segue %v: code %d, stdout %q, stderr %q", tt.args, code, out.String(), errOut.String())
		}
	}

	// A setlist on standard input names its songs from the current folder.
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	if code := run([]string{"-setlist", "-"}, strings.NewReader("Set 1\ngrace.txt A\n"), &out, &errOut, screen{}); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
	check(t, out.String(), lines("Set 1 - 3:30", "  1  Amazing Grace  A  3:30"))

	out.Reset()
	run([]string{"-setlist", "gig.txt"}, nil, &out, &errOut, screen{styled: true})
	check(t, out.String(), lines("\x1b[1mSet - 3:30\x1b[0m", "  1  Amazing Grace  \x1b[1mEb\x1b[0m  3:30"))
}

func TestExampleSetlist(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-setlist", filepath.Join("examples", "saturday.txt")}, nil, &out, &errOut, screen{}); code != 0 || errOut.Len() != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
	check(t, out.String(), lines(
		"Saturday at the Crown",
		"",
		"Set 1 - 3:30: 41:30 under 45:00",
		"  9:15  1  Amazing Grace     Eb  3:30",
		"  9:18     ends",
		"",
		"Break - 20:00",
		"",
		"Set 2 - 4:10: 40:50 under 45:00",
		"           Jo swaps to mandolin",
		"  9:38  1  Scarborough Fair  Em  4:10",
		"  9:42     ends",
		"",
		"Done at 9:42, 1:47:20 before 11:30",
	))
}

func TestSongLength(t *testing.T) {
	tests := []struct {
		text    string
		seconds int
		ok      bool
	}{
		{"3:40", 220, true},
		{"0:45", 45, true},
		{"12:05", 725, true},
		{" 4:00 ", 240, true},
		{"1:02:30", 3750, true},
		{"3:5", 0, false},
		{"3:60", 0, false},
		{"3.40", 0, false},
		{"4", 0, false},
		{"four minutes", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		if got, ok := parseLength(tt.text); got != tt.seconds || ok != tt.ok {
			t.Errorf("parseLength(%q) = %d, %v; want %d, %v", tt.text, got, ok, tt.seconds, tt.ok)
		}
	}
	for seconds, want := range map[int]string{0: "0:00", 59: "0:59", 220: "3:40", 2650: "44:10", 3750: "1:02:30"} {
		if got := formatLength(seconds); got != want {
			t.Errorf("formatLength(%d) = %q, want %q", seconds, got, want)
		}
	}

	// The chart shows the length with the other notes at the top, and
	// saving the song in a new key leaves it alone.
	song := "My Song\nKey: G\nLength: 3:40\nTempo: 90\n\n[G]La [C]la\n"
	check(t, chart(t, song), lines("My Song", "Key: G", "Length: 3:40", "Tempo: 90", "", "G  C", "La la"))
	check(t, chart(t, "{title: My Song}\n{duration: 268}\n[G]La [C]la\n"), lines("My Song", "Length: 4:28", "", "G  C", "La la"))
	if s := parseSong([]byte("My Song\nDuration: 5:01\n\n[G]La\n")); s.lengthText != "5:01" || s.title != "My Song" {
		t.Errorf("Duration line: length %q, title %q", s.lengthText, s.title)
	}
	s := parseSong([]byte(song))
	got := string(rewrite(s, keyMap{main: transposer{shift: 2, tonic: note{letter: 5}}}, func(key) key { return key{tonic: note{letter: 5}} }))
	check(t, got, "My Song\nKey: A\nLength: 3:40\nTempo: 90\n\n[A]La [D]la\n")
}

// charts runs segue -setlist gig.txt -charts in a fresh folder holding the
// given files.
func charts(t *testing.T, files map[string]string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	args = append([]string{"-setlist", filepath.Join(dir, "gig.txt"), "-charts"}, args...)
	code = run(args, nil, &out, &errOut, screen{})
	return out.String(), strings.ReplaceAll(errOut.String(), dir+string(filepath.Separator), ""), code
}

func TestChartsForTheNight(t *testing.T) {
	setlist := lines(
		"The Crown",
		"",
		"Set 1",
		"grace.txt   Eb",
		"fair.txt",
		"Encore",
		"wagon wheel.txt  G  5:00",
	)
	out, errOut, code := charts(t, with(gigSongs, "gig.txt", setlist))
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	check(t, out, lines(
		"The Crown",
		"",
		"-- Set 1, song 1 of 2 --",
		"",
		"Amazing Grace",
		"Key: Eb (moved from G)",
		"Length: 3:30",
		"",
		" Eb     Ab",
		"Amazing grace",
		"",
		"-- Set 1, song 2 of 2 --",
		"",
		"Scarborough Fair",
		"Key: Am",
		"Length: 4:10",
		"",
		"Am      G",
		"Are you going",
		"",
		"-- Encore, song 1 of 1 --",
		"",
		"Wagon Wheel",
		"Key: G (moved from A)",
		"Length: 4:12",
		"",
		"G       D",
		"Rock me mama",
	))

	// Without set headings the songs are numbered through.
	out, _, _ = charts(t, with(gigSongs, "gig.txt", "fair.txt Em\ngrace.txt\n"))
	for _, want := range []string{"-- Song 1 of 2 --\n\nScarborough Fair\nKey: Em (moved from Am)\n", "\n-- Song 2 of 2 --\n\nAmazing Grace\nKey: G\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("charts lack %q:\n%s", want, out)
		}
	}
}

// Each chart must be the one segue shows for the song on its own when given
// the setlist's key with -key.
func TestSetlistChartsMatchSingleCharts(t *testing.T) {
	keys := []string{"", "G", "Eb", "F#", "A#", "c", "Db"}
	var setlist []string
	songs := exampleSongs(t)
	for _, key := range keys {
		for _, song := range songs {
			setlist = append(setlist, filepath.Base(song)+" "+key)
		}
	}
	for _, width := range []string{"", "40"} {
		var out, errOut bytes.Buffer
		args := []string{"-setlist", "-", "-charts"}
		if width != "" {
			args = append(args, "-width", width)
		}
		t.Chdir("examples")
		code := run(args, strings.NewReader(lines(setlist...)), &out, &errOut, screen{})
		t.Chdir("..")
		if code != 0 {
			t.Fatalf("code %d, stderr %q", code, errOut.String())
		}
		got := out.String()
		n := 0
		for _, key := range keys {
			for _, song := range songs {
				n++
				args := []string{song}
				if key != "" {
					args = append(args, "-key", key)
				}
				if width != "" {
					args = append(args, "-width", width)
				}
				var single, discard bytes.Buffer
				if code := run(args, nil, &single, &discard, screen{}); code != 0 {
					t.Fatalf("segue %v: %s", args, discard.String())
				}
				want := "-- Song " + strconv.Itoa(n) + " of " + strconv.Itoa(len(setlist)) + " --\n\n" + single.String()
				if !strings.HasPrefix(got, want) {
					t.Fatalf("%s in %q at width %q: charts go on\n%s\nwant\n%s", song, key, width, got[:min(len(got), len(want))], want)
				}
				got = strings.TrimPrefix(got[len(want):], "\n")
			}
		}
		if got != "" {
			t.Errorf("charts end with more than the songs: %q", got)
		}
	}
}

func TestChartsSayWhatTheyAreUnsureOf(t *testing.T) {
	files := map[string]string{
		"unkeyed.txt": "Unkeyed\n\n[G]La [C]la [D]la [G]la\n",
		"odd.txt":     "Odd\nKey: G\n\n[G]La [Gsu4]la\n[H7]La\n",
		"words.txt":   "Just Words\n\nLa la la\nla la la\n",
		"gig.txt":     lines("unkeyed.txt A", "odd.txt", "words.txt Bb", "unkeyed.txt A", "odd.txt D", "unkeyed.txt"),
	}
	out, errOut, code := charts(t, files)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	// Said once each, though both songs are played twice.
	check(t, errOut, lines(
		`segue: unkeyed.txt doesn't say what key the song is in; going by its chords, it's G. If that's wrong, name the key in a "Key:" line near the top of the file.`,
		"segue: couldn't read these as chords in odd.txt, so they are left as written:",
		"  line 4: [Gsu4]",
		"  line 5: [H7]",
	))
	for _, want := range []string{
		"-- Song 1 of 6 --\n\nUnkeyed\nKey: A (moved from G)\n\nA  D  E  A\n",
		// Words have no chords to move, but the key is still shown.
		"-- Song 3 of 6 --\n\nJust Words\nKey: Bb\n\nLa la la\nla la la\n",
		"-- Song 5 of 6 --\n\nOdd\nKey: D (moved from G)\n",
		"-- Song 6 of 6 --\n\nUnkeyed\n\nG  C  D  G\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("charts lack %q:\n%s", want, out)
		}
	}

	// A line that can't be read stops the charts as it stops the running
	// order.
	out, errOut, code = charts(t, with(gigSongs, "gig.txt", lines("grace.txt Eb", "grase.txt", "fair.txt A major")))
	if code != 1 || out != "" || !strings.Contains(errOut, `line 2: there is no song called "grase.txt"`) || !strings.Contains(errOut, "line 3:") {
		t.Errorf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestChartsFitTheWindow(t *testing.T) {
	files := map[string]string{
		"long.txt": "Long\nKey: G\n\n[G]I've been thinking about the way that things have started [C]to change since you went a[G]way\n",
		"gig.txt":  "long.txt A\n",
	}
	out, errOut, code := charts(t, files, "-width", "60")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	check(t, out, lines(
		"-- Song 1 of 1 --",
		"",
		"Long",
		"Key: A (moved from G)",
		"",
		"A",
		"I've been thinking about the way that things have started",
		"    D                         A",
		"    to change since you went away",
	))

	// The window's own width and its styling are used as for a single chart.
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var styled, errOut2 bytes.Buffer
	run([]string{"-setlist", filepath.Join(dir, "gig.txt"), "-charts"}, nil, &styled, &errOut2, screen{styled: true, width: 60})
	for _, want := range []string{"\x1b[2m-- Song 1 of 1 --\x1b[0m\n\n\x1b[1;4mLong\x1b[0m\n", "started\n    \x1b[1mD\x1b[0m"} {
		if !strings.Contains(styled.String(), want) {
			t.Errorf("styled charts lack %q:\n%q", want, styled.String())
		}
	}
}

var notedGig = lines(
	"The Crown",
	"Saturday, on at 9",
	"",
	"Load in at 6",
	"",
	"Set 1",
	"Jo on fiddle",
	"grace.txt Eb",
	"Jo swaps to mandolin",
	"# ask Jo which mandolin",
	"( straight in, no gap )",
	"",
	"fair.txt",
	"back at 10:15",
	"Interval:",
	"raffle",
	"Set 2",
	"wagon wheel.txt G",
	"(fair.txt is the encore if they ask)",
)

func TestNotesInTheRunningOrder(t *testing.T) {
	check(t, runningOrder(t, with(gigSongs, "gig.txt", notedGig)), lines(
		"The Crown",
		"Saturday, on at 9",
		"Load in at 6",
		"",
		"Set 1 - 7:40",
		"     Jo on fiddle",
		"  1  Amazing Grace     Eb  3:30",
		"     Jo swaps to mandolin",
		"     straight in, no gap",
		"  2  Scarborough Fair  Am  4:10",
		"     back at 10:15",
		"",
		"Interval - no songs",
		"     raffle",
		"",
		"Set 2 - 4:12",
		"  1  Wagon Wheel       G   4:12",
		"     fair.txt is the encore if they ask",
	))

	// Without set headings, what comes before the first song is about the
	// gig and the rest lies between the songs.
	check(t, runningOrder(t, with(gigSongs, "gig.txt", lines("The Crown", "Jo on fiddle", "grace.txt", "straight in", "fair.txt"))), lines(
		"The Crown",
		"Jo on fiddle",
		"",
		"Set - 7:40",
		"  1  Amazing Grace     G   3:30",
		"     straight in",
		"  2  Scarborough Fair  Am  4:10",
	))
}

func TestNotesBetweenTheCharts(t *testing.T) {
	out, errOut, code := charts(t, with(gigSongs, "gig.txt", notedGig))
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	check(t, out, lines(
		"The Crown",
		"Saturday, on at 9",
		"Load in at 6",
		"",
		"-- Set 1, song 1 of 2 --",
		"",
		"(Jo on fiddle)",
		"",
		"Amazing Grace",
		"Key: Eb (moved from G)",
		"Length: 3:30",
		"",
		" Eb     Ab",
		"Amazing grace",
		"",
		"(Jo swaps to mandolin)",
		"(straight in, no gap)",
		"",
		"-- Set 1, song 2 of 2 --",
		"",
		"Scarborough Fair",
		"Key: Am",
		"Length: 4:10",
		"",
		"Am      G",
		"Are you going",
		"",
		"(back at 10:15)",
		"",
		"-- Interval --",
		"",
		"(raffle)",
		"",
		"-- Set 2, song 1 of 1 --",
		"",
		"Wagon Wheel",
		"Key: G (moved from A)",
		"Length: 4:12",
		"",
		"G       D",
		"Rock me mama",
		"",
		"(fair.txt is the encore if they ask)",
	))

	// A long note is broken to fit the window like the rest of the chart.
	long := "Jo swaps to mandolin and Sam moves over to the upright bass"
	out, _, _ = charts(t, with(gigSongs, "gig.txt", lines("grace.txt", long, "fair.txt")), "-width", "40")
	if want := "\n(Jo swaps to mandolin and Sam moves\n    over to the upright bass)\n\n-- Song 2 of 2 --\n"; !strings.Contains(out, want) {
		t.Errorf("charts lack %q:\n%s", want, out)
	}
}

func TestWhatCountsAsANote(t *testing.T) {
	// A line that reads like a song gone wrong is not passed off as a note:
	// that would drop the song from the night without a word.
	_, errOut, code := gig(t, with(gigSongs, "gig.txt", lines("Set 1", "grace.txt", "fair.text Em", "grace.txt again if there is time", "more at www.example.com", "encore.text")))
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	for _, want := range []string{
		`line 3: there is no song called "fair.text"; the nearest is fair.txt. If the line is a note, put it in round brackets`,
		"line 6: there is no song file at encore.text. If the line is a note, put it in round brackets",
		`line 4: can't tell what "again if there is time" is after grace.txt.`,
		"line 5: there is no song file at more at www.example.com. If the line is a note",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}

	// Round brackets make a note of anything, a set heading included.
	check(t, runningOrder(t, with(gigSongs, "gig.txt", lines(
		"(no support act)", "Set 1", "grace.txt", "(grace.txt again if there is time)", "(more at www.example.com)", "(last set)", "(Encore:)", "tune to D", "watch Sam for the ending in A 0:30",
	))), lines(
		"no support act",
		"",
		"Set 1 - 3:30",
		"  1  Amazing Grace  G  3:30",
		"     grace.txt again if there is time",
		"     more at www.example.com",
		"     last set",
		"     Encore:",
		"     tune to D",
		"     watch Sam for the ending in A 0:30",
	))

	var out, errOut2 bytes.Buffer
	dir := t.TempDir()
	for name, text := range with(gigSongs, "gig.txt", lines("The Crown", "doors at 8", "Set 1", "grace.txt", "straight in")) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run([]string{"-setlist", filepath.Join(dir, "gig.txt")}, nil, &out, &errOut2, screen{styled: true})
	if want := "\x1b[1;4mThe Crown\x1b[0m\ndoors at 8\n\n"; !strings.HasPrefix(out.String(), want) || !strings.HasSuffix(out.String(), "3:30\n     \x1b[2mstraight in\x1b[0m\n") {
		t.Errorf("styled running order: %q", out.String())
	}
	out.Reset()
	run([]string{"-setlist", filepath.Join(dir, "gig.txt"), "-charts"}, nil, &out, &errOut2, screen{styled: true})
	if want := "\x1b[1;4mThe Crown\x1b[0m\ndoors at 8\n\n\x1b[2m-- Set 1, song 1 of 1 --\x1b[0m\n"; !strings.HasPrefix(out.String(), want) || !strings.HasSuffix(out.String(), "\n\n\x1b[2m(straight in)\x1b[0m\n") {
		t.Errorf("styled charts: %q", out.String())
	}
}

func TestSetsAgainstTheTimeTheyAreMeantToRun(t *testing.T) {
	files := with(gigSongs,
		"nolength.txt", "No Length\nKey: D\n\n[D]La [G]la\n",
		"gig.txt", lines(
			"The Crown",
			"Doors: 7:30",
			"",
			"Set 1  10:00",
			"grace.txt",
			"fair.txt",
			"wagon wheel.txt",
			"back on at 10:15",
			"Set 2 (15 min)",
			"grace.txt",
			"fair.txt",
			"second set, 8:10:",
			"grace.txt",
			"fair.txt",
			"Encore - 3:30",
			"grace.txt",
			"[Acoustic] 20 minutes",
			"nolength.txt",
			"grace.txt",
			"Set 6: 45m",
			"Set 7 1:00:00",
			"nolength.txt",
			"Late show:",
			"blues in a",
		))
	check(t, runningOrder(t, files), lines(
		"The Crown",
		"Doors: 7:30",
		"",
		// Three songs have two gaps between them.
		"Set 1 - 11:52, 12:52 with gaps: 2:52 over 10:00",
		"  1  Amazing Grace     G    3:30",
		"  2  Scarborough Fair  Am   4:10",
		"  3  Wagon Wheel       A    4:12",
		"     back on at 10:15",
		"",
		"Set 2 - 7:40, 8:10 with gaps: 6:50 under 15:00",
		"  1  Amazing Grace     G    3:30",
		"  2  Scarborough Fair  Am   4:10",
		"",
		"second set - 7:40, 8:10 with gaps: right on 8:10",
		"  1  Amazing Grace     G    3:30",
		"  2  Scarborough Fair  Am   4:10",
		"",
		"Encore - 3:30: right on 3:30",
		"  1  Amazing Grace     G    3:30",
		"",
		// A song with no length leaves no saying how far over or under.
		"Acoustic - 3:30 and 1 song with no length (meant to run 20:00)",
		"  1  No Length         D       ?",
		"  2  Amazing Grace     G    3:30",
		"",
		"Set 6 - no songs (meant to run 45:00)",
		"",
		"Set 7 - 1 song with no length (meant to run 1:00:00)",
		"  1  No Length         D       ?",
		"",
		// A set that isn't given a time is shown as before.
		"Late show - 12:05",
		"  1  blues in a        A   12:05",
	))

	// The charts name the set without its time.
	out, _, code := charts(t, files)
	if code != 0 || !strings.Contains(out, "\n-- Set 1, song 1 of 3 --\n") || !strings.Contains(out, "\n-- second set, song 2 of 2 --\n") || strings.Contains(out, "10:00") {
		t.Errorf("code %d, charts:\n%s", code, out)
	}

	// A heading that goes on to something else is not passed off as a note,
	// which would run its songs on into the set before.
	_, errOut, code := gig(t, with(gigSongs, "gig.txt", lines("Set 1 45:00", "grace.txt", "Set 2 45", "fair.txt", "set 3 acoustic", "fair.txt", "(Set 4 is off)")))
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	check(t, errOut, lines(
		"segue: can't make a running order from gig.txt:",
		`  line 3: can't tell what "45" is after Set 2. The time a set is meant to run goes after its name, as in "Set 2 45:00" or "Set 2 45 min"; a note that starts like a set's heading goes in round brackets`,
		`  line 5: can't tell what "acoustic" is after set 3. The time a set is meant to run goes after its name, as in "set 3 45:00" or "set 3 45 min"; a note that starts like a set's heading goes in round brackets`,
	))
}

func TestSetTarget(t *testing.T) {
	tests := []struct {
		line    string
		name    string
		seconds int
		ok      bool
	}{
		{"Set 1 45:00", "Set 1", 2700, true},
		{"Set 1  45 min", "Set 1", 2700, true},
		{"set 2 - 45 minutes", "set 2", 2700, true},
		{"Set 2, 40mins", "Set 2", 2400, true},
		{"Set 1: 45:00", "Set 1", 2700, true},
		{"Set 1 (45 min):", "Set 1", 2700, true},
		{"Set 2 (electric) 50m", "Set 2 (electric)", 3000, true},
		{"First set – 1:15:00", "First set", 4500, true},
		{"Encore 10:00", "Encore", 600, true},
		{"[Late show] 30 min", "Late show", 1800, true},
		{"Set 1", "", 0, false},
		{"Set 1m", "", 0, false},
		{"Set 1 45", "", 0, false},
		{"Set 1 (electric)", "", 0, false},
		{"Doors: 7:30", "", 0, false},
		{"Late show: 30 min", "", 0, false},
		{"back on at 10:15", "", 0, false},
		{"Soundcheck 45 min", "", 0, false},
	}
	for _, tt := range tests {
		name, seconds, ok := setTarget(tt.line)
		if name != tt.name || seconds != tt.seconds || ok != tt.ok {
			t.Errorf("setTarget(%q) = %q, %d, %v; want %q, %d, %v", tt.line, name, seconds, ok, tt.name, tt.seconds, tt.ok)
		}
	}
}

var titledSongs = map[string]string{
	"grace.txt":        gigSongs["grace.txt"],
	"fair.txt":         gigSongs["fair.txt"],
	"wagon wheel.txt":  gigSongs["wagon wheel.txt"],
	"harbour-road.txt": "Harbour Road\nThe Band\nKey: G\nLength: 4:00\n\n[G]Down the [C]harbour [D]road\n",
	"dont.txt":         "Don't Stop\nKey: E\nLength: 2:00\n\n[E]Don't [A]stop\n",
	"blues.txt":        "Blues in A\nKey: A\nLength: 5:00\n\n[A7]Woke up [D7]this morning\n",
	"unkeyed.txt":      "Unkeyed\n\n[G]La [C]la [D]la [G]la\n",
	"words.txt":        "Just Words\n\nLa la la\nla la la\n",
	// Last month's setlist for the same place starts with the same line.
	"old-gig.txt": "The Crown\n\nSet 1\ngrace.txt\n",
}

func TestSongsNamedByTitle(t *testing.T) {
	files := with(titledSongs, "gig.txt", lines(
		"The Crown",
		"",
		"Set 1",
		"Harbour Road A",
		"harbour  road",
		"AMAZING GRACE   Eb  5:00",
		"dont stop",
		"Wagon Wheel",
		"Scarborough Fair 3:59 e",
		// A title can end in what looks like a key.
		"Blues in A",
		"Blues in A E",
		"grace.txt",
		"words.txt",
	))
	// A title is found whether or not its accents are typed, and whether
	// or not the song file has them.
	accented := with(titledSongs,
		"cafe.txt", "Café Window\nKey: C\nLength: 3:00\n\n[C]At the [F]window\n",
		"senorita.txt", "Senorita\nKey: Am\nLength: 3:00\n\n[Am]La [Dm]la\n",
		"gig.txt", lines("cafe window D", "Café Window", "CAFE\u0301 WINDOW", "Señorita"))
	check(t, runningOrder(t, accented), lines(
		"Set - 12:00",
		"  1  Café Window  D   3:00",
		"  2  Café Window  C   3:00",
		"  3  Café Window  C   3:00",
		"  4  Senorita     Am  3:00",
	))
	check(t, runningOrder(t, files), lines(
		"The Crown",
		"",
		"Set 1 - 36:41 and 1 song with no length",
		"   1  Harbour Road      A   4:00",
		"   2  Harbour Road      G   4:00",
		"   3  Amazing Grace     Eb  5:00",
		"   4  Don't Stop        E   2:00",
		"   5  Wagon Wheel       A   4:12",
		"   6  Scarborough Fair  Em  3:59",
		"   7  Blues in A        A   5:00",
		"   8  Blues in A        E   5:00",
		"   9  Amazing Grace     G   3:30",
		"  10  Just Words        ?      ?",
	))

	out, errOut, code := charts(t, with(titledSongs, "gig.txt", lines("Harbour Road A", "Unkeyed E")))
	if code != 0 || !strings.HasPrefix(out, "-- Song 1 of 2 --\n\nHarbour Road\nThe Band\nKey: A (moved from G)\nLength: 4:00\n\nA        D       E\nDown the harbour road\n") {
		t.Errorf("code %d, charts:\n%s", code, out)
	}
	// What is said about a song names its file.
	if !strings.HasPrefix(errOut, "segue: unkeyed.txt doesn't say what key the song is in;") {
		t.Errorf("stderr %q", errOut)
	}

	// A setlist on standard input finds titles in the current folder.
	dir := t.TempDir()
	for name, text := range titledSongs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-setlist", "-"}, strings.NewReader("Harbour Road A\n"), &stdout, &stderr, screen{}); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
	check(t, stdout.String(), lines("Set - 4:00", "  1  Harbour Road  A  4:00"))
}

func TestTitlesThatCannotBeGoneBy(t *testing.T) {
	files := with(titledSongs,
		"harbour-road in A.txt", "Harbour Road\nKey: A\n\n[A]Down the [D]harbour [E]road\n",
		"gig.txt", lines(
			"The Crown",
			"Set 1",
			"Harbor Road A",
			"Blues in A Am7",
			"Amazing Grace again if there is time",
			"Just Words G",
			"Jsut Words",
			"Harbour Road A",
			"blues E",
			"Dont Stop Now",
			// Notes all the same.
			"(Amazing Grace again if there is time)",
			"Jo swaps to mandolin",
			"stop for the raffle",
		))
	out, errOut, code := gig(t, files)
	if code != 1 || out != "" {
		t.Errorf("code %d, stdout %q", code, out)
	}
	song := func(name string) string {
		return `. A song's line is the song, then the key, then the length, as in "` + name + ` Eb 3:40"; a note that starts with a song's name goes in round brackets`
	}
	const note = ". If the line is a note, put it in round brackets"
	check(t, errOut, lines(
		"segue: can't make a running order from gig.txt:",
		`  line 3: there is no song called "Harbor Road"; the nearest is Harbour Road`+note,
		`  line 4: can't tell what "Am7" is after Blues in A`+song("Blues in A"),
		`  line 5: can't tell what "again if there is time" is after Amazing Grace`+song("Amazing Grace"),
		`  line 6: "Just Words" is the title of words.txt, but with no chords in that file there is no telling it is a song. Name it by its file; if the line is a note, put it in round brackets`,
		`  line 7: there is no song called "Jsut Words"; the nearest is Just Words`+note,
		`  line 8: "Harbour Road" is the title of 2 song files here: harbour-road in A.txt, harbour-road.txt. Name the one you mean by its file`,
		`  line 9: there is no song called "blues"; the nearest is blues.txt`+note,
		`  line 10: can't tell what "Now" is after Dont Stop`+song("Dont Stop"),
	))

	// Close to a title after its accents are set aside still counts as a
	// slip.
	_, errOut, _ = gig(t, with(titledSongs, "cafe.txt", "Café Window\nKey: C\n\n[C]At the [F]window\n", "gig.txt", "cafe windw D\n"))
	if !strings.Contains(errOut, `line 1: there is no song called "cafe windw"; the nearest is Café Window`) {
		t.Errorf("stderr %q", errOut)
	}

	// The gig's own name is not taken for a song because an older setlist
	// in the folder starts with the same line, though a song's title would
	// be: there the song is what was meant.
	check(t, runningOrder(t, with(titledSongs, "gig.txt", lines("The Crown", "Harbour Road"))), lines(
		"The Crown",
		"",
		"Set - 4:00",
		"  1  Harbour Road  G  4:00",
	))
}

func TestPlainNameAndEditDistance(t *testing.T) {
	for _, tt := range []struct{ name, want string }{
		{"Harbour Road", "harbour road"},
		{"  HARBOUR \t road ", "harbour road"},
		{"Don't Stop", "dont stop"},
		{"Don’t Stop!", "dont stop"},
		{"Blues in C#", "blues in c#"},
		{"harbour-road.txt", "harbourroadtxt"},
		{"...", ""},
		{"Café Window", "cafe window"},
		{"CAFÉ WINDOW", "cafe window"},
		// The accent typed as a mark of its own after the letter.
		{"Cafe\u0301 Window", "cafe window"},
		{"Señorita Ångström's Über-Straße", "senorita angstroms uberstrasse"},
		{"Łódź Œuvre Ærø İstanbul", "lodz oeuvre aero istanbul"},
		{"Dvořák № 7", "dvorak 7"},
	} {
		if got := plainName(tt.name); got != tt.want {
			t.Errorf("plainName(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
	// Every letter in the table is one accented lower-case letter, listed
	// once, and stands for plain ones.
	seen := map[rune]bool{}
	for _, group := range strings.Split(accents, "|") {
		plain, letters, ok := strings.Cut(group, " ")
		if !ok || plain == "" || letters == "" || strings.Trim(plain, "abcdefghijklmnopqrstuvwxyz") != "" {
			t.Errorf("accents group %q", group)
		}
		for _, r := range letters {
			if r < 0x80 || !unicode.IsLetter(r) || unicode.ToLower(r) != r || seen[r] {
				t.Errorf("accents group %q: letter %q", group, r)
			}
			seen[r] = true
		}
	}
	for _, tt := range []struct {
		a, b string
		want int
	}{
		{"", "", 0}, {"abc", "abc", 0}, {"", "abc", 3}, {"harbor road", "harbour road", 1},
		{"kitten", "sitting", 3}, {"jsut words", "just words", 2}, {"grace", "grase", 1},
	} {
		if got := editDistance([]rune(tt.a), []rune(tt.b)); got != tt.want {
			t.Errorf("editDistance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestClockTimes(t *testing.T) {
	night := func(top ...string) string {
		return lines(append(top,
			"Set 1",
			"grace.txt",
			"Jo swaps to mandolin",
			"fair.txt",
			"Break 5 min",
			"raffle",
			"Set 2",
			"wagon wheel.txt",
			"Encore",
			"blues in a",
		)...)
	}
	// Half a minute goes between songs, the encore's first included, but
	// not round a break.
	check(t, runningOrder(t, with(gigSongs, "gig.txt", night("The Crown", "On at 9:15", "Done by 9:45"))), lines(
		"The Crown",
		"",
		"Set 1 - 7:40",
		"  9:15  1  Amazing Grace     G    3:30",
		"           Jo swaps to mandolin",
		"  9:19  2  Scarborough Fair  Am   4:10",
		"  9:23     ends",
		"",
		"Break - 5:00",
		"           raffle",
		"",
		"Set 2 - 4:12",
		"  9:28  1  Wagon Wheel       A    4:12",
		"  9:32     ends",
		"",
		"Encore - 12:05",
		"  9:32  1  blues in a        A   12:05",
		"  9:44     ends",
		"",
		"Done at 9:44, 0:03 before 9:45",
	))

	// The last line, for a night that runs over, one that ends on the dot
	// and one with no time to be done by.
	lastLine := func(files map[string]string) string {
		out := strings.Split(strings.TrimSuffix(runningOrder(t, files), "\n"), "\n")
		return out[len(out)-1]
	}
	for _, tt := range []struct {
		top  []string
		want string
	}{
		{[]string{"on at 9:15", "curfew 9:40"}, "Done at 9:44, 4:57 after 9:40"},
		{[]string{"Start: 9.15pm", "Finish: 10pm"}, "Done at 9:44, 15:03 before 10:00"},
		{[]string{"We're on at 21:15", "Off stage by 21:30"}, "Done at 21:44, 14:57 after 21:30"},
		{[]string{"Starts at 11:50pm", "Ends at 12:30am"}, "Done at 12:19, 10:03 before 12:30"},
		{[]string{"On stage at 23:50", "done by 0:15"}, "Done at 0:19, 4:57 after 0:15"},
		{[]string{"On at 9:15"}, "  9:44     ends"},
	} {
		if got := lastLine(with(gigSongs, "gig.txt", night(tt.top...))); got != tt.want {
			t.Errorf("%q: last line %q, want %q", tt.top, got, tt.want)
		}
	}
	if got := lastLine(with(gigSongs, "gig.txt", lines("On at 12:56", "Done by 1", "grace.txt 4:00"))); got != "Done at 1:00, right on time" {
		t.Errorf("last line %q", got)
	}

	// Without a start there is no clock, and the break is still shown.
	out, errOut, code := gig(t, with(gigSongs, "gig.txt", night("Done by 11:30")))
	if code != 0 || strings.Contains(out, "ends") || strings.Contains(out, "Done") || !strings.Contains(out, "\nBreak - 5:00\n     raffle\n\nSet 2 - 4:12\n  1  Wagon Wheel ") {
		t.Errorf("code %d, running order:\n%s", code, out)
	}
	if want := "segue: gig.txt, line 1: no telling when the gig is done without when it starts; add a line such as \"On at 9:15\"\n"; errOut != want {
		t.Errorf("stderr %q, want %q", errOut, want)
	}

	// The charts mark the break and leave the clock out.
	out, _, code = charts(t, with(gigSongs, "gig.txt", night("On at 9:15", "Done by 9:45")))
	if code != 0 || !strings.Contains(out, "\nAre you going\n\n-- Break - 5:00 --\n\n(raffle)\n\n-- Set 2, song 1 of 1 --\n") || strings.Contains(out, "9:15") || strings.Contains(out, "Done") {
		t.Errorf("code %d, charts:\n%s", code, out)
	}
}

func TestClockStopsAtASongWithNoLength(t *testing.T) {
	files := with(gigSongs,
		"nolength.txt", "No Length\nKey: D\n\n[D]La [G]la\n",
		"gig.txt", lines("On at 9:55", "Done by 11", "grace.txt", "nolength.txt", "fair.txt", "20 minute break", "grace.txt", "nolength.txt"))
	check(t, runningOrder(t, files), lines(
		"Set - 11:10 and 2 songs with no length",
		"  9:55  1  Amazing Grace     G    3:30",
		"  9:59  2  No Length         D       ?",
		"     ?  3  Scarborough Fair  Am   4:10",
		"     ?     Break                 20:00",
		"     ?  4  Amazing Grace     G    3:30",
		"     ?  5  No Length         D       ?",
		"     ?     ends",
		"",
		"No telling whether the night is done by 11:00: 2 songs have no length",
	))
	files["gig.txt"] = lines("On at 9:55", "Done by 11", "grace.txt", "nolength.txt")
	if out := runningOrder(t, files); !strings.HasSuffix(out, "\nNo telling whether the night is done by 11:00: 1 song has no length\n") {
		t.Errorf("running order:\n%s", out)
	}
}

func TestLinesThatSetTheClock(t *testing.T) {
	// Lines that only look like them stay notes.
	check(t, runningOrder(t, with(gigSongs, "gig.txt", lines(
		"The Crown", "Doors: 7:30", "Start with the lights down", "End on a big chord", "Break a leg",
		"grace.txt", "16 bar break", "no break", "back on at 10:15", "(Break 20)", "Interval:", "raffle",
	))), lines(
		"The Crown",
		"Doors: 7:30",
		"Start with the lights down",
		"End on a big chord",
		"Break a leg",
		"",
		"Set - 3:30",
		"  1  Amazing Grace  G  3:30",
		"     16 bar break",
		"     no break",
		"     back on at 10:15",
		"     Break 20",
		"",
		"Interval - no songs",
		"     raffle",
	))

	// A line that sets the clock comes before the gig's name as well as
	// after it, and a break is written several ways.
	check(t, runningOrder(t, with(gigSongs, "gig.txt", lines(
		"On at 9", "The Crown", "grace.txt", "Break 20 min", "grace.txt", "Interval: 15:00", "grace.txt", "break (10 minutes)", "grace.txt", "5m intermission", "grace.txt", "Pause - 2:00", "grace.txt",
	))), lines(
		"The Crown",
		"",
		"Set - 21:00",
		"   9:00  1  Amazing Grace  G   3:30",
		"   9:03     Break             20:00",
		"   9:23  2  Amazing Grace  G   3:30",
		"   9:27     Interval          15:00",
		"   9:42  3  Amazing Grace  G   3:30",
		"   9:45     Break             10:00",
		"   9:55  4  Amazing Grace  G   3:30",
		"   9:59     Intermission       5:00",
		"  10:04  5  Amazing Grace  G   3:30",
		"  10:07     Pause              2:00",
		"  10:09  6  Amazing Grace  G   3:30",
		"  10:13     ends",
	))

	_, errOut, code := gig(t, with(gigSongs, "gig.txt", lines(
		"On at 9:15", "Done by 11:30", "grace.txt", "On at 10:30", "Break 20", "Done by 12", "on at 9:75", "curfew 25:00", "Interval - 20 mins or so",
	)))
	if code != 1 {
		t.Fatalf("code %d", code)
	}
	const note = "; a note that starts like this goes in round brackets"
	check(t, errOut, lines(
		"segue: can't make a running order from gig.txt:",
		`  line 4: the gig already starts at 9:15. Only the first set is given a start; a break before the next goes on a line such as "Break 20 min"`,
		`  line 5: can't tell how long the break is from "20". It goes like "Break 20 min" or "Break 20:00"`+note,
		"  line 6: the gig already has a time to be done by",
		`  line 7: can't tell what time "9:75" is. When the gig starts goes like "On at 9:15"`+note,
		`  line 8: can't tell what time "25:00" is. When the gig has to be done goes like "Done by 11:30"`+note,
		`  line 9: can't tell how long the interval is from "20 mins or so". It goes like "Break 20 min" or "Break 20:00"`+note,
	))
}

func TestParseClock(t *testing.T) {
	for _, tt := range []struct {
		text string
		want clockTime
		ok   bool
	}{
		{"9:15", clockTime{minutes: 555}, true},
		{"9", clockTime{minutes: 540}, true},
		{"12:30", clockTime{minutes: 750}, true},
		{"9.15pm", clockTime{minutes: 1275, sure: true}, true},
		{"9 PM", clockTime{minutes: 1260, sure: true}, true},
		{"12:30am", clockTime{minutes: 30, sure: true}, true},
		{"12 p.m.", clockTime{minutes: 720, sure: true}, true},
		{"21:15", clockTime{minutes: 1275, sure: true, day24: true}, true},
		{"0:15", clockTime{minutes: 15, sure: true, day24: true}, true},
		{"9:75", clockTime{}, false},
		{"24:00", clockTime{}, false},
		{"13pm", clockTime{}, false},
		{"9:5", clockTime{}, false},
		{"nine", clockTime{}, false},
	} {
		if got, ok := parseClock(tt.text); got != tt.want || ok != tt.ok {
			t.Errorf("parseClock(%q) = %+v, %v; want %+v, %v", tt.text, got, ok, tt.want, tt.ok)
		}
	}
	for _, tt := range []struct {
		from, to string
		minutes  int
	}{
		{"9:15", "11:30", 135}, {"11:00", "1:00", 120}, {"9:15", "23:30", 135}, {"9:15pm", "12:30am", 195},
		{"21:15", "0:30", 195}, {"9am", "9pm", 720}, {"9:15", "9:00", 705},
	} {
		from, _ := parseClock(tt.from)
		to, _ := parseClock(tt.to)
		if got := from.until(to); got != tt.minutes*60 {
			t.Errorf("%s until %s = %d minutes, want %d", tt.from, tt.to, got/60, tt.minutes)
		}
	}
}

func TestBreakInsideASet(t *testing.T) {
	files := with(gigSongs, "gig.txt", lines(
		"On at 9:15",
		"Set 1  20:00",
		"grace.txt",
		"fair.txt",
		"Break 5 min",
		"raffle",
		"wagon wheel.txt",
		"blues in a",
		"thank the landlord",
		"Break 20 min",
		"back at 10:05",
		"Set 2 10 min",
		"Pause 2 min",
		"grace.txt",
		"pause (1:00)",
		"fair.txt",
	))
	// The set carries on after a break that has more of its songs after
	// it: the clock counts the break in place of the gap between the two
	// songs, and so does the set's time. A break after a set's last song
	// is a break between sets, and one before its first song holds the set
	// up without being part of it.
	check(t, runningOrder(t, files), lines(
		"Set 1 - 23:57, 29:57 with gaps and breaks: 9:57 over 20:00",
		"   9:15  1  Amazing Grace     G    3:30",
		"   9:19  2  Scarborough Fair  Am   4:10",
		"   9:23     Break                  5:00",
		"            raffle",
		"   9:28  3  Wagon Wheel       A    4:12",
		"   9:32  4  blues in a        A   12:05",
		"            thank the landlord",
		"   9:44     ends",
		"",
		"Break - 20:00",
		"            back at 10:05",
		"",
		"Set 2 - 7:40, 8:40 with breaks: 1:20 under 10:00",
		"  10:04     Pause                  2:00",
		"  10:06  1  Amazing Grace     G    3:30",
		"  10:10     Pause                  1:00",
		"  10:11  2  Scarborough Fair  Am   4:10",
		"  10:15     ends",
	))

	out, errOut, code := charts(t, files)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"\nAre you going\n\n(Break - 5:00)\n(raffle)\n\n-- Set 1, song 3 of 4 --\n",
		"\n(thank the landlord)\n\n-- Break - 20:00 --\n\n(back at 10:05)\n\n-- Set 2, song 1 of 2 --\n\n(Pause - 2:00)\n\nAmazing Grace\n",
		"\nAmazing grace\n\n(Pause - 1:00)\n\n-- Set 2, song 2 of 2 --\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("charts lack %q:\n%s", want, out)
		}
	}

	// Without a start there is no clock, and the break still has its row.
	files["gig.txt"] = lines("Set 1", "grace.txt", "Break 5 min", "fair.txt", "Break 20 min")
	check(t, runningOrder(t, files), lines(
		"Set 1 - 7:40",
		"  1  Amazing Grace     G   3:30",
		"     Break                 5:00",
		"  2  Scarborough Fair  Am  4:10",
		"",
		"Break - 20:00",
	))
}
