package main

import (
	"strings"
	"unicode/utf8"
)

// rewrite returns the song file as it was written, with only the chords and
// the declared key changed. newKey maps a key named in the file to its
// replacement.
func rewrite(s *song, keys keyMap, newKey func(key) key) []byte {
	var out strings.Builder
	if s.bom {
		out.WriteString("\ufeff")
	}
	for _, ln := range s.src {
		text := ln.raw
		if t := keys.at(ln.part); !t.idle() {
			switch ln.kind {
			case srcInline:
				text = bracketRE.ReplaceAllStringFunc(ln.raw, func(b string) string {
					return "[" + t.write(parseMark(b[1:len(b)-1], true)) + "]"
				})
			case srcChords:
				text = ln.raw[:ln.from] + rewriteRow(ln.raw[ln.from:], t)
			case srcKey:
				if old, _, ok := parseKey(ln.raw[ln.from:ln.to]); ok {
					text = ln.raw[:ln.from] + newKey(old).String() + ln.raw[ln.to:]
				}
			}
		}
		out.WriteString(text)
		out.WriteString(ln.eol)
	}
	return []byte(out.String())
}

// rewriteRow transposes a row of chords, keeping each chord in its original
// column where the new names leave room, so it still lines up with the lyric
// below.
func rewriteRow(row string, t transposer) string {
	var b strings.Builder
	width, prevEnd := 0, 0
	for i, tk := range tokenize(expandTabs(row)) {
		switch {
		case width < tk.col:
			b.WriteString(strings.Repeat(" ", tk.col-width))
			width = tk.col
		case i > 0 && tk.col > prevEnd:
			b.WriteByte(' ')
			width++
		}
		name := t.write(tk.mark)
		b.WriteString(name)
		width += utf8.RuneCountInString(name)
		prevEnd = tk.col + utf8.RuneCountInString(tk.text)
	}
	return b.String()
}
