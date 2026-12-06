package main

import (
	"regexp"
	"strings"
	"unicode"
)

type lineKind int

const (
	blankLine lineKind = iota
	sectionLine
	commentLine
	lyricLine
	verbatimLine
)

// seg is a stretch of lyric with, optionally, a mark that sits above its start.
type seg struct {
	mark *mark
	text string
}

type line struct {
	kind lineKind
	text string // section label, comment or verbatim text
	segs []seg  // lyricLine only
}

type srcKind int

const (
	srcPlain  srcKind = iota
	srcInline         // lyrics with [chords] in them
	srcChords         // a row of chords, starting at byte offset from
	srcKey            // the key is declared in raw[from:to]
)

// srcLine is one line of the file as written, tagged with what has to change
// in it when the song is saved in another key.
type srcLine struct {
	raw      string
	eol      string // the line ending as found: "\n", "\r\n", or "" at end of file
	kind     srcKind
	from, to int
}

type metaItem struct{ label, value string }

type song struct {
	title   string
	header  []string // artist and any other notes under the title
	keyText string
	meta    []metaItem
	lines   []line

	src []srcLine
	bom bool
}

// chords lists every chord in the song in playing order.
func (s *song) chords() []chord {
	var out []chord
	for _, ln := range s.lines {
		for _, sg := range ln.segs {
			if sg.mark == nil {
				continue
			}
			for _, p := range sg.mark.parts {
				if p.isChord {
					out = append(out, p.chord)
				}
			}
		}
	}
	return out
}

const sectionWords = `intro|verse|chorus|pre[- ]?chorus|post[- ]?chorus|bridge|outro|refrain|interlude|instrumental|solo|tag|ending|coda|break|hook|turnaround|vamp|middle 8|middle eight`

var (
	directiveRE      = regexp.MustCompile(`^\s*\{\s*([^:}\s]+)\s*(?::\s*(.*?))?\s*\}\s*$`)
	metaRE           = regexp.MustCompile(`^\s*(?i:(title|artist|by|key|capo|tempo|bpm|time))\s*:\s*(.*?)\s*$`)
	bracketRE        = regexp.MustCompile(`\[([^\[\]]*)\]`)
	bracketLineRE    = regexp.MustCompile(`^\[([^\[\]]+)\]$`)
	bareSectionRE    = regexp.MustCompile(`(?i)^(?:` + sectionWords + `)(?:\s+\d+)?(?:\s*\(?(?:x\s?\d+|\d+\s?x)\)?)?\s*:?$`)
	colonSectionRE   = regexp.MustCompile(`(?i)^[^:\[\]]{0,30}\b(?:` + sectionWords + `)\b[^:\[\]]{0,30}:$`)
	labelledRE       = regexp.MustCompile(`^\s*(\[[^\[\]]+\]|[^\[\]:|]{1,30}:)\s+(\S.*)$`)
	fillerRE         = regexp.MustCompile(`^\[?(?:[-%/.]|\(?x\d+\)?|\(?\d+x\)?|\(?[Nn]\.?[Cc]\.?\)?)\]?$`)
	directiveLabelRE = regexp.MustCompile(`^label\s*=\s*"?([^"]*)"?$`)
)

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := 8 - col%8
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

// token is a word on a row of chords, with the column it starts in.
type token struct {
	col  int
	text string
	mark mark
}

func isBar(r rune) bool { return r == '|' || r == ':' }

// tokenize splits a row of chords on spaces. Bar lines form tokens of their
// own, so "|G" is a bar line followed by G, and a note in brackets such as
// "(let ring)" is kept whole.
func tokenize(s string) []token {
	var toks []token
	runes := []rune(s)
	for i := 0; i < len(runes); {
		if unicode.IsSpace(runes[i]) {
			i++
			continue
		}
		j, bar := i, isBar(runes[i])
		if runes[i] == '(' {
			for k := i + 1; k < len(runes); k++ {
				if runes[k] == ')' {
					j = k
					break
				}
			}
		}
		for j < len(runes) && !unicode.IsSpace(runes[j]) && isBar(runes[j]) == bar {
			j++
		}
		text := string(runes[i:j])
		toks = append(toks, token{col: i, text: text, mark: parseMark(text)})
		i = j
	}
	return toks
}

// chordLine reports whether s is a row of chords. Besides chords a row may
// hold bar lines, repeat counts and notes in brackets ("(let ring)"). Loose
// words are taken for notes too ("G D Em hold"), but only after the first
// chord and only while the chords outnumber them, so that a lyric such as
// "Am I a fool" or a line like "Tuning: D A D G A D" is left alone.
func chordLine(s string) ([]token, bool) {
	toks := tokenize(s)
	chords, words := 0, 0
	for _, t := range toks {
		switch {
		case t.mark.chords > 0:
			chords++
		case isBar([]rune(t.text)[0]), fillerRE.MatchString(t.text):
		case strings.HasPrefix(t.text, "(") && strings.HasSuffix(t.text, ")"):
		case chords == 0:
			return nil, false
		default:
			words++
		}
	}
	return toks, chords > words && (words == 0 || chords >= 2)
}

