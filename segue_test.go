package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// segue runs the program on a song given as text and returns what it prints.
func segue(t *testing.T, song string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(append([]string{"-"}, args...), strings.NewReader(song), &out, &errOut, screen{})
	return out.String(), errOut.String(), code
}

func chart(t *testing.T, song string, args ...string) string {
	t.Helper()
	out, errOut, code := segue(t, song, args...)
	if code != 0 {
		t.Fatalf("segue %v failed (%d): %s", args, code, errOut)
	}
	return out
}

func lines(s ...string) string { return strings.Join(s, "\n") + "\n" }

// exampleSongs lists the song files in examples, which also holds a setlist.
func exampleSongs(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("examples/*.txt")
	files = slices.DeleteFunc(files, func(f string) bool { return filepath.Base(f) == "saturday.txt" })
	if err != nil || len(files) == 0 {
		t.Fatalf("no example songs found: %v", err)
	}
	return files
}

func check(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

const bracketSong = `Amazing Grace
John Newton
Key: G

Verse 1
A[G]mazing [G7]grace, how [C]sweet the [G]sound
That saved a wretch like [D]me [D7]

Outro
[C] [G/B] [Am7] [G]
`

func TestChartFromBracketChords(t *testing.T) {
	check(t, chart(t, bracketSong), lines(
		"Amazing Grace",
		"John Newton",
		"Key: G",
		"",
		"[Verse 1]",
		" G      G7         C         G",
		"Amazing grace, how sweet the sound",
		"                         D  D7",
		"That saved a wretch like me",
		"",
		"[Outro]",
		"C  G/B  Am7  G",
	))
}

func TestChartInNewKey(t *testing.T) {
	want := lines(
		"Amazing Grace",
		"John Newton",
		"Key: Eb (moved from G)",
		"",
		"[Verse 1]",
		" Eb     Eb7        Ab        Eb",
		"Amazing grace, how sweet the sound",
		"                         Bb Bb7",
		"That saved a wretch like me",
		"",
		"[Outro]",
		"Ab  Eb/G  Fm7  Eb",
	)
	check(t, chart(t, bracketSong, "-key", "Eb"), want)
	check(t, chart(t, bracketSong, "-up", "8"), want)
	check(t, chart(t, bracketSong, "-down", "4"), want)
}

const stackedSong = `Scarborough Fair

Intro: Am  G  Am

Verse 1:
Am          G           Am
Are you going to Scarborough Fair?
C       Am    C   D        Am
Parsley, sage, rosemary and thyme

| Am  | G   | Am  |
`

func TestChartFromChordsAboveWords(t *testing.T) {
	check(t, chart(t, stackedSong), lines(
		"Scarborough Fair",
		"",
		"[Intro]",
		"Am  G  Am",
		"",
		"[Verse 1]",
		"Am          G           Am",
		"Are you going to Scarborough Fair?",
		"C       Am    C   D        Am",
		"Parsley, sage, rosemary and thyme",
		"",
		"| Am  | G   | Am  |",
	))
}

func TestKeyIsGuessedWhenFileDoesNotSay(t *testing.T) {
	out, errOut, code := segue(t, stackedSong, "-key", "F#m")
	if code != 0 {
		t.Fatalf("failed: %s", errOut)
	}
	if !strings.Contains(errOut, "it's Am") || !strings.Contains(errOut, "-from") {
		t.Errorf("expected a note that the key was guessed as Am, got %q", errOut)
	}
	check(t, out, lines(
		"Scarborough Fair",
		"Key: F#m (moved from Am)",
		"",
		"[Intro]",
		"F#m  E  F#m",
		"",
		"[Verse 1]",
		"F#m         E           F#m",
		"Are you going to Scarborough Fair?",
		"A       F#m   A   B        F#m",
		"Parsley, sage, rosemary and thyme",
		"",
		"| F#m | E   | F#m |",
	))

	// Told the song is in C, the same request is a different move, and there
	// is nothing to warn about.
	out, errOut, _ = segue(t, stackedSong, "-from", "C", "-key", "D")
	if errOut != "" {
		t.Errorf("unexpected note: %q", errOut)
	}
	if !strings.Contains(out, "Key: D (moved from C)") || !strings.Contains(out, "Bm          A           Bm") {
		t.Errorf("-from C -key D gave:\n%s", out)
	}
}

func TestNoKeyShownWhenUnknownAndUnmoved(t *testing.T) {
	out, errOut, _ := segue(t, stackedSong)
	if strings.Contains(out, "Key:") || errOut != "" {
		t.Errorf("a guessed key leaked into a plain chart:\n%s%s", out, errOut)
	}
}

func TestWideChordsStretchTheLyric(t *testing.T) {
	song := "A[G]ma[D]zing [C]grace [G][D]\nG C\nHi there\n"
	check(t, chart(t, song, "-from", "G", "-key", "Ab"), lines(
		"Key: Ab (moved from G)",
		"",
		" Ab Eb   Db    Ab Eb",
		"Ama-zing grace",
		"Ab Db",
		"Hi  there",
	))
}

func TestChordProDirectives(t *testing.T) {
	song := `{title: Test Song}
{subtitle: Some Band}
{key: Am}
{capo: 2}
# a note to self

{start_of_chorus}
[Am]Hello [F]world [C/E] [G]
| [Am] | [G] |
{end_of_chorus}
{comment: Repeat chorus}
{sot}
e|--3--|
B|--0--|
{eot}
{start_of_verse: Verse 2}
I [N.C.]sing a[E7]long [x2]
{unknown_thing: 1}
`
	check(t, chart(t, song, "-key", "Cm"), lines(
		"Test Song",
		"Some Band",
		"Key: Cm (moved from Am)",
		"Capo: 2",
		"",
		"[Chorus]",
		"Cm    Ab    Eb/G Bb",
		"Hello world",
		"| Cm | Bb |",
		"(Repeat chorus)",
		"",
		"[Tab]",
		"e|--3--|",
		"B|--0--|",
		"",
		"[Verse 2]",
		"  N.C.  G7   x2",
		"I sing along",
	))
}

func TestWhatCountsAsTitle(t *testing.T) {
	// A short run of plain lines at the top is the title and notes.
	s := parseSong([]byte("My Song\nThe Band\nCapo 2, slow\n\n[G]La la\n"))
	if s.title != "My Song" || len(s.header) != 2 {
		t.Errorf("title %q, header %q", s.title, s.header)
	}
	// A file that starts straight in on the song has none.
	for _, text := range []string{
		"[G]La la\nla la\n",
		"G   C\nLa la\n",
		"Verse 1\n[G]La la\n",
		"one\ntwo\nthree\nfour\nfive\n",
	} {
		if s := parseSong([]byte(text)); s.title != "" {
			t.Errorf("%q: took %q for a title", text, s.title)
		}
	}
}

func TestLyricsThatLookLikeChordsOrHeadings(t *testing.T) {
	song := "Title\n\n[G]Bridge over troubled water\nA Dad and a Baby said: Go\nChorus of angels\n"
	check(t, chart(t, song, "-up", "2"), lines(
		"Title",
		"Key: A (moved from G)",
		"",
		"A",
		"Bridge over troubled water",
		"A Dad and a Baby said: Go",
		"Chorus of angels",
	))
}

func TestNotesOnChordRows(t *testing.T) {
	song := lines(
		"Ring Song",
		"Key: G",
		"",
		"G  D/F#  Em7  C  (let ring)",
		"G  D/F#  Em7  C  (x2)",
		"(softly) G  D  hold",
		"",
		"G        D/F#       Em7    C (hold)",
		"Sing the words over these chords",
		"",
		"Ending: G  D/F#  Em7  Cmaj7 (slow down)  G",
	)
	check(t, chart(t, song, "-key", "A"), lines(
		"Ring Song",
		"Key: A (moved from G)",
		"",
		"A  E/G#  F#m7  D  (let ring)",
		"A  E/G#  F#m7  D  (x2)",
		"(softly)  A  E  hold",
		"",
		"A        E/G#       F#m7   D (hold)",
		"Sing the words over these chords",
		"",
		"[Ending]",
		"A  E/G#  F#m7  Dmaj7  (slow down)  A",
	))

	saved := filepath.Join(t.TempDir(), "saved.txt")
	if out, errOut, code := segue(t, song, "-key", "A", "-save", saved); code != 0 {
		t.Fatalf("failed: %s%s", out, errOut)
	}
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	check(t, string(got), lines(
		"Ring Song",
		"Key: A",
		"",
		"A  E/G#  F#m7 D  (let ring)",
		"A  E/G#  F#m7 D  (x2)",
		"(softly) A  E  hold",
		"",
		"A        E/G#       F#m7   D (hold)",
		"Sing the words over these chords",
		"",
		"Ending: A  E/G#  F#m7 Dmaj7 (slow down)  A",
	))
}

func TestWhatCountsAsAChordRow(t *testing.T) {
	rows := []string{
		"G", "G  C  D", "| G | C | D |", "||: Am . . . | C . . . :||", "G D Em C x2", "G - D - Em",
		"G D/F# Em7 C (let ring)", "(softly) G D", "G (2 bars) D (2 bars)", "G D Em hold", "G D Em C x 2",
		"(G D) Em", "N.C. G", "G [d] C", "[Hm] G D", "D/f# G",
	}
	for _, row := range rows {
		if _, ok := chordLine(row); !ok {
			t.Errorf("%q was not read as a row of chords", row)
		}
	}
	words := []string{
		"", "Am I a fool", "A day in the life", "Tuning: D A D G A D", "Capo 2, key of G", "G hold",
		"(repeat chorus)", "Dad and Ed", "A B C easy as one two three", "x2", "| |",
		"[G] [C] [D]", "| [Am] | [G] |", "[G]la la [C]la", "[x2]", "bm g d a", "a b c",
	}
	for _, text := range words {
		if _, ok := chordLine(text); ok {
			t.Errorf("%q was read as a row of chords", text)
		}
	}
}

const lowerCaseSong = `Low Song
Key: D

Verse 1
[D]Walking [bm]down the [G]line with [D/f#]you
[em]Never [a7]looking [bb]back [f#m7/c#]
`

func TestLowerCaseChordsInBrackets(t *testing.T) {
	out, errOut, code := segue(t, lowerCaseSong)
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	check(t, out, lines(
		"Low Song",
		"Key: D",
		"",
		"[Verse 1]",
		"D       Bm       G         D/F#",
		"Walking down the line with you",
		"Em    A7      Bb   F#m7/C#",
		"Never looking back",
	))
	check(t, chart(t, lowerCaseSong, "-key", "E"), lines(
		"Low Song",
		"Key: E (moved from D)",
		"",
		"[Verse 1]",
		"E       C#m      A         E/G#",
		"Walking down the line with you",
		"F#m   B7      C    G#m7/D#",
		"Never looking back",
	))
}

func TestSaveKeepsLowerCaseChordsLowerCase(t *testing.T) {
	saved := filepath.Join(t.TempDir(), "saved.txt")
	if out, errOut, code := segue(t, lowerCaseSong, "-key", "E", "-save", saved); code != 0 {
		t.Fatalf("failed: %s%s", out, errOut)
	}
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	check(t, string(got), lines(
		"Low Song",
		"Key: E",
		"",
		"Verse 1",
		"[E]Walking [c#m]down the [A]line with [E/g#]you",
		"[f#m]Never [b7]looking [c]back [g#m7/d#]",
	))
}

func TestUnreadBracketsAreReported(t *testing.T) {
	song := lines(
		"Song [live version]", // 1: a title is not part of the song
		"Key: D",
		"",
		"[Chorus]",
		"[D]One [Hm7]two [whistle] three [x2]", // 5
		"[Chorus] [G]la [N.C.]la [bridge]",
		"no chords here [Dsu4]", // 7
		"",
		"D  G  [Hm]  A  [x2]", // 9
		"D     G",
		"la la [oops] la", // 11
		"[Gsu4]",          // 12
		"[Guitar riff]",
		"[Intro] D  [what]  G", // 14
	)
	out, errOut, code := segue(t, song, "-key", "E")
	if code != 0 {
		t.Fatalf("failed: %s", errOut)
	}
	check(t, errOut, lines(
		"segue: couldn't read these as chords, so they are left as written:",
		"  line 5: [Hm7] [whistle]",
		"  line 7: [Dsu4]",
		"  line 9: [Hm]",
		"  line 11: [oops]",
		"  line 12: [Gsu4]",
		"  line 14: [what]",
	))
	// Everything round an unread bracket still moves.
	for _, want := range []string{"One [Hm7]two [whistle] three", "E  A  [Hm]  B  [x2]", "E  [what]  A"} {
		if !strings.Contains(out, want) {
			t.Errorf("chart lacks %q:\n%s", want, out)
		}
	}

	// The same list comes with a saved file, and without a change of key.
	if _, saveErr, _ := segue(t, song, "-key", "E", "-save", filepath.Join(t.TempDir(), "s.txt")); saveErr != errOut {
		t.Errorf("-save reported:\n%s", saveErr)
	}
	if _, plainErr, _ := segue(t, song); plainErr != errOut {
		t.Errorf("without a move, reported:\n%s", plainErr)
	}
}

func TestBracketedChordsOnAChordRow(t *testing.T) {
	song := "G  [d]  C [em][G]\nla la la la la la\n"
	check(t, chart(t, song, "-from", "G", "-up", "2"), lines(
		"Key: A (moved from G)",
		"",
		"A  [E]  D [F#m] [A]",
		"la la la la la   la",
	))
	s := parseSong([]byte(song))
	got := string(rewrite(s, keyMap{main: transposer{shift: 2, tonic: note{letter: 5}}}, nil))
	check(t, got, lines("A  [e]  D [f#m][A]", "la la la la la la"))
}

func TestLongLinesBreakToFitTheWindow(t *testing.T) {
	want := lines(
		"G                            D",
		"I've been thinking about the way that things have started",
		"       C                      G",
		"    to change since you went away",
	)
	inBrackets := "[G]I've been thinking about the [D]way that things have started to [C]change since you went a[G]way\n"
	above := lines(
		"G                            D                               C                      G",
		"I've been thinking about the way that things have started to change since you went away",
	)
	check(t, chart(t, inBrackets, "-width", "60"), want)
	check(t, chart(t, above, "-width", "60"), want)

	// Left to itself, segue fits the terminal window it is writing to.
	var out, errOut bytes.Buffer
	if code := run([]string{"-"}, strings.NewReader(inBrackets), &out, &errOut, screen{width: 60}); code != 0 {
		t.Fatalf("failed: %s", errOut.String())
	}
	check(t, out.String(), want)

	// Moved to another key, the line breaks in the same place.
	check(t, chart(t, inBrackets, "-width", "60", "-from", "G", "-key", "Ab"), lines(
		"Key: Ab (moved from G)",
		"",
		"Ab                           Eb",
		"I've been thinking about the way that things have started",
		"       Db                     Ab",
		"    to change since you went away",
	))

	// With no window and no -width, lines are left whole.
	check(t, chart(t, above), above)
}

func TestBreakingOtherKindsOfLine(t *testing.T) {
	tests := []struct {
		name  string
		width string
		song  string
		want  string
	}{
		{
			"words without chords", "30",
			"[G]La\nAnd every night I walk the long road home without a light\n",
			lines(
				"G",
				"La",
				"And every night I walk the",
				"    long road home without a",
				"    light",
			),
		},
		{
			"a part with no chords of its own", "30",
			"[G]And every night I walk the long road [D]home\n",
			lines(
				"G",
				"And every night I walk the",
				"              D",
				"    long road home",
			),
		},
		{
			"chords after the last word", "24",
			"[G]aaaa bbbb cccc dddd [D] [D7]\n",
			lines(
				"G                   D",
				"aaaa bbbb cccc dddd",
				"    D7",
			),
		},
		{
			"a row of chords", "24",
			"G  D/F#  Em7  C  G  D/F#  Em7  C  (let ring)\n",
			lines(
				"G  D/F#  Em7  C  G",
				"    D/F#  Em7  C",
				"    (let ring)",
			),
		},
		{
			"a row of bars breaks at a bar line", "30",
			"| G   | D/F# | Em7  | C   | G   | D/F# |\n",
			lines(
				"| G   | D/F# | Em7  | C   | G",
				"    | D/F# |",
			),
		},
		{
			"a word too long for the window is left whole", "24",
			"[G]Supercalifragilisticexpialidocious [D]is a word\n",
			lines(
				"G",
				"Supercalifragilisticexpialidocious",
				"    D",
				"    is a word",
			),
		},
		{
			"a lyric stretched for a wide chord stays in one piece", "20",
			"aaaa bbbb cccc A[G#m7]ma[D#m7]zing grace\n",
			lines(
				"aaaa bbbb cccc",
				"     G#m7 D#m7",
				"    Ama---zing",
				"    grace",
			),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check(t, chart(t, tt.song, "-width", tt.width), tt.want)
		})
	}

	if _, errOut, code := segue(t, bracketSong, "-width", "-3"); code == 0 || !strings.Contains(errOut, "-width") {
		t.Errorf("-width -3: code %d, %q", code, errOut)
	}
}

