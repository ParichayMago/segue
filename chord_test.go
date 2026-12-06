package main

import "testing"

func TestParseChord(t *testing.T) {
	chords := []string{
		"G", "Am", "F#m7", "Bb", "Bbmaj7#11", "C/E", "D/F#", "Asus4", "G7sus4", "Cadd9",
		"E7#9", "C6/9", "Dm7b5", "A°", "G+", "C♯m", "Ebdim7", "C7(b9)", "Am/G", "B5", "A-7",
	}
	for _, s := range chords {
		if _, ok := parseChord(s); !ok {
			t.Errorf("parseChord(%q) was rejected", s)
		}
	}
	words := []string{
		"", "Chorus", "Bridge", "Coda", "Dad", "Add", "Be", "Ace", "Gone", "Baby", "Em7th",
		"H", "x2", "N.C.", "g", "Verse", "End", "Fine", "Break", "Dim", "A/Z", "Abb", "F##5",
	}
	for _, s := range words {
		if c, ok := parseChord(s); ok {
			t.Errorf("parseChord(%q) was accepted as %v", s, c)
		}
	}
}

func TestParseChordParts(t *testing.T) {
	c, ok := parseChord("Bbm7/Ab")
	if !ok || c.root.String() != "Bb" || c.quality != "m7" || !c.hasBass || c.bass.String() != "Ab" {
		t.Errorf("Bbm7/Ab parsed as %+v", c)
	}
	// "/9" is part of the chord's name, not a bass note.
	c, ok = parseChord("C6/9")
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
	}
	for _, tt := range tests {
		from, _, _ := parseKey(tt.from)
		to, _, _ := parseKey(tt.to)
		tr := transposer{shift: mod12(to.tonic.pitch() - from.tonic.pitch()), tonic: to.tonic}
		for i, name := range tt.in {
			c, ok := parseChord(name)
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
		c, _ := parseChord(name)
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
		if got := tr.mark(parseMark(tt.in)); got != tt.want {
			t.Errorf("mark %q up a tone = %q, want %q", tt.in, got, tt.want)
		}
	}
}
