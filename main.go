package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"golang.org/x/term"
)

const usage = `segue shows a song file as a chord chart and moves it to other keys.

  segue SONG                     show the chart
  segue SONG -key Eb             show it in the key of E flat
  segue SONG -up 2               show it 2 semitones higher
  segue SONG -down 3             show it 3 semitones lower
  segue SONG -key Eb -save NEW   write the song file itself in the new key
  segue -setlist GIG             show the running order for a gig, with the
                                 key of each song and the time of each set
  segue -setlist GIG -charts     show the chart of every song in the gig,
                                 each in its key for the night
  segue -setlist GIG -play       play the gig from those charts: full screen,
                                 a screenful at a time, moved on by Page Down
  segue -setlist GIG -play -set 2
                                 the same, opening at the second set, as
                                 after a break

Options:
  -key KEY     the key to move the song to, such as G, Eb or F#m
  -up N        move the song up N semitones
  -down N      move the song down N semitones
  -from KEY    the key the song is written in, for when the file doesn't
               say and the guess made from its chords is wrong
  -save FILE   instead of showing the chart, save the song to FILE in the
               new key, laid out the way the original is; refuses if FILE
               is already there
  -replace     with -save, write over FILE if it is already there
  -width N     break long lines to fit a window N letters wide; left out,
               the width of the terminal window is used
  -setlist GIG show the running order for the setlist in the file GIG
  -charts      with -setlist, show the charts of its songs in playing order
               instead, each moved to the key the setlist gives it
  -play        with -setlist, show those charts full screen, one screenful
               at a time: Page Down moves on, Page Up goes back, n jumps to
               the next song, p to the one before, q leaves
  -set NAME    with -play, open at the first song of that set, as after a
               break: its name, such as "Set 2" or Encore, or its number
               among the sets, such as 2

A song file is plain text: lyrics with chords either in square brackets
inside the line ("A[G]mazing [C]grace") or on a line of their own above
the words. SONG can be - to read the song from standard input.

A setlist is plain text too: a line such as "Set 1" to open each set, and
under it a line for each song in playing order, giving its title or its
song file and the key for the night, as in "Amazing Grace Eb" or
"amazing-grace.txt Eb". The time of a set is added up from a "Length: 3:40"
line near the top of each song file. A time after a set's name, as in
"Set 1 45:00", is how long the set is meant to run; the running order then
says how far over or under it is, allowing half a minute between songs.
"On at 9:15" near the top puts the time each song starts and each set ends
in the running order, "Break 20 min" is a break, between two sets or in
the middle of one, and "Done by 11:30" has the running order say how long
before or after that the night ends.
Any other line is a note, such as "Jo swaps to mandolin", and is shown
where it stands, in the running order and between the charts.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, lookAt(os.Stdout)))
}

// screen describes where the chart is going.
type screen struct {
	styled bool // bold and underline will show, rather than print as codes
	width  int  // letters across the window; 0 when not a terminal
}

func lookAt(f *os.File) screen {
	fd := int(f.Fd())
	if !term.IsTerminal(fd) {
		return screen{}
	}
	var scr screen
	if w, _, err := term.GetSize(fd); err == nil {
		scr.width = w
	}
	scr.styled = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	if runtime.GOOS == "windows" {
		// The old Windows console prints the codes as text; Windows Terminal
		// and the Unix-style shells understand them.
		scr.styled = scr.styled && (os.Getenv("WT_SESSION") != "" || os.Getenv("TERM") != "")
	}
	return scr
}

// minWidth is the narrowest window lines are broken to fit. Below it there
// is no room for a chord and a word side by side.
const minWidth = 20

type options struct {
	key, from, save string
	replace         bool
	up, down, width int
	setlist         string
	charts, play    bool
	set             string
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, scr screen) int {
	fail := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, "segue: "+format+"\n", a...)
		return code
	}

	var opts options
	fs := flag.NewFlagSet("segue", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.key, "key", "", "")
	fs.StringVar(&opts.from, "from", "", "")
	fs.StringVar(&opts.save, "save", "", "")
	fs.BoolVar(&opts.replace, "replace", false, "")
	fs.IntVar(&opts.up, "up", 0, "")
	fs.IntVar(&opts.down, "down", 0, "")
	fs.IntVar(&opts.width, "width", 0, "")
	fs.StringVar(&opts.setlist, "setlist", "", "")
	fs.BoolVar(&opts.charts, "charts", false, "")
	fs.BoolVar(&opts.play, "play", false, "")
	fs.StringVar(&opts.set, "set", "", "")

	// The flag package stops at the first file name; keep going so options
	// can follow the song, as in "segue song.txt -key D".
	var files []string
	for rest := args; ; {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(stdout, usage)
				return 0
			}
			return fail(2, "%v\nRun \"segue -h\" for help.", err)
		}
		if rest = fs.Args(); len(rest) == 0 {
			break
		}
		files = append(files, rest[0])
		rest = rest[1:]
	}
	// With a setlist the songs and their keys come from the setlist, so the
	// options that pick a song's key or save it have nothing to act on.
	other := ""
	fs.Visit(func(f *flag.Flag) {
		if f.Name != "setlist" && f.Name != "charts" && f.Name != "play" && f.Name != "set" && f.Name != "width" && other == "" {
			other = f.Name
		}
	})
	switch {
	case opts.width < 0:
		return fail(2, "-width %d: the width has to be a number of letters, such as 60", opts.width)
	case opts.charts && opts.setlist == "":
		return fail(2, "-charts goes with -setlist GIG, and shows the chart of every song in the setlist")
	case opts.set != "" && !opts.play:
		return fail(2, "-set goes with -play, and opens the charts at that set, as in \"-setlist GIG -play -set 2\"")
	case opts.play && opts.setlist == "":
		return fail(2, "-play goes with -setlist GIG, and shows the chart of every song in the setlist full screen")
	case opts.setlist != "" && len(files) > 0:
		return fail(2, "-setlist goes without a song file (got %q); the songs are the ones the setlist names", files)
	case opts.setlist != "" && other != "":
		return fail(2, "-%s doesn't go with -setlist, which takes each song and its key from the setlist", other)
	case opts.play && opts.setlist == "-":
		return fail(2, "-play is moved on from the keyboard, so it can't also read the setlist from there; give the setlist's file")
	case opts.play && opts.width != 0:
		return fail(2, "-width doesn't go with -play, which fits the charts to the window it is shown in")
	case opts.setlist != "" && opts.width != 0 && !opts.charts:
		return fail(2, "-width goes with -charts; the running order is not broken to fit the window")
	case opts.setlist != "":
		return showSetlist(opts, stdin, stdout, stderr, scr)
	case len(files) == 0:
		fmt.Fprint(stderr, usage)
		return 2
	case len(files) > 1:
		return fail(2, "give one song file at a time (got %d: %q)", len(files), files)
	case opts.key != "" && (opts.up != 0 || opts.down != 0):
		return fail(2, "use either -key or -up/-down, not both")
	case opts.replace && opts.save == "":
		return fail(2, "-replace goes with -save FILE; there is nothing to replace without it")
	}
	// Checked before anything else is said, so that the refusal is not lost
	// among notes about the song.
	if opts.save != "" && !opts.replace {
		if _, err := os.Lstat(opts.save); err == nil {
			return fail(1, "%s", alreadyThere(opts.save))
		}
	}

	var data []byte
	var err error
	if files[0] == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(files[0])
	}
	if err != nil {
		return fail(1, "%v", err)
	}

	s := parseSong(data)
	p, err := makePlan(s, opts)
	if err != nil {
		return fail(1, "%v", err)
	}
	if p.notice != "" {
		fmt.Fprintf(stderr, "segue: %s\n", p.notice)
	}
	fmt.Fprint(stderr, unreadReport(s, ""))

	if opts.save != "" {
		if err := saveFile(opts.save, rewrite(s, p.keys, p.moved), opts.replace); err != nil {
			return fail(1, "%v", err)
		}
		fmt.Fprintf(stdout, "Saved %s%s\n", opts.save, p.summary)
		return 0
	}
	if _, err := io.WriteString(stdout, renderChart(s, p.keyLine, p.keys, style{on: scr.styled}, chartWidth(scr, opts))); err != nil {
		return fail(1, "%v", err)
	}
	return 0
}

// chartWidth gives the longest line a chart may have: what -width asks for
// or else what the window holds, and 0 when neither sets a limit.
func chartWidth(scr screen, opts options) int {
	width := scr.width
	if opts.width > 0 {
		width = opts.width
	}
	if width > 0 {
		// Stop one short of the edge: some terminals start a new line as
		// soon as the last column is filled.
		width = max(width, minWidth) - 1
	}
	return width
}

// unreadReport lists the brackets in a song that couldn't be read as chords,
// or is empty when there are none. file names the song where more than one
// is being shown.
func unreadReport(s *song, file string) string {
	if len(s.unread) == 0 {
		return ""
	}
	var b strings.Builder
	if file != "" {
		file = " in " + file
	}
	fmt.Fprintf(&b, "segue: couldn't read these as chords%s, so they are left as written:\n", file)
	for i, u := range s.unread {
		switch {
		case i > 0 && u.line == s.unread[i-1].line:
			fmt.Fprintf(&b, " %s", u.text)
		case i > 0:
			fmt.Fprintf(&b, "\n  line %d: %s", u.line, u.text)
		default:
			fmt.Fprintf(&b, "  line %d: %s", u.line, u.text)
		}
	}
	b.WriteByte('\n')
	return b.String()
}

func alreadyThere(path string) string {
	return path + " is already there, so nothing was saved. Add -replace to write over it."
}

// saveFile writes data to path. Unless replace is set it will not touch a
// file that already exists.
func saveFile(path string, data []byte, replace bool) error {
	if replace {
		return os.WriteFile(path, data, 0o644)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return errors.New(alreadyThere(path))
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// plan is what the options come to for one song: how far to move it, how to
// name the result, and what to tell the user.
type plan struct {
	t        transposer // for the song's main key
	keys     keyMap     // for each part of the song
	from, to key
	keyLine  string // key shown at the top of the chart
	summary  string // tail of the "Saved FILE" message
	notice   string // caveat for the user, if any
}

// moved gives the key that a key in the song ends up as: the main key
// becomes the one asked for, and any other moves the same distance and takes
// its usual name. F#/Gb major and D#/Eb minor have two, and take whichever
// suits the main key.
func (p plan) moved(old key) key {
	if old == p.from {
		return p.to
	}
	pitch := old.tonic.pitch() + p.t.shift
	k := keyAt(pitch, old.minor)
	if k.String() == "F#" || k.String() == "Ebm" {
		k.tonic = spell(pitch, p.to.tonic)
	}
	return k
}

// keySource says how the key a song is written in came to be known.
type keySource int

const (
	unknown keySource = iota
	guessed
	stated
)

// writtenKey finds the key the song file is written in: the one the file
// names or, failing that, a guess from its chords.
func (s *song) writtenKey() (key, keySource) {
	if k, _, ok := parseKey(s.keyText); ok && s.keyText != "" {
		return k, stated
	}
	if k, ok := guessKey(s.chords()); ok {
		return k, guessed
	}
	return key{}, unknown
}

func makePlan(s *song, opts options) (plan, error) {
	var p plan
	var source keySource
	if opts.from != "" {
		k, _, ok := parseKey(opts.from)
		if !ok {
			return p, fmt.Errorf("-from %q isn't a key; try something like G, Eb or F#m", opts.from)
		}
		p.from, source = k, stated
	} else {
		p.from, source = s.writtenKey()
	}
	p.to = p.from

	shift := mod12(opts.up - opts.down)
	if opts.key != "" {
		target, modeGiven, ok := parseKey(opts.key)
		if !ok {
			return p, fmt.Errorf("-key %q isn't a key; try something like G, Eb or F#m", opts.key)
		}
		if source == unknown {
			return p, errors.New("there are no chords in this song to move to another key")
		}
		if target.minor != p.from.minor {
			if modeGiven {
				same := key{target.tonic, p.from.minor}.usual()
				return p, fmt.Errorf("the song is in %s, but %s is a %s key. Use -key %s to keep it %s, or -up/-down to move it by semitones",
					p.from.describe(), target, modeName(target.minor), same, modeName(same.minor))
			}
			target.minor = p.from.minor
		}
		p.to = target.usual()
		shift = mod12(target.tonic.pitch() - p.from.tonic.pitch())
	} else if shift != 0 && source != unknown {
		p.to = keyAt(p.from.tonic.pitch()+shift, p.from.minor)
	}
	// Asking for a key by name means the chords are to be spelled for it,
	// even when the song is in that key already: a song in Bb typed with A#
	// and D# is put right, and one in F# can be turned into Gb.
	p.t = transposer{shift: shift, tonic: p.to.tonic, respell: opts.key != ""}
	p.keys = keyMap{main: p.t}
	if source != unknown && !p.t.idle() {
		for _, local := range localKeys(s.partChords(), s.keyChanges, p.from) {
			t := p.t
			t.tonic = p.moved(local).tonic
			p.keys.parts = append(p.keys.parts, t)
		}
	}

	switch {
	case shift != 0 && source != unknown:
		p.keyLine = fmt.Sprintf("Key: %s (moved from %s)", p.to, p.from)
		p.summary = fmt.Sprintf(" in %s (moved from %s)", p.to, p.from)
	case source == stated || opts.key != "":
		p.keyLine = "Key: " + p.to.String()
		switch {
		case p.t.respell && p.to != p.from:
			p.summary = fmt.Sprintf(" in %s (written in %s before)", p.to, p.from)
		case p.t.respell:
			p.summary = fmt.Sprintf(" with its chords spelled for %s", p.to)
		}
	case s.keyText != "":
		p.keyLine = "Key: " + s.keyText
	}
	if source == guessed && (shift != 0 || opts.key != "") {
		p.notice = fmt.Sprintf("the file doesn't say what key the song is in; going by its chords, it's %s. If that's wrong, add -from KEY.", p.from)
	}
	return p, nil
}

func modeName(minor bool) string {
	if minor {
		return "minor"
	}
	return "major"
}
