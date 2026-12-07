package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// gigSong is one song in the running order.
type gigSong struct {
	title   string
	key     string // for the night; empty when neither the setlist nor the song says
	seconds int
	timed   bool // seconds is known

	song  *song
	file  string // the song file, as the setlist names it
	asked string // the key on the setlist's line, if it has one
	line  int    // the line of the setlist the song is on

	after []aside // what the setlist has between this song and the next
}

// aside is something a setlist has between its songs: a note, or a break
// that the set carries on after.
type aside struct {
	text    string // the note, or the break's name
	isBreak bool
	pause   int // how many seconds the break lasts
}

type gigSet struct {
	name   string  // empty for songs listed before any set heading
	before []aside // what the setlist has before the set's first song
	songs  []gigSong

	// target is how many seconds the set is meant to run, when the setlist
	// says: targeted reports whether it does.
	target   int
	targeted bool

	// isBreak marks a break between sets, which has no songs: pause is how
	// many seconds it lasts. A break with songs of the same set on both
	// sides of it is not one of these but an aside in the set.
	isBreak bool
	pause   int
}

// songGap is the time allowed between one song and the next, in seconds,
// when a set is measured against the time it is meant to run and when the
// clock is worked out.
const songGap = 30

// setlist is a gig: its songs in playing order, divided into sets.
type setlist struct {
	title string
	notes []string // date, venue and the like, from before the first set
	sets  []gigSet

	// start is when the first song starts and finish is when the gig has
	// to be done by, where the setlist says.
	start, finish       clockTime
	hasStart, hasFinish bool
}

var (
	lengthRE     = regexp.MustCompile(`^(\d{1,3}):([0-5]\d)(?::([0-5]\d))?$`)
	wordRE       = regexp.MustCompile(`\S+`)
	setHeadingRE = regexp.MustCompile(`(?i)^(?:set\s+\S+|(?:first|second|third|fourth|1st|2nd|3rd|4th|last)\s+set|encores?)(?:\s*\([^()]*\))?$`)

	// targetRE splits the time a set is meant to run off the end of its
	// heading: "Set 1 45:00", "Set 1 - 45 min", "Set 1 (45 minutes):".
	targetRE = regexp.MustCompile(`(?i)^(.*?)[\s,(–-]*\b(\d{1,3}:[0-5]\d(?::[0-5]\d)?|\d{1,3}\s*(?:minutes?|mins?|m))\s*\)?\s*:?$`)

	// strayHeadingRE matches a line that starts like a numbered set's
	// heading but goes on to something else.
	strayHeadingRE = regexp.MustCompile(`(?i)^(set\s+\d+)\b[\s,:(–-]*(.*)$`)

	// fileNameRE matches a name with an ending such as ".txt". A line of a
	// setlist that names no song is the gig's name or a note, unless it
	// looks like this: then it is a song file typed wrong.
	fileNameRE = regexp.MustCompile(`\.[A-Za-z][A-Za-z0-9]{0,7}$`)

	// bracketNoteRE matches a note written in round brackets, which is how
	// to write one that would otherwise be read as something else.
	bracketNoteRE = regexp.MustCompile(`^\(\s*([^()]*?)\s*\)$`)
)

// parseLength reads how long a song runs: minutes and seconds as in "3:40",
// or hours as well as in "1:02:30".
func parseLength(s string) (seconds int, ok bool) {
	m := lengthRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false
	}
	first, _ := strconv.Atoi(m[1])
	second, _ := strconv.Atoi(m[2])
	if m[3] == "" {
		return first*60 + second, true
	}
	third, _ := strconv.Atoi(m[3])
	return first*3600 + second*60 + third, true
}

func formatLength(seconds int) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

// setHeading recognises the line that opens a set: "Set 1", "Second set",
// "Encore", or anything at all in square brackets or ending in a colon.
func setHeading(s string) (string, bool) {
	if m := bracketLineRE.FindStringSubmatch(s); m != nil {
		return strings.TrimSpace(m[1]), true
	}
	if name, ok := strings.CutSuffix(s, ":"); ok && strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name), true
	}
	return s, setHeadingRE.MatchString(s)
}

// setTarget recognises a set's heading that ends with the time the set is
// meant to run, as in "Set 1 45:00" or "[Acoustic] 30 min". Only a heading
// in one of the set forms or in square brackets takes a time this way: a
// name with a colon would turn "Doors: 7:30" into a set.
func setTarget(s string) (name string, seconds int, ok bool) {
	m := targetRE.FindStringSubmatch(s)
	if m == nil {
		return "", 0, false
	}
	name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), ":"))
	if b := bracketLineRE.FindStringSubmatch(name); b != nil {
		name = strings.TrimSpace(b[1])
	} else if !setHeadingRE.MatchString(name) {
		return "", 0, false
	}
	seconds, ok = parseDuration(m[2])
	return name, seconds, ok
}