// inlineSegs splits lyrics with [chords] in them. Brackets that hold neither
// a chord nor a note like "x2" stay in the text as written.
func inlineSegs(s string) ([]seg, bool) {
	var segs []seg
	var cur seg
	pos, found := 0, false
	for _, loc := range bracketRE.FindAllStringSubmatchIndex(s, -1) {
		inner := strings.TrimSpace(s[loc[2]:loc[3]])
		m := parseMark(inner)
		if m.chords == 0 && !fillerRE.MatchString(inner) {
			continue
		}
		cur.text += s[pos:loc[0]]
		if cur.mark != nil || cur.text != "" {
			segs = append(segs, cur)
		}
		cur = seg{mark: &m}
		pos = loc[1]
		found = true
	}
	cur.text += s[pos:]
	segs = append(segs, cur)
	return segs, found
}

// sectionLabel recognises headings such as "[Chorus]", "Verse 2" and
// "Guitar solo:".
func sectionLabel(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := bracketLineRE.FindStringSubmatch(s); m != nil {
		inner := strings.TrimSpace(m[1])
		if parseMark(inner).chords > 0 || fillerRE.MatchString(inner) {
			return "", false
		}
		return inner, true
	}
	if bareSectionRE.MatchString(s) || colonSectionRE.MatchString(s) {
		return strings.TrimSpace(strings.TrimSuffix(s, ":")), true
	}
	return "", false
}

// labelledChords recognises a heading and chords sharing a line, as in
// "Intro: G C D". from is where the chords start in raw.
func labelledChords(raw string) (label string, from int, toks []token, ok bool) {
	m := labelledRE.FindStringSubmatchIndex(raw)
	if m == nil {
		return "", 0, nil, false
	}
	if label, ok = sectionLabel(raw[m[2]:m[3]]); !ok {
		return "", 0, nil, false
	}
	if toks, ok = chordLine(expandTabs(raw[m[4]:])); !ok {
		return "", 0, nil, false
	}
	return label, m[4], toks, true
}

// isLyric reports whether a line is plain words: no chords, heading or directive.
func isLyric(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "#") || directiveRE.MatchString(raw) {
		return false
	}
	if _, ok := sectionLabel(s); ok {
		return false
	}
	if _, ok := chordLine(s); ok {
		return false
	}
	if _, ok := inlineSegs(s); ok {
		return false
	}
	if _, _, _, ok := labelledChords(raw); ok {
		return false
	}
	return true
}

// pairSegs lays a row of chords over the lyric line beneath it, cutting the
// lyric at the column where each chord starts.
func pairSegs(toks []token, lyric string) []seg {
	runes := []rune(lyric)
	for len(runes) < toks[len(toks)-1].col {
		runes = append(runes, ' ')
	}
	var segs []seg
	if first := toks[0].col; first > 0 {
		segs = append(segs, seg{text: string(runes[:first])})
	}
	for i := range toks {
		end := len(runes)
		if i+1 < len(toks) {
			end = toks[i+1].col
		}
		segs = append(segs, seg{mark: &toks[i].mark, text: string(runes[toks[i].col:end])})
	}
	return segs
}

// rowSegs keeps a row of chords with no lyric beneath it as it was spaced.
func rowSegs(toks []token, row string) []seg {
	runes := []rune(row)
	var segs []seg
	if first := toks[0].col; first > 0 {
		segs = append(segs, seg{text: string(runes[:first])})
	}
	for i := range toks {
		start := toks[i].col + len([]rune(toks[i].text))
		end := len(runes)
		if i+1 < len(toks) {
			end = toks[i+1].col
		}
		segs = append(segs, seg{mark: &toks[i].mark, text: string(runes[start:end])})
	}
	return segs
}

type parser struct {
	s        *song
	i        int
	preamble bool
	inTab    bool
}

func parseSong(data []byte) *song {
	s := &song{}
	text := string(data)
	if strings.HasPrefix(text, "\ufeff") {
		s.bom = true
		text = strings.TrimPrefix(text, "\ufeff")
	}
	for text != "" {
		raw, rest, found := strings.Cut(text, "\n")
		ln := srcLine{raw: raw}
		if found {
			ln.eol = "\n"
		}
		if strings.HasSuffix(raw, "\r") {
			ln.raw, ln.eol = strings.TrimSuffix(raw, "\r"), "\r"+ln.eol
		}
		s.src = append(s.src, ln)
		text = rest
	}
	p := &parser{s: s, preamble: true}
	for p.i < len(s.src) {
		p.step()
	}
	return s
}

func (p *parser) add(ln line) { p.s.lines = append(p.s.lines, ln) }