// Whatever the width, breaking lines must neither lose nor add anything, and
// must keep within the window when the song has no word wider than it.
func TestBreakingKeepsEverything(t *testing.T) {
	files := exampleSongs(t)
	words := func(chart string) []string {
		w := strings.Fields(chart)
		sort.Strings(w)
		return w
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"G", "Eb", "F#"} {
			whole := chart(t, string(data), "-from", "G", "-key", key)
			for width := 20; width <= 80; width++ {
				broken := chart(t, string(data), "-from", "G", "-key", key, "-width", strconv.Itoa(width))
				if !slices.Equal(words(broken), words(whole)) {
					t.Fatalf("%s in %s at width %d lost or gained something:\n%s", file, key, width, broken)
				}
				for _, ln := range strings.Split(broken, "\n") {
					if n := utf8.RuneCountInString(ln); n >= width {
						t.Fatalf("%s in %s at width %d has a line of %d letters: %q", file, key, width, n, ln)
					}
				}
			}
		}
	}
}

func TestKeysNobodyWritesGetTheirUsualName(t *testing.T) {
	row := "Key: G\nG  D/F#  Em7  C\n"
	tests := []struct{ asked, want string }{
		{"A#", "Key: Bb (moved from G)\n\nBb  F/A   Gm7  Eb\n"},
		{"D#", "Key: Eb (moved from G)\n\nEb  Bb/D  Cm7  Ab\n"},
		{"G#", "Key: Ab (moved from G)\n\nAb  Eb/G  Fm7  Db\n"},
		{"a#", "Key: Bb (moved from G)\n\nBb  F/A   Gm7  Eb\n"},
		// Keys that are written both ways come out the way they were asked for.
		{"F#", "Key: F# (moved from G)\n\nF#  C#/F  D#m7  B\n"},
		{"Gb", "Key: Gb (moved from G)\n\nGb  Db/F  Ebm7  B\n"},
	}
	for _, tt := range tests {
		check(t, chart(t, row, "-key", tt.asked), tt.want)
	}

	minorRow := "Key: Am\nAm  Dm  E7\n"
	check(t, chart(t, minorRow, "-key", "Dbm"), "Key: C#m (moved from Am)\n\nC#m  F#m  G#7\n")
	check(t, chart(t, minorRow, "-key", "Gb"), "Key: F#m (moved from Am)\n\nF#m  Bm  C#7\n")

	// A hint about the key to use offers the usual name too.
	if _, errOut, _ := segue(t, row, "-key", "A#m"); !strings.Contains(errOut, "-key Bb ") {
		t.Errorf("-key A#m on a major song: %q", errOut)
	}
}