// songEntry is a line of the setlist read as a song: the name of its file,
// then the key and the length if the line gives them.
type songEntry struct {
	file    string
	key     string
	seconds int
	timed   bool
}

// readings lists the ways a line can be read as a song, starting with the
// whole line as the file's name. A file name may have spaces in it and may
// end in a word that could be a key ("Blues in A"), so the words at the end
// can't be taken for a key and a length until it is known which files exist.
func readings(ln string) []songEntry {
	cur := songEntry{file: ln}
	out := []songEntry{cur}
	words := wordRE.FindAllStringIndex(ln, -1)
	for n := len(words) - 1; n > 0; n-- {
		word := ln[words[n][0]:words[n][1]]
		if sec, ok := parseLength(word); ok && !cur.timed {
			cur.seconds, cur.timed = sec, true
		} else if _, _, ok := parseKey(word); ok && cur.key == "" && !strings.Contains(word, "(") {
			cur.key = word
		} else {
			break
		}
		cur.file = ln[:words[n-1][1]]
		out = append(out, cur)
	}
	return out
}

type setlistReader struct {
	dir      string // where the setlist is; song files are named from here
	list     setlist
	problems []string // lines to put right before there can be a running order
	notices  []string

	// shelf is the songs in dir that can be named by title, read from the
	// folder the first time a line names no file.
	shelf   []shelfSong
	shelved bool

	finishLine int // the line that says when the gig has to be done by
}

// shelfSong is a file in the setlist's folder that starts with a title.
type shelfSong struct {
	file  string
	title string
	plain string // the title as plainName gives it

	// chords reports whether the file has chords in it. One without may be
	// a song with words only, but may as well be another setlist kept in
	// the folder or a page of notes, which also start with a line that
	// reads as a title. So it can't be named by its title: that would let
	// the gig's own name pass for a song.
	chords bool
}

// maxSongFile is the largest file looked into for a song's title. A folder
// can hold recordings and scans beside its song files.
const maxSongFile = 1 << 20

// accents lists, after each plain letter or pair of letters, the lower-case
// letters that are typed as it when the accent is left off.
const accents = "a àáâãäåāăą|ae æ|c çćĉċč|d ďđð|e èéêëēĕėęě|g ĝğġģ|h ĥħ|i ìíîïĩīĭįı|j ĵ|k ķ|l ĺļľŀł|" +
	"n ñńņňŉ|o òóôõöøōŏő|oe œ|r ŕŗř|s śŝşšș|ss ß|t ţťŧț|th þ|u ùúûüũūŭůűų|w ŵ|y ýÿŷ|z źżž"

// unaccented gives the plain letters for an accented one.
var unaccented = func() map[rune]string {
	m := map[rune]string{}
	for _, group := range strings.Split(accents, "|") {
		plain, letters, _ := strings.Cut(group, " ")
		for _, r := range letters {
			m[r] = plain
		}
	}
	return m
}()

// plainName reduces a title to what has to agree for it to name a song:
// its letters and digits, whatever their case or accents, and sharps.
// "Don't Stop", "dont stop" and "DON'T  STOP" are all one name, and so are
// "Café Window" and "cafe window".
func plainName(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '#':
			if gap && b.Len() > 0 {
				b.WriteByte(' ')
			}
			gap = false
			if plain, ok := unaccented[r]; ok {
				b.WriteString(plain)
			} else {
				b.WriteRune(r)
			}
		case unicode.IsSpace(r):
			gap = true
		}
	}
	return b.String()
}

// songs lists the files in the setlist's folder that have a title.
func (r *setlistReader) songs() []shelfSong {
	if r.shelved {
		return r.shelf
	}
	r.shelved = true
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		name := entry.Name()
		info, err := os.Stat(filepath.Join(r.dir, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxSongFile || strings.HasPrefix(name, ".") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.dir, name))
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		if s := parseSong(data); plainName(s.title) != "" {
			r.shelf = append(r.shelf, shelfSong{name, s.title, plainName(s.title), len(s.chords()) > 0})
		}
	}
	return r.shelf
}

// titled lists the files whose title is the given name: those with chords,
// which are songs, and those without.
func (r *setlistReader) titled(name string) (songs, others []string) {
	if plain := plainName(name); plain != "" {
		for _, s := range r.songs() {
			switch {
			case s.plain != plain:
			case s.chords:
				songs = append(songs, s.file)
			default:
				others = append(others, s.file)
			}
		}
	}
	return songs, others
}

