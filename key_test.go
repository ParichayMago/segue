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