func TestAskingForTheSameKeyUnderItsOtherName(t *testing.T) {
	song := "Key: F#\n[F#]La [B]la [C#]la [d#m]la [A#m/C#]la\n"
	check(t, chart(t, song, "-key", "Gb"), lines(
		"Key: Gb",
		"",
		"Gb B  Db Ebm Bbm/Db",
		"La la la la  la",
	))
	check(t, chart(t, song, "-key", "F#"), lines(
		"Key: F#",
		"",
		"F# B  C# D#m A#m/C#",
		"La la la la  la",
	))

	saved := filepath.Join(t.TempDir(), "saved.txt")
	out, errOut, code := segue(t, song, "-key", "Gb", "-save", saved)
	if code != 0 || !strings.Contains(out, "in Gb (written in F# before)") {
		t.Fatalf("code %d: %s%s", code, out, errOut)
	}
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	check(t, string(got), "Key: Gb\n[Gb]La [B]la [Db]la [ebm]la [Bbm/Db]la\n")
}

const liftSong = `Lift Song
Key: C

Verse 1
[C]Here we [G/B]go a[Am]gain to[F]night

Chorus:
[F]Sing it [G]out to the [C]crowd

Last chorus:
[Db]Here we [Ab/C]go a[Bbm]gain to[Gb]night
[Gb]Sing it [Ab]out to the [Db]crowd

[Gb]One more [Db]time
`

