package main

import "testing"

func TestParseChord(t *testing.T) {
	chords := []string{
		"G", "Am", "F#m7", "Bb", "Bbmaj7#11", "C/E", "D/F#", "Asus4", "G7sus4", "Cadd9",
		"E7#9", "C6/9", "Dm7b5", "A°", "G+", "C♯m", "Ebdim7", "C7(b9)", "Am/G", "B5", "A-7",
	}
	for _, s := range chords {
		if _, ok := parseChord(s, false); !ok {
			t.Errorf("parseChord(%q) was rejected", s)
		}
	}
	words := []string{
		"", "Chorus", "Bridge", "Coda", "Dad", "Add", "Be", "Ace", "Gone", "Baby", "Em7th",
		"H", "x2", "N.C.", "g", "Verse", "End", "Fine", "Break", "Dim", "A/Z", "Abb", "F##5",
	}
	for _, s := range words {
		if c, ok := parseChord(s, false); ok {
			t.Errorf("parseChord(%q) was accepted as %v", s, c)
		}
	}
}

func TestLowerCaseChords(t *testing.T) {
	tests := []struct{ in, capitals string }{
		{"bm", "Bm"}, {"f#m7", "F#m7"}, {"bb", "Bb"}, {"bbm", "Bbm"}, {"ab", "Ab"}, {"a", "A"},
		{"d/f#", "D/F#"}, {"D/f#", "D/F#"}, {"gsus4", "Gsus4"}, {"cmaj7", "Cmaj7"}, {"eb/g", "Eb/G"},
	}
	for _, tt := range tests {
		c, ok := parseChord(tt.in, true)
		if !ok || c.String() != tt.capitals || c.typed() != tt.in {
			t.Errorf("parseChord(%q) = %q (typed %q), %v; want %q", tt.in, c, c.typed(), ok, tt.capitals)
		}
	}
	// Words that turn up in brackets must not become chords.
	for _, word := range []string{"chorus", "bridge", "bass", "end", "add", "dim", "coda", "fade", "break", "all", "hm"} {
		if c, ok := parseChord(word, true); ok {
			t.Errorf("parseChord(%q) was accepted as %v", word, c)
		}
	}
	// Outside brackets a lower-case root could be a lyric; a bass note can't.
	if _, ok := parseChord("bm", false); ok {
		t.Error(`"bm" was accepted where lower case isn't allowed`)
	}
	if c, ok := parseChord("D/f#", false); !ok || c.typed() != "D/f#" {
		t.Errorf(`"D/f#" = %v, %v`, c, ok)
	}

	c, _ := parseChord("d/f#", true)
	moved := transposer{shift: 2, tonic: note{letter: 2}}.chord(c)
	if moved.String() != "E/G#" || moved.typed() != "e/g#" {
		t.Errorf("d/f# up a tone = %q (typed %q)", moved, moved.typed())
	}
}

func TestParseChordParts(t *testing.T) {
	c, ok := parseChord("Bbm7/Ab", false)
	if !ok || c.root.String() != "Bb" || c.quality != "m7" || !c.hasBass || c.bass.String() != "Ab" {
		t.Errorf("Bbm7/Ab parsed as %+v", c)
	}
	// "/9" is part of the chord's name, not a bass note.
	c, ok = parseChord("C6/9", false)
	if !ok || c.hasBass || c.quality != "6/9" {
		t.Errorf("C6/9 parsed as %+v", c)
	}
}

