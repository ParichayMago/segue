package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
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
}

type gigSet struct {
	name  string // empty for songs listed before any set heading
	songs []gigSong
}

// setlist is a gig: its songs in playing order, divided into sets.
type setlist struct {
	title string
	notes []string // date, venue and the like, from under the title
	sets  []gigSet
}

var (
	lengthRE     = regexp.MustCompile(`^(\d{1,3}):([0-5]\d)(?::([0-5]\d))?$`)
	wordRE       = regexp.MustCompile(`\S+`)
	setHeadingRE = regexp.MustCompile(`(?i)^(?:set\s+\S+|(?:first|second|third|fourth|1st|2nd|3rd|4th|last)\s+set|encores?)(?:\s*\([^()]*\))?$`)

	// fileNameRE matches a name with an ending such as ".txt". A line at the
	// top of a setlist that names no song is the gig's name or a note about
	// it, unless it looks like this: then it is a song file typed wrong.
	fileNameRE = regexp.MustCompile(`\.[A-Za-z][A-Za-z0-9]{0,7}$`)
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
	header := false  // among the notes straight under the title
	for i, raw := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			header = false
			continue
		}
		if strings.HasPrefix(ln, "#") {
			continue
		}
		if name, ok := setHeading(ln); ok && !r.isFile(ln) {
			r.list.sets = append(r.list.sets, gigSet{name: name})
			started, header = true, false
			continue
		}

		ways := readings(ln)
		found := -1
		for n, e := range ways {
			if r.isFile(e.file) {
				found = n
				break
			}
		}
		// The reading that takes the most off the end is the one to go by
		// when no file is found: it leaves the name as it was meant.
		meant := ways[len(ways)-1]
		switch {
		case found >= 0:
			r.song(i+1, ways[found])
			started, header = true, false
		case !started && !fileNameRE.MatchString(meant.file):
			r.list.title = ln
			started, header = true, true
		case header && !fileNameRE.MatchString(meant.file):
			r.list.notes = append(r.list.notes, ln)
		default:
			r.problem(i+1, "%s", r.missing(meant.file))
			started, header = true, false
		}
	}
	return r
}

func (r *setlistReader) problem(line int, format string, a ...any) {
	r.problems = append(r.problems, fmt.Sprintf("line %d: ", line)+fmt.Sprintf(format, a...))
}

func (r *setlistReader) notice(line int, format string, a ...any) {
	r.notices = append(r.notices, fmt.Sprintf("line %d: ", line)+fmt.Sprintf(format, a...))
}

// missing says what is wrong with a song line that names no file. Where the
// line starts with the name of one, the trouble is what comes after it.
func (r *setlistReader) missing(name string) string {
	words := wordRE.FindAllStringIndex(name, -1)
	for n := len(words) - 2; n >= 0; n-- {
		if file := name[:words[n][1]]; r.isFile(file) {
			return fmt.Sprintf("can't tell what %q is after %s; a song's line goes like \"%s Eb 3:40\", with its key and then its length, either of which can be left out",
				strings.TrimSpace(name[words[n][1]:]), file, file)
		}
	}
	return "there is no song file at " + r.path(name)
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
	if len(r.list.sets) == 0 {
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
func (g gigSet) heading() string {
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
	switch {
	case len(g.songs) == 0:
		return name + " - no songs"
	case untimed == 0:
		return name + " - " + formatLength(seconds)
	case untimed == len(g.songs):
		return name + " - " + count(untimed) + " with no length"
	}
	return name + " - " + formatLength(seconds) + " and " + count(untimed) + " with no length"
}

// unknownMark stands in the running order for a key or a length that nothing
// gives.
const unknownMark = "?"

// renderSetlist draws the running order: each set under its name and time,
// its songs numbered, with the key and the length of each in columns that
// line up down the whole gig.
func renderSetlist(l setlist, st style) string {
	pad := func(s string, width int) string {
		return strings.Repeat(" ", max(width-utf8.RuneCountInString(s), 0))
	}
	keyOf := func(s gigSong) string {
		if s.key == "" {
			return unknownMark
		}
		return s.key
	}
	lengthOf := func(s gigSong) string {
		if !s.timed {
			return unknownMark
		}
		return formatLength(s.seconds)
	}
	var numW, titleW, keyW, lengthW int
	for _, set := range l.sets {
		numW = max(numW, len(strconv.Itoa(len(set.songs))))
		for _, s := range set.songs {
			titleW = max(titleW, utf8.RuneCountInString(s.title))
			keyW = max(keyW, utf8.RuneCountInString(keyOf(s)))
			lengthW = max(lengthW, len(lengthOf(s)))
		}
	}

	var b strings.Builder
	if l.title != "" {
		b.WriteString(st.title(l.title) + "\n")
	}
	for _, n := range l.notes {
		b.WriteString(n + "\n")
	}
	for _, set := range l.sets {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(st.section(set.heading()) + "\n")
		for i, s := range set.songs {
			num, key, length := strconv.Itoa(i+1), keyOf(s), lengthOf(s)
			b.WriteString("  " + pad(num, numW) + num + "  " + s.title + pad(s.title, titleW) +
				"  " + st.chord(key) + pad(key, keyW) + "  " + pad(length, lengthW) + length + "\n")
		}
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

// renderCharts draws the chart of every song in playing order, each under a
// line saying where in the night it comes. problems lists the songs whose
// charts can't be drawn; notices are caveats about the ones that can.
func renderCharts(l setlist, st style, width int) (out string, problems, notices []string) {
	var b strings.Builder
	said := map[string]bool{}
	notice := func(text string) {
		// A song played twice has the same said about it once.
		if !said[text] {
			said[text] = true
			notices = append(notices, text)
		}
	}
	for _, set := range l.sets {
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
			place := fmt.Sprintf("Song %d of %d", i+1, len(set.songs))
			if set.name != "" {
				place = fmt.Sprintf("%s, song %d of %d", set.name, i+1, len(set.songs))
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(st.faint("-- "+place+" --") + "\n\n")
			b.WriteString(renderChart(g.song, p.keyLine, p.keys, st, width))
		}
	}
	return b.String(), problems, notices
}

// showSetlist prints the running order for the setlist named by -setlist,
// which is read from standard input when the name is "-". With -charts it
// prints the charts of the songs instead.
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
	var out string
	if opts.charts {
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
	} else {
		for _, n := range r.notices {
			fmt.Fprintf(stderr, "segue: %s, %s\n", name, n)
		}
		out = renderSetlist(r.list, st)
	}
	if _, err := io.WriteString(stdout, out); err != nil {
		fmt.Fprintf(stderr, "segue: %v\n", err)
		return 1
	}
	return 0
}