func TestLiftedChorusIsSpelledForItsOwnKey(t *testing.T) {
	check(t, chart(t, liftSong, "-key", "E"), lines(
		"Lift Song",
		"Key: E (moved from C)",
		"",
		"[Verse 1]",
		"E       B/D# C#m    A",
		"Here we go a-gain tonight",
		"",
		"[Chorus]",
		"A       B          E",
		"Sing it out to the crowd",
		"",
		"[Last chorus]",
		"F       C/E Dm     Bb",
		"Here we go again tonight",
		"Bb      C          F",
		"Sing it out to the crowd",
		"",
		"Bb       F",
		"One more time",
	))
	out := chart(t, liftSong, "-key", "Bb")
	for _, want := range []string{
		"Bb      F/A Gm     Eb\n",  // the verse, in Bb
		"B       F#/A# G#m    E\n", // the last chorus, in B
		"E       F#         B\n",
		"E        B\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("chart in Bb lacks %q:\n%s", want, out)
		}
	}

	// A saved file is spelled the same way.
	saved := filepath.Join(t.TempDir(), "saved.txt")
	if out, errOut, code := segue(t, liftSong, "-key", "Bb", "-save", saved); code != 0 {
		t.Fatalf("failed: %s%s", out, errOut)
	}
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	if want := "[B]Here we [F#/A#]go a[G#m]gain to[E]night\n[E]Sing it [F#]out to the [B]crowd\n\n[E]One more [B]time\n"; !strings.HasSuffix(string(got), want) {
		t.Errorf("saved:\n%s", got)
	}

	// Where the new key has two names, it takes the one that suits the
	// song's key: Gb after F, F# after E.
	if out := chart(t, liftSong, "-key", "F"); !strings.Contains(out, "Gb      Db/F Ebm    B\n") {
		t.Errorf("chart in F:\n%s", out)
	}
	wholeStep := "Key: C\n[C]La [F]la [G]la\n\n[D]La [G]la [A]la [Bm]la\n"
	if out := chart(t, wholeStep, "-key", "E"); !strings.Contains(out, "F# B  C# D#m\n") {
		t.Errorf("whole-step lift in E:\n%s", out)
	}
}

