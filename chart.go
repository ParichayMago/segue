package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// style adds terminal emphasis when on, and nothing otherwise.
type style struct{ on bool }

func (st style) wrap(code, s string) string {
	if !st.on || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (st style) title(s string) string   { return st.wrap("1;4", s) }
func (st style) chord(s string) string   { return st.wrap("1", s) }
func (st style) section(s string) string { return st.wrap("1", s) }
func (st style) faint(s string) string   { return st.wrap("2", s) }

type renderer struct {
	t     transposer
	st    style
	out   strings.Builder
	blank bool // the last thing written was a blank line, or nothing yet
}

func (r *renderer) line(s string) {
	r.out.WriteString(s)
	r.out.WriteByte('\n')
	r.blank = false
}

func (r *renderer) gap() {
	if !r.blank {
		r.out.WriteByte('\n')
		r.blank = true
	}
}

// renderChart draws the song with its chords above the words. keyLine is the
// header's description of the key, or empty to leave it out.
func renderChart(s *song, keyLine string, t transposer, st style) string {
	r := &renderer{t: t, st: st, blank: true}
	if s.title != "" {
		r.line(st.title(s.title))
	}
	for _, h := range s.header {
		r.line(h)
	}
	if keyLine != "" {
		r.line(keyLine)
	}
	for _, m := range s.meta {
		r.line(m.label + ": " + m.value)
	}
	r.gap()
	for _, ln := range s.lines {
		switch ln.kind {
		case blankLine:
			r.gap()
		case sectionLine:
			r.gap()
			r.line(st.section("[" + ln.text + "]"))
		case commentLine:
			r.line(st.faint("(" + ln.text + ")"))
		case verbatimLine:
			r.line(ln.text)
		case lyricLine:
			r.lyric(ln.segs)
		}
	}
	return strings.TrimRight(r.out.String(), "\n") + "\n"
}

func (r *renderer) lyric(segs []seg) {
	marked, wordy := false, false
	for _, sg := range segs {
		marked = marked || sg.mark != nil
		wordy = wordy || strings.IndexFunc(sg.text, isWordRune) >= 0
	}
	switch {
	case !marked:
		r.line(segs[0].text)
	case !wordy:
		r.row(segs)
	default:
		r.pair(segs)
	}
}

func isBarText(s string) bool { return strings.Trim(s, "|:") == "" }

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func (r *renderer) styled(m *mark, name string) string {
	if m.chords == 0 {
		return name
	}
	return r.st.chord(name)
}

// pair writes a row of chords and the lyric under it. When a chord name is
// wider than the words it sits over, the lyric is stretched so the next chord
// still starts above its own syllable.
func (r *renderer) pair(segs []seg) {
	var top, bottom strings.Builder
	topW, bottomW := 0, 0
	for i, sg := range segs {
		if sg.mark != nil {
			name := r.t.mark(*sg.mark)
			top.WriteString(strings.Repeat(" ", bottomW-topW))
			top.WriteString(r.styled(sg.mark, name))
			topW = bottomW + utf8.RuneCountInString(name)
		}
		bottom.WriteString(sg.text)
		bottomW += utf8.RuneCountInString(sg.text)
		if i+1 < len(segs) && bottomW <= topW {
			fill := " "
			if splitsWord(sg.text, segs[i+1].text) {
				fill = "-"
			}
			bottom.WriteString(strings.Repeat(fill, topW+1-bottomW))
			bottomW = topW + 1
		}
	}
	r.line(strings.TrimRight(top.String(), " "))
	r.line(strings.TrimRight(bottom.String(), " "))
}

func splitsWord(before, after string) bool {
	last, _ := utf8.DecodeLastRuneInString(before)
	first, _ := utf8.DecodeRuneInString(after)
	return before != "" && after != "" && (isWordRune(last) || last == '\'') && isWordRune(first)
}

// row writes chords that have no words under them on a single line, keeping
// the original spacing as far as the new chord names allow.
func (r *renderer) row(segs []seg) {
	var b strings.Builder
	for i, sg := range segs {
		text := sg.text
		if sg.mark != nil {
			name := r.t.mark(*sg.mark)
			b.WriteString(r.styled(sg.mark, name))
			grown := utf8.RuneCountInString(name) - utf8.RuneCountInString(sg.mark.raw)
			spaces := len(text) - len(strings.TrimLeft(text, " "))
			switch {
			case i == len(segs)-1:
			case grown > 0:
				text = text[min(grown, max(spaces-1, 0)):]
			case grown < 0 && spaces > 0:
				text = strings.Repeat(" ", -grown) + text
			}
			if i+1 < len(segs) && strings.TrimSpace(text) == "" && len(text) < 2 &&
				!isBarText(sg.mark.raw) && !isBarText(segs[i+1].mark.raw) {
				text = "  "
			}
		}
		b.WriteString(text)
	}
	r.line(strings.TrimRight(b.String(), " "))
}
