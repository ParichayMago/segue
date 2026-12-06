package main

import (
	"regexp"
	"strings"
)

const letterNames = "CDEFGAB"

var letterPitch = [7]int{0, 2, 4, 5, 7, 9, 11}

// note is a note name: a letter (index into letterNames) and an accidental
// (-1 flat, 0 natural, +1 sharp).
type note struct {
	letter int
	acc    int
}

func (n note) pitch() int { return mod12(letterPitch[n.letter] + n.acc) }

func (n note) String() string {
	s := letterNames[n.letter : n.letter+1]
	switch n.acc {
	case 1:
		s += "#"
	case -1:
		s += "b"
	}
	return s
}

func mod12(n int) int { return ((n % 12) + 12) % 12 }

// readNote reads a note name from the start of s and returns what follows it.
func readNote(s string) (n note, rest string, ok bool) {
	if s == "" {
		return n, s, false
	}
	i := strings.IndexByte(letterNames, s[0])
	if i < 0 {
		return n, s, false
	}
	n.letter = i
	rest = s[1:]
	for _, a := range []struct {
		sign string
		acc  int
	}{{"#", 1}, {"♯", 1}, {"b", -1}, {"♭", -1}} {
		if strings.HasPrefix(rest, a.sign) {
			n.acc = a.acc
			rest = rest[len(a.sign):]
			break
		}
	}
	return n, rest, true
}

// chord is a chord name split into the parts that move when transposing (root
// and bass) and the part that doesn't (quality: "m7", "sus4", "maj7#11"...).
type chord struct {
	root    note
	quality string
	bass    note
	hasBass bool
}

// qualityRE is deliberately strict so that ordinary words starting with A-G
// ("Chorus", "Bridge", "Dad") are not taken for chords.
var qualityRE = regexp.MustCompile(`^(?:maj|min|dim|aug|sus|add|alt|omit|no|m|M|[0-9]+|/[0-9]+|[#b♯♭+°øΔ^(),-])*\**$`)

func parseChord(s string) (chord, bool) {
	root, rest, ok := readNote(s)
	if !ok {
		return chord{}, false
	}
	c := chord{root: root, quality: rest}
	if i := strings.LastIndexByte(rest, '/'); i >= 0 {
		if b, tail, ok := readNote(rest[i+1:]); ok && tail == "" {
			c.quality, c.bass, c.hasBass = rest[:i], b, true
		}
	}
	// A second accidental straight after the root ("Abb", "F##5") can't be
	// told apart from the root's own once the chord has moved, so such names
	// are left alone rather than risk changing what they mean.
	if strings.IndexAny(c.quality, "#b♯♭") == 0 || !qualityRE.MatchString(c.quality) {
		return chord{}, false
	}
	return c, true
}

func (c chord) String() string {
	s := c.root.String() + c.quality
	if c.hasBass {
		s += "/" + c.bass.String()
	}
	return s
}

type flavour int

const (
	majorChord flavour = iota
	minorChord
	dimChord
	openChord // no third: sus and power chords fit major and minor alike
)

func (c chord) flavour() flavour {
	q := c.quality
	switch {
	case strings.HasPrefix(q, "dim"), strings.HasPrefix(q, "°"), strings.HasPrefix(q, "ø"):
		return dimChord
	case strings.HasPrefix(q, "maj"), strings.HasPrefix(q, "M"):
		return majorChord
	case strings.HasPrefix(q, "m"), strings.HasPrefix(q, "-"):
		if strings.Contains(q, "b5") {
			return dimChord
		}
		return minorChord
	case strings.Contains(q, "sus"), q == "5":
		return openChord
	}
	return majorChord
}

var (
	sharpNames = [12]note{{0, 0}, {0, 1}, {1, 0}, {1, 1}, {2, 0}, {3, 0}, {3, 1}, {4, 0}, {4, 1}, {5, 0}, {5, 1}, {6, 0}}
	flatNames  = [12]note{{0, 0}, {1, -1}, {1, 0}, {2, -1}, {2, 0}, {3, 0}, {4, -1}, {4, 0}, {5, -1}, {5, 0}, {6, -1}, {6, 0}}
)

// degreeStep says how many letters above the base each semitone step is
// written: 1 semitone up is a flat second, 6 a sharp fourth, and so on. The
// same table suits major and minor keys.
var degreeStep = [12]int{0, 1, 1, 2, 2, 3, 3, 4, 5, 5, 6, 6}

// spell names a pitch the way it is written relative to base, so that in E the
// seventh is D# while in F it is Eb. Names a band chart wouldn't use (Cb, E#,
// double sharps and flats) are replaced by their plain equivalents.
func spell(pitch int, base note) note {
	pitch = mod12(pitch)
	n := note{letter: (base.letter + degreeStep[mod12(pitch-base.pitch())]) % 7}
	n.acc = mod12(pitch-letterPitch[n.letter]+6) - 6
	if n.acc < -1 || n.acc > 1 || n.awkward() {
		if base.acc < 0 {
			return flatNames[pitch]
		}
		return sharpNames[pitch]
	}
	return n
}

func (n note) awkward() bool {
	switch letterNames[n.letter] {
	case 'C', 'F':
		return n.acc < 0
	case 'E', 'B':
		return n.acc > 0
	}
	return false
}

// transposer moves chords up by shift semitones and spells the results for a
// key whose tonic is tonic.
type transposer struct {
	shift int
	tonic note
}

func (t transposer) chord(c chord) chord {
	if t.shift == 0 {
		return c
	}
	out := c
	out.root = spell(c.root.pitch()+t.shift, t.tonic)
	if c.hasBass {
		out.bass = spell(c.bass.pitch()+t.shift, out.root)
	}
	return out
}

// mark is something written above the lyrics: usually one chord, sometimes
// several ("G D"), a bracketed one ("(G)"), or a non-chord note such as "x2".
type mark struct {
	raw    string
	parts  []markPart
	chords int
}

type markPart struct {
	lit     string
	chord   chord
	isChord bool
}

var spaceRunRE = regexp.MustCompile(`\s+|\S+`)

func parseMark(raw string) mark {
	m := mark{raw: raw}
	for _, f := range spaceRunRE.FindAllString(raw, -1) {
		if strings.TrimSpace(f) == "" {
			m.parts = append(m.parts, markPart{lit: f})
			continue
		}
		name := f
		if strings.HasPrefix(f, "(") {
			m.parts = append(m.parts, markPart{lit: "("})
			name = f[1:]
		}
		c, ok := parseChord(name)
		if !ok {
			return mark{raw: raw}
		}
		m.parts = append(m.parts, markPart{chord: c, isChord: true})
		m.chords++
	}
	return m
}

func (t transposer) mark(m mark) string {
	if t.shift == 0 || m.chords == 0 {
		return m.raw
	}
	var b strings.Builder
	for _, p := range m.parts {
		if p.isChord {
			b.WriteString(t.chord(p.chord).String())
		} else {
			b.WriteString(p.lit)
		}
	}
	return b.String()
}