func TestKeyChangeNamedInTheFile(t *testing.T) {
	song := `{key: C}
[C]La [F]la [G]la

{key: A}
[D]La [A]la
[F#m]la
`
	// D and A alone could pass for borrowed chords in C; the file says A.
	check(t, chart(t, song, "-key", "Eb"), lines(
		"Key: Eb (moved from C)",
		"",
		"Eb Ab Bb",
		"La la la",
		"",
		"F  C",
		"La la",
		"Am",
		"la",
	))
	saved := filepath.Join(t.TempDir(), "saved.txt")
	if out, errOut, code := segue(t, song, "-key", "Eb", "-save", saved); code != 0 {
		t.Fatalf("failed: %s%s", out, errOut)
	}
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	check(t, string(got), "{key: Eb}\n[Eb]La [Ab]la [Bb]la\n\n{key: C}\n[F]La [C]la\n[Am]la\n")
}

const sharpTypedSong = `Sent Song
Key: Bb

Verse:
[A#]Walking [D#]down the [F]line with [gm]you
[D#]Never [A#/D]looking [Cm7]back [F7]

Outro: A#  D#  F  A#
`

func TestAskingForTheKeyASongIsInPutsItsSpellingRight(t *testing.T) {
	check(t, chart(t, sharpTypedSong, "-key", "Bb"), lines(
		"Sent Song",
		"Key: Bb",
		"",
		"[Verse]",
		"Bb      Eb       F         Gm",
		"Walking down the line with you",
		"Eb    Bb/D    Cm7  F7",
		"Never looking back",
		"",
		"[Outro]",
		"Bb  Eb  F  Bb",
	))

	saved := filepath.Join(t.TempDir(), "saved.txt")
	out, errOut, code := segue(t, sharpTypedSong, "-key", "Bb", "-save", saved)
	if code != 0 || !strings.Contains(out, "with its chords spelled for Bb") {
		t.Fatalf("code %d: %s%s", code, out, errOut)
	}
	got, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	check(t, string(got), lines(
		"Sent Song",
		"Key: Bb",
		"",
		"Verse:",
		"[Bb]Walking [Eb]down the [F]line with [gm]you",
		"[Eb]Never [Bb/D]looking [Cm7]back [F7]",
		"",
		"Outro: Bb  Eb  F  Bb",
	))

	// Without -key the song is shown, and saved, the way it was typed.
	if out := chart(t, sharpTypedSong); !strings.Contains(out, "A#      D#       F         Gm") {
		t.Errorf("plain chart changed the spelling:\n%s", out)
	}
	if out := chart(t, sharpTypedSong, "-up", "12"); !strings.Contains(out, "A#  D#  F  A#") {
		t.Errorf("-up 12 changed the spelling:\n%s", out)
	}

	// The same goes when the file doesn't name its key.
	unnamed := "[A#]La [D#]la [F]la [A#]la\n"
	out, errOut, _ = segue(t, unnamed, "-key", "Bb")
	if !strings.Contains(out, "Bb Eb F  Bb") || !strings.Contains(errOut, "it's Bb") {
		t.Errorf("unnamed key: %s%s", out, errOut)
	}
}