// find works out which song a line names, given the ways it can be read:
// the longest name that is a song file or, failing that, the title of one.
// trouble says why a title that is there can't be gone by. first is set for
// the first line of the setlist, where the gig's name goes: a file without
// chords that has the same title is then taken for an older setlist of the
// same name and left alone.
func (r *setlistReader) find(ways []songEntry, first bool) (e songEntry, found bool, trouble string) {
	for _, e := range ways {
		if r.isFile(e.file) {
			return e, true, ""
		}
	}
	for _, e := range ways {
		songs, others := r.titled(e.file)
		switch {
		case len(songs) == 1:
			e.file = songs[0]
			return e, true, ""
		case len(songs) > 1:
			return e, false, fmt.Sprintf("%q is the title of %d song files here: %s. Name the one you mean by its file", e.file, len(songs), strings.Join(songs, ", "))
		case len(others) > 0 && !first:
			return e, false, fmt.Sprintf("%q is the title of %s, but with no chords in that file there is no telling it is a song. Name it by its file; if the line is a note, put it in round brackets", e.file, others[0])
		}
	}
	return songEntry{}, false, ""
}

// near finds the song whose title or file name a mistyped name was most
// likely meant for: the closest one within a few slips of the keyboard, the
// longer the name the more of them. It returns that song's name as it should
// have been typed, or nothing.
func (r *setlistReader) near(name string, first bool) string {
	typed := []rune(plainName(name))
	best, bestSlips := "", 0
	for _, s := range r.songs() {
		if first && !s.chords {
			continue
		}
		base := strings.TrimSuffix(s.file, filepath.Ext(s.file))
		for _, known := range []struct{ name, plain string }{{s.title, s.plain}, {s.file, plainName(s.file)}, {s.file, plainName(base)}} {
			want := []rune(known.plain)
			slips := editDistance(typed, want)
			if slips <= min(len(want)/5, 3) && (best == "" || slips < bestSlips) {
				best, bestSlips = known.name, slips
			}
		}
	}
	return best
}

// editDistance counts the letters to add, drop or change to turn a into b.
func editDistance(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diag := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := diag
			if a[i-1] != b[j-1] {
				cost = min(diag, row[j], row[j-1]) + 1
			}
			diag, row[j] = row[j], cost
		}
	}
	return row[len(b)]
}

func (r *setlistReader) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(r.dir, name)
}

func (r *setlistReader) isFile(name string) bool {
	info, err := os.Stat(r.path(name))
	return err == nil && !info.IsDir()
}

// readSetlist reads a setlist and the song files it names, which are looked
// for in dir.
func readSetlist(data []byte, dir string) *setlistReader {
	r := &setlistReader{dir: dir}
	started := false // past the first line that says anything
	for i, raw := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		first := !started
		if m := bracketNoteRE.FindStringSubmatch(ln); m != nil && m[1] != "" {
			started = true
			r.note(m[1])
			continue
		}

		ways := readings(ln)
		entry, found, trouble := r.find(ways, first)
		if !found && trouble == "" && r.timing(i+1, ln) {
			continue
		}
		started = true
		if name, seconds, ok := setTarget(ln); ok && !found && trouble == "" {
			r.open(gigSet{name: name, target: seconds, targeted: true})
			continue
		}
		if name, ok := setHeading(ln); ok && !r.isFile(ln) {
			r.open(gigSet{name: name})
			continue
		}
		if found {
			r.song(i+1, entry)
		} else if trouble != "" {
			r.problem(i+1, "%s", trouble)
		} else if m := strayHeadingRE.FindStringSubmatch(ln); m != nil {
			// Left as a note, this would run the set's songs on into the
			// set before.
			r.problem(i+1, "can't tell what %q is after %s. The time a set is meant to run goes after its name, as in \"%s 45:00\" or \"%s 45 min\"; a note that starts like a set's heading goes in round brackets", m[2], m[1], m[1], m[1])
		} else if wrong := r.wrongSong(ways, first); wrong != "" {
			r.problem(i+1, "%s", wrong)
		} else if first {
			r.list.title = ln
		} else {
			r.note(ln)
		}
	}
	r.close()
	return r
}

// note adds a note where the setlist has it: after the song before it, at
// the head of a set that has no songs yet, or among the notes about the gig
// when no set has begun.
func (r *setlistReader) note(text string) {
	if len(r.list.sets) == 0 {
		r.list.notes = append(r.list.notes, text)
		return
	}
	r.aside(aside{text: text})
}

