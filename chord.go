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
// With anyCase the letter may be lower case, which lower reports.
func readNote(s string, anyCase bool) (n note, lower bool, rest string, ok bool) {
	if s == "" {
		return n, false, s, false
	}
	letter := s[0]
	if anyCase && letter >= 'a' && letter <= 'g' {
		lower = true
		letter -= 'a' - 'A'
	}
	i := strings.IndexByte(letterNames, letter)
	if i < 0 {
		return n, false, s, false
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
	return n, lower, rest, true
}

// chord is a chord name split into the parts that move when transposing (root
// and bass) and the part that doesn't (quality: "m7", "sus4", "maj7#11"...).
type chord struct {
	root    note
	quality string
	bass    note
	hasBass bool

	// The letter was typed in lower case, as in "bm" or "D/f#".
	lowerRoot, lowerBass bool
}

// qualityRE is deliberately strict so that ordinary words starting with A-G
// ("Chorus", "Bridge", "Dad") are not taken for chords.
var qualityRE = regexp.MustCompile(`^(?:maj|min|dim|aug|sus|add|alt|omit|no|m|M|[0-9]+|/[0-9]+|[#b♯♭+°øΔ^(),-])*\**$`)

// parseChord reads a chord name. A lower-case root ("bm") is accepted only
// with anyCase, which callers set where the text can't be a lyric; a
// lower-case bass note after a slash ("D/f#") is always accepted.
func parseChord(s string, anyCase bool) (chord, bool) {
	root, lower, rest, ok := readNote(s, anyCase)
	if !ok {
		return chord{}, false
	}
	c := chord{root: root, quality: rest, lowerRoot: lower}
	if i := strings.LastIndexByte(rest, '/'); i >= 0 {
		if b, lower, tail, ok := readNote(rest[i+1:], true); ok && tail == "" {
			c.quality, c.bass, c.hasBass, c.lowerBass = rest[:i], b, true, lower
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

// String gives the chord's name in the usual capitals.
func (c chord) String() string {
	s := c.root.String() + c.quality
	if c.hasBass {
		s += "/" + c.bass.String()
	}
	return s
}

// typed gives the chord's name in the case its letters were typed in.
func (c chord) typed() string {
	root, bass := c.root.String(), c.bass.String()
	if c.lowerRoot {
		root = strings.ToLower(root)
	}
	if c.lowerBass {
		bass = strings.ToLower(bass)
	}
	if c.hasBass {
		return root + c.quality + "/" + bass
	}
	return root + c.quality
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

// strictSpell names a pitch the way theory writes it relative to base, so
// that in E the seventh is D# while in F it is Eb. The name can be one no
// chart would use: the fourth of Gb is Cb, and its flat sixth is Ebb.
func strictSpell(pitch int, base note) note {
	pitch = mod12(pitch)
	n := note{letter: (base.letter + degreeStep[mod12(pitch-base.pitch())]) % 7}
	n.acc = mod12(pitch-letterPitch[n.letter]+6) - 6
	return n
}

// spell names a pitch relative to base as a band chart would write it: as
// strictSpell does, except that Cb, E#, double sharps and the like are
// replaced by their plain equivalents.
func spell(pitch int, base note) note {
	n := strictSpell(pitch, base)
	if n.acc < -1 || n.acc > 1 || n.awkward() {
		if base.acc < 0 {
			return flatNames[mod12(pitch)]
		}
		return sharpNames[mod12(pitch)]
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

	// respell renames chords for the key even when shift is 0, which puts
	// right a song in Bb that was typed with A# and D#.
	respell bool
}

// idle reports whether chords pass through exactly as they were written.
func (t transposer) idle() bool { return t.shift == 0 && !t.respell }

func (t transposer) chord(c chord) chord {
	if t.idle() {
		return c
	}
	out := c
	out.root = spell(c.root.pitch()+t.shift, t.tonic)
	if c.hasBass {
		// The bass is spelled against what the root really is in the key, not
		// against the plain name it may be shown under. The fourth of Gb is
		// written B but is Cb, so over it the bass notes are Db and Eb, in
		// flats like the rest of the chart, not the C# and D# of a true B.
		root := strictSpell(c.root.pitch()+t.shift, t.tonic)
		out.bass = spell(c.bass.pitch()+t.shift, root)
	}
	return out
}

// keyMap gives the transposer for each part of a song. Parts in the song's
// main key share one; a part in a key of its own has chords spelled for that
// key.
type keyMap struct {
	main  transposer
	parts []transposer
}

func (m keyMap) at(part int) transposer {
	if part < len(m.parts) {
		return m.parts[part]
	}
	return m.main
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

// parseMark reads what a mark holds. anyCase allows chords typed in lower
// case, and is set for text inside square brackets.
func parseMark(raw string, anyCase bool) mark {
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
		c, ok := parseChord(name, anyCase)
		if !ok {
			return mark{raw: raw}
		}
		m.parts = append(m.parts, markPart{chord: c, isChord: true})
		m.chords++
	}
	return m
}

// show gives the mark as the chart displays it: moved to the new key, with
// chord letters in capitals however they were typed.
func (t transposer) show(m mark) string {
	if m.chords == 0 {
		return m.raw
	}
	return m.join(func(c chord) string { return t.chord(c).String() })
}

// write gives the mark as it goes into a saved song file: moved to the new
// key, with chord letters in the case they were typed in.
func (t transposer) write(m mark) string {
	if t.idle() || m.chords == 0 {
		return m.raw
	}
	return m.join(func(c chord) string { return t.chord(c).typed() })
}

func (m mark) join(name func(chord) string) string {
	var b strings.Builder
	for _, p := range m.parts {
		if p.isChord {
			b.WriteString(name(p.chord))
		} else {
			b.WriteString(p.lit)
		}
	}
	return b.String()
}