func TestHeadingsWithExtraWords(t *testing.T) {
	song := lines(
		"Head Song",
		"",
		"Verse 3 (quiet)",
		"[G]La la [C]la",
		"",
		"Guitar solo",
		"G  C  D  G",
		"",
		"Last chorus",
		"[G]Sing it [D]out",
		"Break my heart",
		"and the last chorus too",
		"",
		"Take me to the bridge",
		"[C]La [G]la",
		"",
		"G        C",
		"Guitar solo for me",
		"",
		"Bridge over troubled water",
	)
	check(t, chart(t, song), lines(
		"Head Song",
		"",
		"[Verse 3 (quiet)]",
		"G     C",
		"La la la",
		"",
		"[Guitar solo]",
		"G  C  D  G",
		"",
		"[Last chorus]",
		"G       D",
		"Sing it out",
		"Break my heart",
		"and the last chorus too",
		"",
		"Take me to the bridge",
		"C  G",
		"La la",
		"",
		"G        C",
		"Guitar solo for me",
		"",
		"Bridge over troubled water",
	))
}

func TestWhatCountsAsAHeading(t *testing.T) {
	// Each of these is tried as a line of its own after a blank line.
	headings := []string{
		"Chorus", "Verse 2", "Solo", "Last chorus", "Final Chorus", "Guitar solo", "Verse 3 (quiet)",
		"2nd verse", "Bass solo (8 bars)", "Chorus x2", "Double chorus x2", "Instrumental break",
		"Short intro", "Verse two", "Chorus B", "Pre-chorus 2", "Repeat chorus", "Half-time bridge",
		"Guitar solo:", "Verse 3 (quiet):", "[Whistle solo]",
	}
	for _, text := range headings {
		s := parseSong([]byte("Title\n\n" + text + "\n[G]La la\n"))
		if len(s.lines) < 2 || s.lines[1].kind != sectionLine {
			t.Errorf("%q was not read as a heading", text)
		}
	}
	lyrics := []string{
		"Bridge over troubled water", "Take me to the bridge", "Break my heart", "Chorus of angels",
		"One more verse to go", "Solo tonight", "Tag along with me", "The ending was the hardest part",
		"Hook line and sinker", "Guitar solos all night",
	}
	for _, text := range lyrics {
		s := parseSong([]byte("Title\n\n" + text + "\n[G]La la\n"))
		if len(s.lines) < 2 || s.lines[1].kind != lyricLine {
			t.Errorf("%q was read as a heading", text)
		}
	}
	// In the middle of a verse the looser wording is taken for a lyric.
	s := parseSong([]byte("Title\n\n[G]La la\nGuitar solo\nLast chorus\n"))
	for _, ln := range s.lines {
		if ln.kind == sectionLine {
			t.Errorf("%q was read as a heading in the middle of a verse", ln.text)
		}
	}
}