// aside puts a note or a break where the setlist has it in the last set.
func (r *setlistReader) aside(a aside) {
	set := &r.list.sets[len(r.list.sets)-1]
	if len(set.songs) == 0 {
		set.before = append(set.before, a)
		return
	}
	last := &set.songs[len(set.songs)-1]
	last.after = append(last.after, a)
}

// pause adds a break. Inside a set it is an aside the set carries on after;
// whether it is inside one is not known until the next line, so close moves
// it out if the set turns out to have ended there.
func (r *setlistReader) pause(name string, seconds int) {
	if n := len(r.list.sets); n == 0 || r.list.sets[n-1].isBreak {
		r.list.sets = append(r.list.sets, gigSet{name: name, isBreak: true, pause: seconds})
		return
	}
	r.aside(aside{text: name, isBreak: true, pause: seconds})
}

// close ends the last set. A break after its last song was not inside the
// set after all: it becomes a break between sets, and takes the notes that
// follow it along.
func (r *setlistReader) close() {
	n := len(r.list.sets)
	if n == 0 || len(r.list.sets[n-1].songs) == 0 {
		return
	}
	last := &r.list.sets[n-1].songs[len(r.list.sets[n-1].songs)-1]
	at := slices.IndexFunc(last.after, func(a aside) bool { return a.isBreak })
	if at < 0 {
		return
	}
	moved := last.after[at:]
	last.after = last.after[:at:at]
	for _, a := range moved {
		if a.isBreak {
			r.list.sets = append(r.list.sets, gigSet{name: a.text, isBreak: true, pause: a.pause})
		} else {
			r.aside(a)
		}
	}
}

// open starts a new set, ending the one before.
func (r *setlistReader) open(set gigSet) {
	r.close()
	r.list.sets = append(r.list.sets, set)
}

func (r *setlistReader) problem(line int, format string, a ...any) {
	r.problems = append(r.problems, fmt.Sprintf("line %d: ", line)+fmt.Sprintf(format, a...))
}

func (r *setlistReader) notice(line int, format string, a ...any) {
	r.notices = append(r.notices, fmt.Sprintf("line %d: ", line)+fmt.Sprintf(format, a...))
}

// wrongSong tells a song's line that has gone wrong from a note. A line that
// names no song is a note, except in three cases: it starts with the name
// of a song, so the trouble is what comes after; it is a slip or two away
// from the name of a song; or it reads like the name of a file. Passing
// those off as notes would drop a song from the night without a word. For
// them wrongSong says what is wrong; for a note it returns nothing.
func (r *setlistReader) wrongSong(ways []songEntry, first bool) string {
	// The reading that takes the most off the end leaves the name as it
	// was meant.
	name := ways[len(ways)-1].file
	words := wordRE.FindAllStringIndex(name, -1)
	for n := len(words) - 2; n >= 0; n-- {
		start := name[:words[n][1]]
		if songs, _ := r.titled(start); r.isFile(start) || len(songs) > 0 {
			return fmt.Sprintf("can't tell what %q is after %s. A song's line is the song, then the key, then the length, as in \"%s Eb 3:40\"; a note that starts with a song's name goes in round brackets",
				strings.TrimSpace(name[words[n][1]:]), start, start)
		}
	}
	for _, e := range ways {
		if nearest := r.near(e.file, first); nearest != "" {
			return fmt.Sprintf("there is no song called %q; the nearest is %s. If the line is a note, put it in round brackets", e.file, nearest)
		}
	}
	if fileNameRE.MatchString(name) {
		return "there is no song file at " + r.path(name) + ". If the line is a note, put it in round brackets"
	}
	return ""
}

