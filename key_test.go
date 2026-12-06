package main

import (
	"strings"
	"testing"
)

func TestParseKey(t *testing.T) {
	tests := []struct {
		in        string
		want      string
		modeGiven bool
	}{
		{"G", "G", false},
		{"Eb", "Eb", false},
		{"eb", "Eb", false},
		{"bb", "Bb", false},
		{"b", "B", false},
		{"F#m", "F#m", true},
		{"f#m", "F#m", true},
		{"bm", "Bm", true},
		{"A minor", "Am", true},
		{"Amin", "Am", true},
		{"G major", "G", true},
		{"Gmaj", "G", true},
		{"D♭", "Db", false},
		{"Cb", "B", false},
		{"E#m", "Fm", true},
		{"D (moved from G)", "D", false},
		{" C ", "C", false},
	}
	for _, tt := range tests {
		k, modeGiven, ok := parseKey(tt.in)
		if !ok || k.String() != tt.want || modeGiven != tt.modeGiven {
			t.Errorf("parseKey(%q) = %v, %v, %v; want %s, %v", tt.in, k, modeGiven, ok, tt.want, tt.modeGiven)
		}
	}
	for _, in := range []string{"", "H", "G7", "Gmajor7", "do", "#", "Gx"} {
		if k, _, ok := parseKey(in); ok {
			t.Errorf("parseKey(%q) was accepted as %v", in, k)
		}
	}
}

func TestGuessKey(t *testing.T) {
	tests := []struct{ chords, want string }{
		{"G C G D G Em C D G", "G"},
		{"Em C G D Em C G D Em", "Em"},
		{"Am G Am C Am C D Am", "Am"},
		{"E7 A7 E7 B7 A7 E7", "E"},
		{"C Am F G C", "C"},
		{"Dm7 G7 Cmaj7", "C"},
		{"Am Dm E7 Am", "Am"},
		{"F Bb C F Dm Bb C7 F", "F"},
		{"D5 G5 A5 D5", "D"},
		{"C#m A E B C#m", "C#m"},
		{"Eb Ab Bb Cm Eb", "Eb"},
	}
	for _, tt := range tests {
		var chords []chord
		for _, name := range strings.Fields(tt.chords) {
			c, ok := parseChord(name, false)
			if !ok {
				t.Fatalf("parseChord(%q) was rejected", name)
			}
			chords = append(chords, c)
		}
		if got, ok := guessKey(chords); !ok || got.String() != tt.want {
			t.Errorf("guessKey(%s) = %v, want %s", tt.chords, got, tt.want)
		}
	}
	if _, ok := guessKey(nil); ok {
		t.Error("guessKey with no chords claimed to know the key")
	}
}

func TestLocalKeys(t *testing.T) {
	tests := []struct {
		main  string
		parts []string
		want  []string
	}{
		// A last chorus lifted a half step, with short parts that follow it.
		{"C", []string{"C G/B Am F", "F G C Am", "Db Ab/C Bbm Gb", "Gb Db", "Db", ""}, []string{"C", "C", "Db", "Db", "Db", "Db"}},
		// A lift of a whole step, then back.
		{"G", []string{"G D Em C", "A E F#m D", "D A", "G D Em C"}, []string{"G", "A", "A", "G"}},
		// Borrowed chords are not a change of key.
		{"C", []string{"C F G", "Bb F", "Ab Bb C", "C Bb Ab G", "F Bb C Dm"}, []string{"C", "C", "C", "C", "C"}},
		{"G", []string{"Em B7", "Am D7", "C Cm G", "Eb F G", "F C G"}, []string{"G", "G", "G", "G", "G"}},
		{"E", []string{"E7 A7 B7", "G A E", "D A E", "C#m A B"}, []string{"E", "E", "E", "E"}},
		{"D", []string{"D A Bm G", "Bb C D", "F C G D"}, []string{"D", "D", "D"}},
		// Nor is a chorus in the relative major of a minor song.
		{"Am", []string{"Am F C G", "C G F C", "Dm E7"}, []string{"Am", "Am", "Am"}},
		// One stray chord is not enough to go on.
		{"C", []string{"C F G", "Eb", "C"}, []string{"C", "C", "C"}},
	}
	for _, tt := range tests {
		main, _, _ := parseKey(tt.main)
		var parts [][]chord
		for _, names := range tt.parts {
			var chords []chord
			for _, name := range strings.Fields(names) {
				c, ok := parseChord(name, false)
				if !ok {
					t.Fatalf("parseChord(%q) was rejected", name)
				}
				chords = append(chords, c)
			}
			parts = append(parts, chords)
		}
		for i, got := range localKeys(parts, nil, main) {
			if got.String() != tt.want[i] {
				t.Errorf("song in %s, part %q: key %s, want %s", tt.main, tt.parts[i], got, tt.want[i])
			}
		}
	}
}