func TestMajorAndMinorKeys(t *testing.T) {
	minorSong := "{key: Am}\n[Am]La [Dm]la [E7]la\n"
	// A bare key name follows the song: C for a minor song means C minor.
	if out := chart(t, minorSong, "-key", "C"); !strings.Contains(out, "Key: Cm (moved from Am)") {
		t.Errorf("-key C on a minor song gave:\n%s", out)
	}
	_, errOut, code := segue(t, minorSong, "-key", "C major")
	if code == 0 || !strings.Contains(errOut, "A minor") || !strings.Contains(errOut, "-key Cm") {
		t.Errorf("-key 'C major' on a minor song: code %d, %q", code, errOut)
	}
	_, errOut, code = segue(t, bracketSong, "-key", "Em")
	if code == 0 || !strings.Contains(errOut, "G major") || !strings.Contains(errOut, "-key E ") {
		t.Errorf("-key Em on a major song: code %d, %q", code, errOut)
	}
}

func TestBadInvocations(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"-key", "H"}, "isn't a key"},
		{[]string{"-from", "zz", "-key", "G"}, "isn't a key"},
		{[]string{"-key", "A", "-up", "2"}, "not both"},
		{[]string{"-loud"}, "-loud"},
		{[]string{"-up", "two"}, "two"},
		{[]string{"another.txt"}, "one song file"},
	}
	for _, tt := range tests {
		out, errOut, code := segue(t, bracketSong, tt.args...)
		if code == 0 || out != "" || !strings.Contains(errOut, tt.want) {
			t.Errorf("segue %v: code %d, stdout %q, stderr %q", tt.args, code, out, errOut)
		}
	}

	_, errOut, code := segue(t, "Just words\nand more words\n", "-key", "G")
	if code == 0 || !strings.Contains(errOut, "no chords") {
		t.Errorf("-key on a song without chords: code %d, %q", code, errOut)
	}

	var out, errOut2 bytes.Buffer
	if code := run(nil, strings.NewReader(""), &out, &errOut2, screen{}); code != 2 || !strings.Contains(errOut2.String(), "segue SONG") {
		t.Errorf("no arguments: code %d, %q", code, errOut2.String())
	}
	if code := run([]string{"no-such-song.txt"}, strings.NewReader(""), &out, &errOut2, screen{}); code != 1 {
		t.Errorf("missing file: code %d", code)
	}
}

func TestTerminalStyling(t *testing.T) {
	var out, errOut bytes.Buffer
	run([]string{"-"}, strings.NewReader(bracketSong), &out, &errOut, screen{styled: true})
	got := out.String()
	for _, want := range []string{"\x1b[1;4mAmazing Grace\x1b[0m", " \x1b[1mG\x1b[0m      \x1b[1mG7\x1b[0m", "\x1b[1m[Verse 1]\x1b[0m"} {
		if !strings.Contains(got, want) {
			t.Errorf("styled chart lacks %q:\n%q", want, got)
		}
	}
}