func TestTransposeSpelling(t *testing.T) {
	tests := []struct {
		from, to string
		in, want []string
	}{
		{"G", "Eb", []string{"G", "C", "D7", "Em", "Am7", "D/F#", "F", "Bm7b5"}, []string{"Eb", "Ab", "Bb7", "Cm", "Fm7", "Bb/D", "Db", "Gm7b5"}},
		{"G", "E", []string{"G", "C", "D", "Em", "Bm", "D/F#", "F", "B7"}, []string{"E", "A", "B", "C#m", "G#m", "B/D#", "D", "G#7"}},
		{"G", "B", []string{"G", "C", "D", "Em", "Am", "B7", "F", "Eb"}, []string{"B", "E", "F#", "G#m", "C#m", "D#7", "A", "G"}},
		{"C", "F", []string{"C", "F", "G", "Am", "Bb", "E7", "F#dim"}, []string{"F", "Bb", "C", "Dm", "Eb", "A7", "Bdim"}},
		{"C", "Db", []string{"C", "F", "G", "Am", "Dm", "Bb", "C/E"}, []string{"Db", "Gb", "Ab", "Bbm", "Ebm", "B", "Db/F"}},
		{"G", "F#", []string{"G", "C", "D", "Em", "Am", "Bm"}, []string{"F#", "B", "C#", "D#m", "G#m", "A#m"}},
		{"G", "Gb", []string{"G", "C", "D", "Em", "Am", "Bm"}, []string{"Gb", "B", "Db", "Ebm", "Abm", "Bbm"}},
		{"Am", "F#m", []string{"Am", "G", "C", "Dm", "E7", "F"}, []string{"F#m", "E", "A", "Bm", "C#7", "D"}},
		{"Am", "Cm", []string{"Am", "G", "C", "Dm", "E7", "F", "C/E"}, []string{"Cm", "Bb", "Eb", "Fm", "G7", "Ab", "Eb/G"}},
		{"Eb", "D", []string{"Eb", "Ab", "Bb", "Cm", "Fm", "Db"}, []string{"D", "G", "A", "Bm", "Em", "C"}},
		{"G", "G", []string{"A#", "Gb/Db"}, []string{"A#", "Gb/Db"}},
		// A root shown under a plain name (B for Cb, E for Fb, D for Ebb in
		// Gb) keeps its bass notes in the key's flats or sharps.
		{"G", "Gb", []string{"C/D", "C/E", "C/G", "F/A", "F/C", "Eb/G", "Eb/Bb", "D/F#"}, []string{"B/Db", "B/Eb", "B/Gb", "E/Ab", "E/B", "D/Gb", "D/A", "Db/F"}},
		{"C", "Db", []string{"Bb/D", "Bb/F", "Bb/C"}, []string{"B/Eb", "B/Gb", "B/Db"}},
		{"G", "F#", []string{"F#m7b5/A", "F#m7b5/C", "F#m7b5/E"}, []string{"Fm7b5/G#", "Fm7b5/B", "Fm7b5/D#"}},
		{"G", "B", []string{"G/B", "C/E", "D/F#"}, []string{"B/D#", "E/G#", "F#/A#"}},
	}
	for _, tt := range tests {
		from, _, _ := parseKey(tt.from)
		to, _, _ := parseKey(tt.to)
		tr := transposer{shift: mod12(to.tonic.pitch() - from.tonic.pitch()), tonic: to.tonic}
		for i, name := range tt.in {
			c, ok := parseChord(name, false)
			if !ok {
				t.Fatalf("parseChord(%q) was rejected", name)
			}
			if got := tr.chord(c).String(); got != tt.want[i] {
				t.Errorf("%s moved from %s to %s = %s, want %s", name, tt.from, tt.to, got, tt.want[i])
			}
		}
	}
}

// However a chord is spelled, it must sound the right number of semitones
// higher, and never be given a name a chart wouldn't use.
func TestTransposePitches(t *testing.T) {
	for _, name := range []string{"C", "C#m", "Db7", "D/F#", "Eb/G", "E", "F#m7/E", "Gb", "G#dim", "Ab/C", "A#", "Bbmaj7", "B/D#"} {
		c, _ := parseChord(name, false)
		for shift := 1; shift < 12; shift++ {
			for _, minor := range []bool{false, true} {
				for tonic := 0; tonic < 12; tonic++ {
					got := transposer{shift: shift, tonic: keyAt(tonic, minor).tonic}.chord(c)
					if got.root.pitch() != mod12(c.root.pitch()+shift) || (c.hasBass && got.bass.pitch() != mod12(c.bass.pitch()+shift)) {
						t.Fatalf("%s up %d came out as %s", name, shift, got)
					}
					if got.root.awkward() || got.bass.awkward() || got.quality != c.quality {
						t.Fatalf("%s up %d came out as %s", name, shift, got)
					}
				}
			}
		}
	}
}

func TestMark(t *testing.T) {
	tr := transposer{shift: 2, tonic: note{letter: 5}} // up a tone, into A
	tests := []struct{ in, want string }{
		{"G", "A"},
		{"(G)", "(A)"},
		{"G D/F#", "A E/G#"},
		{"x2", "x2"},
		{"N.C.", "N.C."},
		{"Chorus", "Chorus"},
		{"G then", "G then"},
	}
	for _, tt := range tests {
		if got := tr.write(parseMark(tt.in, false)); got != tt.want {
			t.Errorf("mark %q up a tone = %q, want %q", tt.in, got, tt.want)
		}
	}
}
