package main

import (
	"regexp"
	"strings"
)

type key struct {
	tonic note
	minor bool
}

func (k key) String() string {
	if k.minor {
		return k.tonic.String() + "m"
	}
	return k.tonic.String()
}

func (k key) describe() string {
	if k.minor {
		return k.tonic.String() + " minor"
	}
	return k.tonic.String() + " major"
}

var keyRE = regexp.MustCompile(`^\s*([A-Ga-g])([#b♯♭]?)\s*((?i:minor|min|major|maj)|m|M)?(?:[\s(].*)?$`)

// parseKey reads a key such as "G", "Eb", "f#m" or "A minor". modeGiven
// reports whether major or minor was spelled out rather than assumed.
func parseKey(s string) (k key, modeGiven, ok bool) {
	m := keyRE.FindStringSubmatch(s)
	if m == nil {
		return k, false, false
	}
	k.tonic.letter = strings.IndexByte(letterNames, strings.ToUpper(m[1])[0])
	switch m[2] {
	case "#", "♯":
		k.tonic.acc = 1
	case "b", "♭":
		k.tonic.acc = -1
	}
	if k.tonic.awkward() {
		k.tonic = sharpNames[k.tonic.pitch()]
	}
	switch mode := m[3]; {
	case mode == "":
	case mode == "m", strings.HasPrefix(strings.ToLower(mode), "min"):
		k.minor, modeGiven = true, true
	default:
		modeGiven = true
	}
	return k, modeGiven, true
}

var (
	majorTonics = [12]note{{0, 0}, {1, -1}, {1, 0}, {2, -1}, {2, 0}, {3, 0}, {3, 1}, {4, 0}, {5, -1}, {5, 0}, {6, -1}, {6, 0}}
	minorTonics = [12]note{{0, 0}, {0, 1}, {1, 0}, {2, -1}, {2, 0}, {3, 0}, {3, 1}, {4, 0}, {4, 1}, {5, 0}, {6, -1}, {6, 0}}
)

// usual gives the name a key is actually written under. A#, D# and G# major
// and Db and Gb minor would need more sharps or flats than a key signature
// holds, so they are written as Bb, Eb, Ab, C#m and F#m. Keys with two real
// names, such as F# and Gb, are left as they were asked for.
func (k key) usual() key {
	names := []string{"A#", "D#", "G#"}
	if k.minor {
		names = []string{"Dbm", "Gbm"}
	}
	for _, name := range names {
		if k.String() == name {
			return keyAt(k.tonic.pitch(), k.minor)
		}
	}
	return k
}

// keyAt gives the usual name for the key on a pitch: Eb rather than D#, F#m
// rather than Gbm.
func keyAt(pitch int, minor bool) key {
	if minor {
		return key{minorTonics[mod12(pitch)], true}
	}
	return key{majorTonics[mod12(pitch)], false}
}

// guessKey picks the key whose own chords best cover the song, leaning
// towards keys the song starts and ends on. That last part is what separates
// G from E minor, which share all their chords.
func guessKey(chords []chord) (key, bool) {
	if len(chords) == 0 {
		return key{}, false
	}
	var best key
	bestScore := -1.0
	for pitch := 0; pitch < 12; pitch++ {
		for _, minor := range []bool{false, true} {
			if score := keyFit(chords, pitch, minor); score > bestScore {
				best, bestScore = keyAt(pitch, minor), score
			}
		}
	}
	return best, true
}

func keyFit(chords []chord, tonic int, minor bool) float64 {
	isTonic := func(c chord) bool {
		if mod12(c.root.pitch()-tonic) != 0 {
			return false
		}
		switch c.flavour() {
		case openChord:
			return true
		case minorChord:
			return minor
		case majorChord:
			return !minor
		}
		return false
	}
	var inKey, onTonic float64
	for _, c := range chords {
		if belongs(mod12(c.root.pitch()-tonic), c.flavour(), minor) {
			inKey++
		}
		if isTonic(c) {
			onTonic++
		}
	}
	n := float64(len(chords))
	score := inKey/n + 0.3*onTonic/n
	if isTonic(chords[0]) {
		score += 0.15
	}
	if isTonic(chords[len(chords)-1]) {
		score += 0.25
	}
	return score
}

// fit is the share of the chords that are a key's own.
func fit(chords []chord, k key) float64 {
	n := 0
	for _, c := range chords {
		if belongs(mod12(c.root.pitch()-k.tonic.pitch()), c.flavour(), k.minor) {
			n++
		}
	}
	return float64(n) / float64(len(chords))
}

// localKeys works out which key each part of a song is in, given the chords
// of each part and the song's main key. Most songs stay in one key, and a
// part is only taken to have left it on good evidence: fewer than half its
// chords belong to the main key, while nearly all belong to some other. That
// catches a chorus lifted a half step without mistaking a bridge that borrows
// a chord or two for a change of key. Once the song has moved, a part stays
// in the new key for as long as its chords suit that key better than the main
// one. declared holds keys the file names itself; from such a part on, the
// file is taken at its word.
func localKeys(parts [][]chord, declared map[int]key, main key) []key {
	out := make([]key, len(parts))
	now, told := main, false
	for i, chords := range parts {
		if k, ok := declared[i]; ok {
			now, told = k, true
		}
		switch {
		case told, len(chords) == 0:
		case now != main && fit(chords, now) >= 0.75 && fit(chords, now) > fit(chords, main):
		case fit(chords, main) >= 0.5:
			now = main
		default:
			now = main
			roots := map[int]bool{}
			for _, c := range chords {
				roots[c.root.pitch()] = true
			}
			own, _ := guessKey(chords)
			if len(roots) >= 2 && own.tonic.pitch() != main.tonic.pitch() && fit(chords, own) >= 0.75 {
				now = own
			}
		}
		out[i] = now
	}
	return out
}

// belongs reports whether a chord on the given degree (semitones above the
// tonic) is one of the key's own chords.
func belongs(degree int, f flavour, minor bool) bool {
	var want []flavour
	if minor {
		switch degree {
		case 0, 5:
			want = []flavour{minorChord}
		case 2:
			want = []flavour{dimChord}
		case 3, 8, 10:
			want = []flavour{majorChord}
		case 7:
			want = []flavour{minorChord, majorChord}
		}
	} else {
		switch degree {
		case 0, 5, 7:
			want = []flavour{majorChord}
		case 2, 4, 9:
			want = []flavour{minorChord}
		case 11:
			want = []flavour{dimChord}
		}
	}
	for _, w := range want {
		if f == w || (f == openChord && w != dimChord) {
			return true
		}
	}
	return false
}