func TestSaveKeepsTheFileAsWritten(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "song.txt")
	dst := filepath.Join(dir, "song in E.txt")
	song := "\ufeffMy Song\r\nKey:  G \r\n\r\n# note\r\nIntro:\tG  D/F#  Em\r\n\r\nG              D/F#\r\nWell hello there\r\nA[G]mazing [C]grace [Chorus] [x2]\r\n{key: G}\r\n"
	if err := os.WriteFile(src, []byte(song), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	// Options may come after the file name.
	if code := run([]string{src, "-key", "E", "-save", dst}, nil, &out, &errOut, screen{}); code != 0 {
		t.Fatalf("failed: %s", errOut.String())
	}
	if want := "Saved " + dst + " in E (moved from G)\n"; out.String() != want {
		t.Errorf("printed %q, want %q", out.String(), want)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	want := "\ufeffMy Song\r\nKey:  E \r\n\r\n# note\r\nIntro:\tE  B/D#  C#m\r\n\r\nE              B/D#\r\nWell hello there\r\nA[E]mazing [A]grace [Chorus] [x2]\r\n{key: E}\r\n"
	if string(got) != want {
		t.Errorf("saved:\n%q\nwant:\n%q", got, want)
	}

	// Without a change of key the file is copied byte for byte.
	out.Reset()
	if code := run([]string{src, "-save", dst, "-replace"}, nil, &out, &errOut, screen{}); code != 0 {
		t.Fatalf("failed: %s", errOut.String())
	}
	if got, _ := os.ReadFile(dst); string(got) != song {
		t.Errorf("unmoved save changed the file:\n%q", got)
	}
}

func TestSaveWillNotWriteOverAFileUnlessTold(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "song.txt")
	const original = "Key: G\n[G]La [C]la [D]la\n"
	if err := os.WriteFile(src, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	save := func(args ...string) (stdout, stderr string, code int) {
		var out, errOut bytes.Buffer
		code = run(append([]string{src}, args...), nil, &out, &errOut, screen{})
		return out.String(), errOut.String(), code
	}
	unchanged := func(path, want string) {
		t.Helper()
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Errorf("%s was changed:\n%s", path, got)
		}
	}

	// Onto the song itself.
	out, errOut, code := save("-key", "A", "-save", src)
	if code != 1 || out != "" || !strings.Contains(errOut, "already there") || !strings.Contains(errOut, "-replace") {
		t.Errorf("saving over the original: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	unchanged(src, original)

	// Onto another file that exists.
	other := filepath.Join(dir, "other.txt")
	if err := os.WriteFile(other, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := save("-key", "A", "-save", other); code != 1 || !strings.Contains(errOut, "already there") {
		t.Errorf("saving over another file: code %d, stderr %q", code, errOut)
	}
	unchanged(other, "keep me\n")

	// The refusal is all that is said, even when there is more to say.
	if _, errOut, _ := save("-from", "G", "-key", "A", "-save", other); strings.Count(errOut, "\n") != 1 {
		t.Errorf("refusal came with more: %q", errOut)
	}

	// With -replace both go ahead.
	if out, errOut, code := save("-key", "A", "-save", other, "-replace"); code != 0 || !strings.Contains(out, "Saved") {
		t.Fatalf("-replace: code %d, %s%s", code, out, errOut)
	}
	unchanged(other, "Key: A\n[A]La [D]la [E]la\n")
	if _, errOut, code := save("-key", "A", "-save", src, "-replace"); code != 0 {
		t.Fatalf("-replace onto the original: code %d, %s", code, errOut)
	}
	unchanged(src, "Key: A\n[A]La [D]la [E]la\n")

	// A new file needs no -replace, and -replace needs -save.
	if _, errOut, code := save("-key", "G", "-save", filepath.Join(dir, "new.txt")); code != 0 {
		t.Errorf("saving a new file: code %d, %s", code, errOut)
	}
	if _, errOut, code := save("-replace"); code != 2 || !strings.Contains(errOut, "-save") {
		t.Errorf("-replace alone: code %d, %q", code, errOut)
	}
}

func TestSaveKeepsChordsOverTheirWords(t *testing.T) {
	s := parseSong([]byte("G  C    D\nla la la la\n|G |C\n"))
	got := string(rewrite(s, keyMap{main: transposer{shift: 1, tonic: note{letter: 5, acc: -1}}}, nil))
	check(t, got, lines("Ab Db   Eb", "la la la la", "|Ab |Db"))

	s = parseSong([]byte("Ab Db   Eb\nla la la la\n"))
	got = string(rewrite(s, keyMap{main: transposer{shift: 11, tonic: note{letter: 4}}}, nil))
	check(t, got, lines("G  C    D", "la la la la"))
}

// A saved song must read back as the same chart the screen showed, in every
// key, for both ways of writing chords.
func TestSavedSongMatchesChart(t *testing.T) {
	files := exampleSongs(t)
	body := func(chart string) string {
		var keep []string
		for _, ln := range strings.Split(chart, "\n") {
			if !strings.HasPrefix(ln, "Key: ") {
				keep = append(keep, ln)
			}
		}
		return strings.Join(keep, "\n")
	}
	for _, file := range files {
		for up := 1; up < 12; up++ {
			saved := filepath.Join(t.TempDir(), "saved.txt")
			var shown, discard, errOut bytes.Buffer
			if code := run([]string{file, "-up", strconv.Itoa(up)}, nil, &shown, &errOut, screen{}); code != 0 {
				t.Fatalf("%s up %d: %s", file, up, errOut.String())
			}
			if code := run([]string{file, "-up", strconv.Itoa(up), "-save", saved}, nil, &discard, &errOut, screen{}); code != 0 {
				t.Fatalf("%s up %d: %s", file, up, errOut.String())
			}
			var reread bytes.Buffer
			if code := run([]string{saved}, nil, &reread, &errOut, screen{}); code != 0 {
				t.Fatalf("%s up %d: %s", file, up, errOut.String())
			}
			if body(reread.String()) != body(shown.String()) {
				t.Errorf("%s up %d: saved file reads back as\n%s\nbut the chart was\n%s", file, up, reread.String(), shown.String())
			}
		}
	}
}