func (p *parser) step() {
	s := p.s
	idx := p.i
	p.i++
	raw := s.src[idx].raw
	text := strings.TrimRightFunc(expandTabs(raw), unicode.IsSpace)
	trimmed := strings.TrimSpace(text)

	if m := directiveRE.FindStringSubmatchIndex(raw); m != nil {
		value := ""
		if m[4] >= 0 {
			value = raw[m[4]:m[5]]
		}
		p.directive(idx, strings.ToLower(raw[m[2]:m[3]]), value, m[4], m[5])
		return
	}
	if p.inTab {
		p.add(line{kind: verbatimLine, text: text})
		return
	}
	if trimmed == "" {
		p.add(line{kind: blankLine})
		return
	}
	if strings.HasPrefix(trimmed, "#") {
		return
	}

	if p.preamble {
		if m := metaRE.FindStringSubmatchIndex(raw); m != nil {
			p.setMeta(idx, strings.ToLower(raw[m[2]:m[3]]), raw[m[4]:m[5]], m[4], m[5])
			return
		}
		if s.title == "" && isLyric(raw) {
			if run := p.lyricRun(idx); run <= maxHeaderLines {
				s.title = trimmed
				for ; p.i < idx+run; p.i++ {
					s.header = append(s.header, strings.TrimSpace(s.src[p.i].raw))
				}
				return
			}
		}
		p.preamble = false
	}

	if label, ok := sectionLabel(trimmed); ok {
		p.add(line{kind: sectionLine, text: label})
		return
	}
	if label, from, toks, ok := labelledChords(raw); ok {
		s.src[idx].kind, s.src[idx].from = srcChords, from
		p.add(line{kind: sectionLine, text: label})
		p.add(line{kind: lyricLine, segs: rowSegs(toks, expandTabs(raw[from:]))})
		return
	}
	if toks, ok := chordLine(text); ok {
		s.src[idx].kind = srcChords
		if p.i < len(s.src) && isLyric(s.src[p.i].raw) {
			lyric := strings.TrimRightFunc(expandTabs(s.src[p.i].raw), unicode.IsSpace)
			p.i++
			p.add(line{kind: lyricLine, segs: pairSegs(toks, lyric)})
			return
		}
		p.add(line{kind: lyricLine, segs: rowSegs(toks, text)})
		return
	}
	if segs, ok := inlineSegs(text); ok {
		s.src[idx].kind = srcInline
		p.add(line{kind: lyricLine, segs: segs})
		return
	}
	p.add(line{kind: lyricLine, segs: []seg{{text: text}}})
}

// maxHeaderLines is the longest run of plain lines at the top of a file that
// is read as title, artist and notes; a longer run is taken for a verse.
const maxHeaderLines = 4

// lyricRun counts the consecutive plain-word lines starting at idx.
func (p *parser) lyricRun(idx int) int {
	n := 0
	for i := idx; i < len(p.s.src); i++ {
		raw := p.s.src[i].raw
		if !isLyric(raw) || metaRE.MatchString(raw) {
			break
		}
		n++
	}
	return n
}

func (p *parser) setMeta(idx int, name, value string, from, to int) {
	s := p.s
	switch name {
	case "title", "t":
		if s.title == "" {
			s.title = value
		}
	case "artist", "by", "subtitle", "st":
		if value != "" {
			s.header = append(s.header, value)
		}
	case "key":
		if s.keyText == "" {
			s.keyText = value
		}
		if value != "" {
			s.src[idx].kind, s.src[idx].from, s.src[idx].to = srcKey, from, to
		}
	case "capo":
		s.meta = append(s.meta, metaItem{"Capo", value})
	case "tempo", "bpm":
		s.meta = append(s.meta, metaItem{"Tempo", value})
	case "time":
		s.meta = append(s.meta, metaItem{"Time", value})
	}
}

func (p *parser) directive(idx int, name, value string, from, to int) {
	label := func(fallback string) string {
		if m := directiveLabelRE.FindStringSubmatch(value); m != nil {
			value = m[1]
		}
		if value == "" {
			return fallback
		}
		return value
	}
	switch name {
	case "title", "t", "artist", "subtitle", "st", "key", "capo", "tempo", "time":
		p.setMeta(idx, name, value, from, to)
	case "comment", "c", "comment_italic", "ci", "comment_box", "cb":
		p.preamble = false
		p.add(line{kind: commentLine, text: value})
	case "chorus", "soc", "start_of_chorus":
		p.section(label("Chorus"))
	case "sov", "start_of_verse":
		p.section(label("Verse"))
	case "sob", "start_of_bridge":
		p.section(label("Bridge"))
	case "sot", "start_of_tab":
		p.section(label("Tab"))
		p.inTab = true
	case "eot", "end_of_tab":
		p.inTab = false
	default:
		if kind, ok := strings.CutPrefix(name, "start_of_"); ok && kind != "" {
			p.section(label(strings.ToUpper(kind[:1]) + kind[1:]))
		}
	}
}

func (p *parser) section(label string) {
	p.preamble = false
	p.add(line{kind: sectionLine, text: label})
}
