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
	width int // longest line to write; 0 for no limit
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
// header's description of the key, or empty to leave it out. Lines of the
// song longer than width are broken to fit; a width of 0 leaves them whole.
func renderChart(s *song, keyLine string, keys keyMap, st style, width int) string {
	r := &renderer{t: keys.main, st: st, width: width, blank: true}
	plain := func(s string) string { return s }
	r.text(s.title, st.title)
	for _, h := range s.header {
		r.text(h, plain)
	}
	r.text(keyLine, plain)
	for _, m := range s.meta {
		r.text(m.label+": "+m.value, plain)
	}
	r.gap()
	for _, ln := range s.lines {
		switch ln.kind {
		case blankLine:
			r.gap()
		case sectionLine:
			r.gap()
			r.text("["+ln.text+"]", st.section)
		case commentLine:
			r.text("("+ln.text+")", st.faint)
		case verbatimLine:
			r.line(ln.text)
		case lyricLine:
			r.t = keys.at(ln.part)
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
	if marked && !wordy {
		r.row(segs)
		return
	}
	r.pair(segs)
}

func isBarText(s string) bool { return strings.Trim(s, "|:") == "" }

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func (r *renderer) styled(m *mark, name string) string {
	if m.chords == 0 {
		return name
	}
	return r.st.chord(name)
}

// wrapIndent starts each continuation of a line that was too long for the
// window, so it reads as more of the same line rather than a new one.
const wrapIndent = "    "

// placed is a mark and the column of the lyric it stands over.
type placed struct {
	col  int
	name string
	mark *mark
}

// layout sets a line's lyric out in columns and places its marks over it.
// When a chord name is wider than the words it sits over, the lyric is
// stretched so the next chord still starts above its own syllable.
func (r *renderer) layout(segs []seg) (lyric []rune, marks []placed) {
	end := 0 // column just past the last mark
	for i, sg := range segs {
		if sg.mark != nil {
			name := r.t.show(*sg.mark)
			marks = append(marks, placed{len(lyric), name, sg.mark})
			end = len(lyric) + utf8.RuneCountInString(name)
		}
		lyric = append(lyric, []rune(sg.text)...)
		if i+1 < len(segs) && len(lyric) <= end {
			fill := ' '
			if splitsWord(sg.text, segs[i+1].text) {
				fill = '-'
			}
			for len(lyric) <= end {
				lyric = append(lyric, fill)
			}
		}
	}
	// Marks past the last word stand over spaces, so that every mark has a
	// column of lyric under it.
	for len(marks) > 0 && len(lyric) <= marks[len(marks)-1].col {
		lyric = append(lyric, ' ')
	}
	return lyric, marks
}

// pair writes a lyric with its marks on a row above it. A line too long for
// the window is broken at gaps between words, each part taking the marks that
// stand over it.
func (r *renderer) pair(segs []seg) {
	lyric, marks := r.layout(segs)
	markAt := func(col int) bool {
		for _, m := range marks {
			if m.col == col {
				return true
			}
		}
		return false
	}
	indent := ""
	for start := 0; start < len(lyric); indent = wrapIndent {
		end := r.breakAt(lyric, marks, start, r.width-len(indent))
		var top strings.Builder
		topW := 0
		for _, m := range marks {
			if m.col < start || m.col >= end {
				continue
			}
			top.WriteString(strings.Repeat(" ", m.col-start-topW))
			top.WriteString(r.styled(m.mark, m.name))
			topW = m.col - start + utf8.RuneCountInString(m.name)
		}
		if top.Len() > 0 {
			r.line(indent + top.String())
		}
		if text := strings.TrimRight(string(lyric[start:end]), " "); text != "" {
			r.line(indent + text)
		}
		for start = end; start < len(lyric) && lyric[start] == ' ' && !markAt(start); start++ {
		}
	}
}

// text writes a line that has no marks, such as a heading, broken at gaps
// between words if it is too long for the window. dress styles each part.
func (r *renderer) text(s string, dress func(string) string) {
	runes := []rune(s)
	indent := ""
	for start := 0; start < len(runes); indent = wrapIndent {
		end := r.breakAt(runes, nil, start, r.width-len(indent))
		r.line(indent + dress(strings.TrimRight(string(runes[start:end]), " ")))
		for start = end; start < len(runes) && runes[start] == ' '; start++ {
		}
	}
}

// breakAt finds where the part of a line starting at column start has to end
// to fit in width columns: the whole rest of the line if that fits, otherwise
// the last gap between words that does. A part with no such gap runs to its
// first gap and is left too long.
func (r *renderer) breakAt(lyric []rune, marks []placed, start, width int) int {
	fits := func(end int) bool {
		words := end
		for words > start && lyric[words-1] == ' ' {
			words--
		}
		if words-start > width {
			return false
		}
		for _, m := range marks {
			if m.col >= start && m.col < end && m.col-start+utf8.RuneCountInString(m.name) > width {
				return false
			}
		}
		return true
	}
	if r.width == 0 || fits(len(lyric)) {
		return len(lyric)
	}
	best := len(lyric)
	for b, found := start+1, false; b < len(lyric); b++ {
		if lyric[b] != ' ' {
			continue
		}
		gapStart := lyric[b-1] != ' '
		for _, m := range marks {
			gapStart = gapStart || m.col == b
		}
		if !gapStart {
			continue
		}
		if !fits(b) {
			if !found {
				best = b
			}
			break
		}
		best, found = b, true
	}
	return best
}

func splitsWord(before, after string) bool {
	last, _ := utf8.DecodeLastRuneInString(before)
	first, _ := utf8.DecodeRuneInString(after)
	return before != "" && after != "" && (isWordRune(last) || last == '\'') && isWordRune(first)
}

// row writes chords that have no words under them on one line, keeping the
// original spacing as far as the new chord names allow. A row too long for
// the window is broken between chords, at a bar line where there is one.
func (r *renderer) row(segs []seg) {
	type unit struct {
		plain, styled string
		gap           string // what follows the mark, up to the next one
		bar           bool
	}
	var units []unit
	lead := ""
	for i, sg := range segs {
		if sg.mark == nil {
			lead = sg.text
			continue
		}
		text := sg.text
		name := r.t.show(*sg.mark)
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
		if n := len(units); n > 0 && units[n-1].gap == "" {
			// Marks written without a space between them stay together.
			units[n-1].plain += name
			units[n-1].styled += r.styled(sg.mark, name)
			units[n-1].gap = text
			continue
		}
		units = append(units, unit{name, r.styled(sg.mark, name), text, isBarText(sg.mark.raw)})
	}

	indent := ""
	for from := 0; from < len(units); indent, lead = wrapIndent, "" {
		// Take as many units as fit, and always at least one.
		to, w := from, len(indent)+utf8.RuneCountInString(lead)
		for ; to < len(units); to++ {
			w += utf8.RuneCountInString(units[to].plain)
			if r.width > 0 && w > r.width && to > from {
				break
			}
			w += utf8.RuneCountInString(units[to].gap)
		}
		if to < len(units) {
			// Starting the next part at a bar line keeps bars whole, as long
			// as that part is more than a lone closing bar.
			for j := min(to, len(units)-2); j > from; j-- {
				if units[j].bar {
					to = j
					break
				}
			}
		}
		var b strings.Builder
		b.WriteString(indent + lead)
		for _, u := range units[from:to] {
			b.WriteString(u.styled + u.gap)
		}
		r.line(strings.TrimRight(b.String(), " "))
		from = to
	}
}
