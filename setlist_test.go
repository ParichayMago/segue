package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	check(t, errOut, lines(
		"segue: can't make a running order from gig.txt:",
		"  line 3: there is no song file at grase.txt",
		`  line 6: can't tell what "H" is after grace.txt; a song's line goes like "grace.txt Eb 3:40", with its key and then its length, either of which can be left out`,
		`  line 7: can't tell what "Em 4:10 loud" is after fair.txt; a song's line goes like "fair.txt Eb 3:40", with its key and then its length, either of which can be left out`,
		`  line 8: can't tell what "G" is after wagon wheel.txt; a song's line goes like "wagon wheel.txt Eb 3:40", with its key and then its length, either of which can be left out`,
		"  line 9: there is no song file at Interval",
		`  line 10: can't tell what "3:5" is after grace.txt; a song's line goes like "grace.txt Eb 3:40", with its key and then its length, either of which can be left out`,
	))

	// A mistyped first line is not passed off as the gig's name.
	_, errOut, code = gig(t, with(gigSongs, "gig.txt", lines("grase.txt Eb", "grace.txt")))
	if code != 1 || !strings.Contains(errOut, "line 1: there is no song file at grase.txt") {
		t.Errorf("mistyped first song: code %d, stderr %q", code, errOut)
	}

	for _, text := range []string{"", "The Crown\n\nSet 1\n\nSet 2\n"} {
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
		{[]string{"-setlist", list, "-key", "G"}, 2, "without other options"},
		{[]string{"-up", "2", "-setlist", list}, 2, "without other options"},
		{[]string{"-setlist", list, "-width", "60"}, 2, "without other options"},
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
		"Set 1 - 3:30",
		"  1  Amazing Grace     Eb  3:30",
		"",
		"Set 2 - 4:10",
		"  1  Scarborough Fair  Em  4:10",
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