// song reads the file a line of the setlist names and adds the song to the
// set that is open.
func (r *setlistReader) song(line int, e songEntry) {
	data, err := os.ReadFile(r.path(e.file))
	if err != nil {
		r.problem(line, "%v", err)
		return
	}
	s := parseSong(data)
	g := gigSong{title: s.title, seconds: e.seconds, timed: e.timed, song: s, file: e.file, asked: e.key, line: line}
	if g.title == "" {
		base := filepath.Base(e.file)
		g.title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	key, note, err := nightKey(s, g.title, e.key)
	if err != nil {
		r.problem(line, "%v", err)
		return
	}
	if note != "" {
		r.notice(line, "%s", note)
	}
	g.key = key
	if !g.timed && s.lengthText != "" {
		if g.seconds, g.timed = parseLength(s.lengthText); !g.timed {
			r.notice(line, "can't read the length %q that %s gives, so the song isn't counted in the time; write it like 3:40", s.lengthText, e.file)
		}
	}
	if n := len(r.list.sets); n == 0 || r.list.sets[n-1].isBreak {
		r.list.sets = append(r.list.sets, gigSet{})
	}
	last := &r.list.sets[len(r.list.sets)-1]
	last.songs = append(last.songs, g)
}

// nightKey gives the key a song is played in on the night. A key named in
// the setlist is read the way -key reads it, so a bare "C" for a song in a
// minor key means C minor; with none named, the song stays in the key its
// file says it is in. note is a caveat for the user, if there is one.
func nightKey(s *song, title, asked string) (name, note string, err error) {
	from, source := s.writtenKey()
	if asked == "" {
		if source == stated {
			return from.String(), "", nil
		}
		return s.keyText, "", nil
	}
	target, modeGiven, _ := parseKey(asked)
	if source != unknown && target.minor != from.minor {
		switch {
		case modeGiven && source == stated:
			same := key{target.tonic, from.minor}.usual()
			return "", "", fmt.Errorf("%s is in %s, but %s is a %s key; write %s to keep it %s",
				title, from.describe(), target, modeName(target.minor), same, modeName(same.minor))
		case modeGiven:
			// G and E minor share their chords, so that is the likeliest
			// way for the guess to have gone wrong.
			relative := keyAt(from.tonic.pitch()+9, true)
			if from.minor {
				relative = keyAt(from.tonic.pitch()+3, false)
			}
			return "", "", fmt.Errorf("%s is a %s key, but going by its chords %s is in %s. If that's wrong, say what key the song file is written in with a line such as \"Key: %s\" near its top",
				target, modeName(target.minor), title, from.describe(), relative)
		}
		target.minor = from.minor
		if source == guessed {
			note = fmt.Sprintf("%s is shown as %s, because going by its chords %s is in a %s key. If that's wrong, say what key the song file is written in with a \"Key:\" line near its top",
				asked, target.usual(), title, modeName(from.minor))
		}
	}
	return target.usual().String(), note, nil
}

// total adds up a set: the time its songs take, and how many of them have no
// length to count.
func (g gigSet) total() (seconds, untimed int) {
	for _, s := range g.songs {
		if s.timed {
			seconds += s.seconds
		} else {
			untimed++
		}
	}
	return seconds, untimed
}

// heading is the line over a set: its name and how long it runs. A song with
// no length can't be counted, so the heading says how many were left out
// rather than give a time that looks complete.
//
// Where the setlist says how long the set is meant to run, the heading also
// gives the time with the gaps between songs allowed for, and how far over
// or under that is. With a song left out there is no saying, so the heading
// only repeats what the set is meant to run.
func (g gigSet) heading() string {
	if g.isBreak {
		return g.name + " - " + formatLength(g.pause)
	}
	// Between one song and the next goes the usual gap, or the breaks the
	// setlist has there in its place.
	gaps, breaks := 0, 0
	for _, s := range g.songs[:max(len(g.songs)-1, 0)] {
		rest := 0
		for _, a := range s.after {
			rest += a.pause
		}
		if rest == 0 {
			gaps += songGap
		}
		breaks += rest
	}
	name := g.name
	if name == "" {
		name = "Set"
	}
	seconds, untimed := g.total()
	count := func(n int) string {
		if n == 1 {
			return "1 song"
		}
		return strconv.Itoa(n) + " songs"
	}
	text := name + " - "
	switch {
	case len(g.songs) == 0:
		text += "no songs"
	case untimed == 0:
		text += formatLength(seconds)
		if !g.targeted {
			return text
		}
		seconds += gaps + breaks
		switch {
		case gaps > 0 && breaks > 0:
			text += ", " + formatLength(seconds) + " with gaps and breaks"
		case breaks > 0:
			text += ", " + formatLength(seconds) + " with breaks"
		case gaps > 0:
			text += ", " + formatLength(seconds) + " with gaps"
		}
		switch target := formatLength(g.target); {
		case seconds > g.target:
			return text + ": " + formatLength(seconds-g.target) + " over " + target
		case seconds < g.target:
			return text + ": " + formatLength(g.target-seconds) + " under " + target
		default:
			return text + ": right on " + target
		}
	case untimed == len(g.songs):
		text += count(untimed) + " with no length"
	default:
		text += formatLength(seconds) + " and " + count(untimed) + " with no length"
	}
	if g.targeted {
		text += " (meant to run " + formatLength(g.target) + ")"
	}
	return text
}

// unknownMark stands in the running order for a key or a length that nothing
// gives.
const unknownMark = "?"

// orderRow is a line of the running order under a set's heading.
type orderRow struct {
	clock string // the time on the clock, when the setlist gives a start

	// A song has all of these, and a break in a set its name and length.
	num, title, key, length string

	// aside is what the line says in place of them: a note, shown faint,
	// or the word that closes a set.
	aside string
	faint bool
}

// renderSetlist draws the running order: each set under its name and time,
// its songs numbered, with the key and the length of each in columns that
// line up down the whole gig. The setlist's notes stand where it has them,
// without a number, under the titles, and so does a break inside a set,
// with its length under the songs'.
//
// When the setlist says when the gig starts, a column in front gives the
// time on the clock at which each song and each break in a set starts, and
// each set closes with the time it ends. Half a minute is allowed between
// one song and the next, across the join of two sets as well as within a
// set; a break takes its own time and nothing more. A song with no length
// leaves the clock unknown from there on. When the setlist also says when
// the gig has to be done by, a last line says how that turns out.
func renderSetlist(l setlist, st style) string {
	pad := func(s string, width int) string {
		return strings.Repeat(" ", max(width-utf8.RuneCountInString(s), 0))
	}

	// now is how many seconds into the gig the walk through it has got,
	// for as long as that is known; fresh means no song has been played
	// since the start or a break, so the next needs no gap before it.
	now, known, fresh := 0, true, true
	done, untimed := -1, 0
	clock := func() string {
		switch {
		case !l.hasStart:
			return ""
		case !known:
			return unknownMark
		}
		return l.start.after(now)
	}
	row := func(a aside) orderRow {
		if !a.isBreak {
			return orderRow{aside: a.text, faint: true}
		}
		r := orderRow{clock: clock(), title: a.text, length: formatLength(a.pause)}
		now, fresh = now+a.pause, true
		return r
	}
	rows := make([][]orderRow, len(l.sets))
	for i, set := range l.sets {
		if set.isBreak {
			now, fresh = now+set.pause, true
		}
		for _, a := range set.before {
			rows[i] = append(rows[i], row(a))
		}
		for j, s := range set.songs {
			if !fresh {
				now += songGap
			}
			fresh = false
			r := orderRow{clock: clock(), num: strconv.Itoa(j + 1), title: s.title, key: s.key, length: unknownMark}
			if r.key == "" {
				r.key = unknownMark
			}
			if s.timed {
				r.length = formatLength(s.seconds)
				now += s.seconds
			} else {
				known = false
				untimed++
			}
			done = -1
			if known {
				done = now
			}
			rows[i] = append(rows[i], r)
			for _, a := range s.after {
				rows[i] = append(rows[i], row(a))
			}
		}
		if l.hasStart && len(set.songs) > 0 {
			rows[i] = append(rows[i], orderRow{clock: clock(), aside: "ends"})
		}
	}

	var clockW, numW, titleW, keyW, lengthW int
	for _, set := range rows {
		for _, r := range set {
			clockW = max(clockW, len(r.clock))
			numW = max(numW, len(r.num))
			titleW = max(titleW, utf8.RuneCountInString(r.title))
			keyW = max(keyW, utf8.RuneCountInString(r.key))
			lengthW = max(lengthW, len(r.length))
		}
	}

	var b strings.Builder
	if l.title != "" {
		b.WriteString(st.title(l.title) + "\n")
	}
	for _, n := range l.notes {
		b.WriteString(n + "\n")
	}
	for i, set := range l.sets {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(st.section(set.heading()) + "\n")
		for _, r := range rows[i] {
			b.WriteString("  ")
			if l.hasStart {
				b.WriteString(pad(r.clock, clockW) + r.clock + "  ")
			}
			b.WriteString(pad(r.num, numW) + r.num + "  ")
			switch {
			case r.faint:
				b.WriteString(st.faint(r.aside))
			case r.aside != "":
				b.WriteString(r.aside)
			default:
				b.WriteString(r.title + pad(r.title, titleW) + "  " + st.chord(r.key) + pad(r.key, keyW) +
					"  " + pad(r.length, lengthW) + r.length)
			}
			b.WriteByte('\n')
		}
	}
	if l.hasStart && l.hasFinish {
		limit := l.start.until(l.finish)
		by := l.start.after(limit)
		var text string
		switch {
		case done < 0 && untimed == 1:
			text = "No telling whether the night is done by " + by + ": 1 song has no length"
		case done < 0:
			text = "No telling whether the night is done by " + by + ": " + strconv.Itoa(untimed) + " songs have no length"
		case done > limit:
			text = "Done at " + l.start.after(done) + ", " + formatLength(done-limit) + " after " + by
		case done < limit:
			text = "Done at " + l.start.after(done) + ", " + formatLength(limit-done) + " before " + by
		default:
			text = "Done at " + by + ", right on time"
		}
		b.WriteString("\n" + st.section(text) + "\n")
	}
	return b.String()
}

// plan works out how the song's chart is shown on the night: moved to the
// key the setlist gives it, or as it is written when the setlist gives none.
func (g gigSong) plan() (plan, error) {
	if _, source := g.song.writtenKey(); source == unknown && g.asked != "" {
		// Words alone have nothing to move, but the singer still needs to
		// know the key.
		return plan{keyLine: "Key: " + g.key}, nil
	}
	return makePlan(g.song, options{key: g.asked})
}

// gigPart is one thing the charts for the night show in its own place: the
// chart of a song with the setlist's notes around it, or a break.
type gigPart struct {
	place string // where in the night it comes: "Set 1, song 2 of 11" or "Break - 20:00"
	next  string // what to call it while it is still to come: "Amazing Grace"
	key   string // the key it is played in, if it is a song and has one
	opens string // the name of the set it is the first song of, if it is one
	pause int    // how many seconds it lasts, if it is a break
	set   int    // which of the setlist's sets it is, or is in, counting breaks
	song  bool
	rows  []row
}

// gigCharts draws the chart of every song in playing order: head is the
// gig's name and notes, and parts are the charts and the breaks between
// them. A note in the setlist is drawn in round brackets, as a comment in a
// song is, after the chart of the song it follows; notes before the first
// song of a set go over that song's chart, so they read as part of the set.
// With stage set the charts are drawn for playing from, as stageRows draws
// them, and the setlist's notes and breaks are picked out as the boldest
// thing on the screen rather than drawn faint: one of them may be a change
// of capo, read from across the stage. problems lists the songs whose charts
// can't be drawn; notices are caveats about the ones that can.
func gigCharts(l setlist, st style, width int, stage bool) (head []row, parts []gigPart, problems, notices []string) {
	said := map[string]bool{}
	notice := func(text string) {
		// A song played twice has the same said about it once.
		if !said[text] {
			said[text] = true
			notices = append(notices, text)
		}
	}
	dress := st.faint
	if stage {
		dress = st.loud
	}
	asides := func(r *renderer, asides []aside) {
		for _, a := range asides {
			if a.isBreak {
				r.text("("+a.text+" - "+formatLength(a.pause)+")", dress)
			} else {
				r.text("("+a.text+")", dress)
			}
		}
	}

	r := &renderer{st: st, width: width, blank: true}
	r.text(l.title, st.title)
	for _, n := range l.notes {
		r.text(n, func(s string) string { return s })
	}
	head = r.rows
	for at, set := range l.sets {
		if set.isBreak || len(set.songs) == 0 && len(set.before) > 0 {
			name := set.name
			if set.isBreak {
				name = set.heading()
			}
			r := &renderer{st: st, width: width, blank: true}
			asides(r, set.before)
			parts = append(parts, gigPart{place: name, next: name, pause: set.pause, set: at, rows: r.rows})
		}
		for i, g := range set.songs {
			p, err := g.plan()
			if err != nil {
				problems = append(problems, fmt.Sprintf("line %d: %s: %v", g.line, g.file, err))
				continue
			}
			if from, source := g.song.writtenKey(); source == guessed && g.asked != "" {
				notice(fmt.Sprintf("segue: %s doesn't say what key the song is in; going by its chords, it's %s. If that's wrong, name the key in a \"Key:\" line near the top of the file.\n", g.file, from))
			}
			if text := unreadReport(g.song, g.file); text != "" {
				notice(text)
			}
			part := gigPart{song: true, next: g.title, key: g.key, set: at}
			if set.name != "" {
				part.place = fmt.Sprintf("%s, song %d of %d", set.name, i+1, len(set.songs))
				if i == 0 {
					part.opens = set.name
				}
			} else {
				part.place = fmt.Sprintf("Song %d of %d", i+1, len(set.songs))
			}
			r := &renderer{st: st, width: width, blank: true}
			if i == 0 && len(set.before) > 0 {
				asides(r, set.before)
				r.gap()
			}
			if stage {
				r.add(stageRows(g.song, g.key, p.keys, st, width))
			} else {
				r.add(chartRows(g.song, p.keyLine, p.keys, st, width))
			}
			if len(g.after) > 0 {
				r.gap()
				asides(r, g.after)
			}
			part.rows = r.rows
			parts = append(parts, part)
		}
	}
	return head, parts, problems, notices
}

// findSet picks out the set that is asked for by name: the set called
// that, capitals, punctuation and spacing aside; or, for a number alone,
// the set called "Set" and that number and, failing one, the set that many
// from the first. A break is not a set, and neither is a set with nothing
// in it. at is the set's place among l.sets; names lists the sets there
// are to ask for.
func (l setlist) findSet(asked string) (at int, names []string, found bool) {
	var sets []int
	for i, set := range l.sets {
		if !set.isBreak && (len(set.songs) > 0 || len(set.before) > 0) {
			sets = append(sets, i)
			names = append(names, set.name)
		}
	}
	number, err := strconv.Atoi(strings.TrimSpace(asked))
	for _, want := range []string{plainName(asked), plainName("set " + asked)} {
		for _, i := range sets {
			if name := plainName(l.sets[i].name); name != "" && name == want {
				return i, names, true
			}
		}
		if err != nil {
			break
		}
	}
	if err == nil && number >= 1 && number <= len(sets) {
		return sets[number-1], names, true
	}
	return 0, names, false
}

// renderCharts prints the charts for the night one after another, each
// under a line saying where in the night it comes, with the gig's name and
// notes at the top.
func renderCharts(l setlist, st style, width int) (out string, problems, notices []string) {
	head, parts, problems, notices := gigCharts(l, st, width, false)
	r := &renderer{st: st, width: width, blank: true}
	r.add(head)
	for _, p := range parts {
		r.gap()
		r.text("-- "+p.place+" --", st.faint)
		r.gap()
		r.add(p.rows)
	}
	return rowsText(r.rows), problems, notices
}

// showSetlist prints the running order for the setlist named by -setlist,
// which is read from standard input when the name is "-". With -charts it
// prints the charts of the songs instead, and with -play it shows them full
// screen, a screenful at a time.
func showSetlist(opts options, stdin io.Reader, stdout, stderr io.Writer, scr screen) int {
	var data []byte
	var err error
	path, st := opts.setlist, style{on: scr.styled}
	name, dir := path, filepath.Dir(path)
	if path == "-" {
		name, dir = "the setlist", "."
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(stderr, "segue: there is no setlist at %s\n", path)
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "segue: %v\n", err)
		return 1
	}

	r := readSetlist(data, dir)
	if len(r.problems) > 0 {
		fmt.Fprintf(stderr, "segue: can't make a running order from %s:\n", name)
		for _, p := range r.problems {
			fmt.Fprintf(stderr, "  %s\n", p)
		}
		return 1
	}
	songs := 0
	for _, set := range r.list.sets {
		songs += len(set.songs)
	}
	if songs == 0 {
		fmt.Fprintf(stderr, "segue: there are no songs in %s. List each song's file on a line of its own, as in \"amazing-grace.txt Eb\".\n", name)
		return 1
	}
	set := -1
	if opts.set != "" {
		var names []string
		var found bool
		if set, names, found = r.list.findSet(opts.set); !found {
			for i, n := range names {
				if names[i] = strconv.Quote(n); n == "" {
					names[i] = "one with no name"
				}
			}
			fmt.Fprintf(stderr, "segue: there is no set called %q in %s. Its sets, in order: %s. A set can also be asked for by its number in that order, as in \"-set 2\".\n", opts.set, name, strings.Join(names, ", "))
			return 1
		}
	}
	var out string
	if opts.charts || opts.play {
		var problems, notices []string
		out, problems, notices = renderCharts(r.list, st, chartWidth(scr, opts))
		if len(problems) > 0 {
			fmt.Fprintf(stderr, "segue: can't make the charts for %s:\n", name)
			for _, p := range problems {
				fmt.Fprintf(stderr, "  %s\n", p)
			}
			return 1
		}
		for _, n := range notices {
			fmt.Fprint(stderr, n)
		}
		if opts.play {
			if err := playCharts(r.list, st, set, stdin, stdout); err != nil {
				fmt.Fprintf(stderr, "segue: %v\n", err)
				return 1
			}
			return 0
		}
	} else {
		for _, n := range r.notices {
			fmt.Fprintf(stderr, "segue: %s, %s\n", name, n)
		}
		if r.list.hasFinish && !r.list.hasStart {
			fmt.Fprintf(stderr, "segue: %s, line %d: no telling when the gig is done without when it starts; add a line such as \"On at 9:15\"\n", name, r.finishLine)
		}
		out = renderSetlist(r.list, st)
	}
	if _, err := io.WriteString(stdout, out); err != nil {
		fmt.Fprintf(stderr, "segue: %v\n", err)
		return 1
	}
	return 0
}
