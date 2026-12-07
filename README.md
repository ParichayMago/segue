# segue

Shows a song file as a chord chart in the terminal, with the chords over the
words, and moves the song to another key. Given the setlist for a gig, it
prints the running order with the time of each set, and the charts for the
night with each song in its key.

```
$ segue examples/amazing-grace.txt -key Eb
Amazing Grace
John Newton
Key: Eb (moved from G)
Length: 3:30

[Verse 1]
 Eb     Eb7        Ab        Eb
Amazing grace, how sweet the sound
     Eb      Cm          Bb Bb7
That saved a wretch like me
```

## Using it

```
segue SONG                     show the chart
segue SONG -key Eb             show it in the key of E flat
segue SONG -up 2               show it 2 semitones higher
segue SONG -down 3             show it 3 semitones lower
segue SONG -key Eb -save NEW   write the song file itself in the new key
segue -setlist GIG             show the running order for a gig
segue -setlist GIG -charts     show the chart of every song in the gig
segue -setlist GIG -play       play the gig from those charts, full screen
segue -setlist GIG -play -set 2    the same, opening at the second set
```

- `-key` takes names like `G`, `Eb`, `F#m`. For a song in a minor key, `-key C`
  means C minor. A key nobody writes is given its usual name: `-key A#` puts
  the song in Bb.
- Asking for the key a song is already in puts its spelling right: a song in
  Bb typed with A# and D# comes out with Bb and Eb. Without `-key` a song is
  shown the way it was typed.
- A part of the song that sits in another key, such as a last chorus lifted a
  half step, has its chords spelled for that key. segue tells this from the
  chords; a line `{key: Db}` before the part says it outright.
- `-save` writes a copy of your file with only the chords (and the key, if the
  file names it) changed, so nothing needs retyping. Chords written above the
  words stay above the same words. It won't write over a file that is already
  there, the original included, unless you add `-replace`.
- If the file doesn't say what key the song is in, segue works it out from the
  chords and tells you what it assumed. When it gets that wrong, give the real
  key with `-from`, as in `segue song.txt -from Em -key Am`. `-up` and `-down`
  move the chords the same distance whatever the key is.
- Anything in square brackets that segue can't read as a chord is listed with
  its line number and left as written.
- A line too long for the terminal window is broken at a gap between words,
  with every chord kept over its word and the rest of the line indented:

  ```
  G                            D
  I've been thinking about the way that things have started
         C                      G
      to change since you went away
  ```

  segue reads the window's width itself; `-width 60` sets it by hand.
- Long song? `segue song.txt -width 60 | less` scrolls it. Give the width
  there, because segue can't see the window through `less`.
- Chords are bold in a terminal. Set `NO_COLOR=1` to switch that off.

## Song files

Plain text, with chords written either way (see [examples](examples)):

```
A[G]mazing [C]grace, how [G]sweet the sound
```

```
 G      C               G
Amazing grace, how sweet the sound
```

Also understood:

- A title on the first line, with the artist or other notes on the lines
  straight after it.
- `Key: G`, `Capo: 2`, `Tempo: 90`, `Time: 3/4` and `Length: 3:40` lines near
  the top. The length is how long the song runs, in minutes and seconds; it
  is what the time of a set is added up from.
- Headings such as `Verse 1`, `Chorus:` or `[Bridge]`, and chords after a
  heading, as in `Intro: G  C  D`. A heading with more to it, such as
  `Last chorus`, `Guitar solo` or `Verse 3 (quiet)`, is read as one when it
  follows a blank line; with a colon or in square brackets it is read as one
  anywhere.
- Lines of chords with no words, bar lines included: `| G | C | D |`.
- Notes on a line of chords, such as `G  D  Em  C  (let ring)` or
  `G  D  Em  x2`.
- Slash chords (`D/F#`) and the usual extensions (`Am7`, `Gsus4`, `Cmaj7#11`).
- Chords in square brackets typed in lower case (`[bm]`, `[D/f#]`). The chart
  shows them in capitals; a saved file keeps them the way they were typed.
- ChordPro directives such as `{title: ...}`, `{key: G}`, `{duration: 3:40}`,
  `{comment: ...}` and `{start_of_chorus}`.

## Setlists

A setlist is a plain text file for one gig: the songs in playing order, each
with the key it is in that night, and any notes between them. This is [examples/saturday.txt](examples/saturday.txt):

```
Saturday at the Crown
On at 9:15
Done by 11:30

Set 1  45:00
Amazing Grace          Eb

Break 20 min

Set 2  45:00
Jo swaps to mandolin
scarborough-fair.txt   Em   4:10
```

```
$ segue -setlist examples/saturday.txt
Saturday at the Crown

Set 1 - 3:30: 41:30 under 45:00
  9:15  1  Amazing Grace     Eb  3:30
  9:18     ends

Break - 20:00

Set 2 - 4:10: 40:50 under 45:00
           Jo swaps to mandolin
  9:38  1  Scarborough Fair  Em  4:10
  9:42     ends

Done at 9:42, 1:47:20 before 11:30
```

- Each song is a line naming the song, then the key for the night, then the
  length, with spaces between. The key and the length can both be left out.
- A song is named by its title, as its song file gives it, or by its file:
  `Amazing Grace Eb` or `amazing-grace.txt Eb`. Capitals, accents,
  punctuation and spacing in a title don't matter, so `amazing grace` will
  do, and `cafe window` finds Café Window. Song files are looked for in the
  folder the setlist is in.
- Two cases need the file's name. When two song files have the same title,
  as after saving a copy in another key, segue asks which you mean. And a
  song file with words only, no chords, can't be named by its title, since
  nothing tells it from a page of notes.
- The key is read the way `-key` reads it: `C` for a song in a minor key
  means C minor, and `A#` comes out as Bb. With no key on the line, the song
  is listed in the key its file says it is in.
- The time of a set is the lengths of its songs added up. A song's length
  comes from the `Length:` line in its file; a length on the setlist's line
  is used instead, for a night when the song runs longer or shorter.
- A time after a set's name is how long the set is meant to run: `Set 1 45:00`
  or `Set 1 45 min`. The set is then measured against it with half a minute
  allowed between each song and the next, and its line says how far over or
  under it is:
  `Set 1 - 46:01, 51:01 with gaps: 6:01 over 45:00`. Here 46:01 is the songs
  alone, and 51:01 adds the ten gaps between eleven songs. A set with no
  time after its name is shown as the songs alone.
- `On at 9:15` says when the first song starts. Each song then has the time
  on the clock at which it starts in front of it, and each set closes with
  the time it ends. Half a minute is allowed between each song and the
  next, as above. The time can be written `9:15`, `9.15pm` or `21:15`, and
  the line `Start: 9:15` or `Starts at 9:15`; the clock is shown the way
  the start is written, twelve-hour or twenty-four.
- `Break 20 min` on a line between two sets is a break, and the set after
  it starts that much later. `Interval: 20:00`, `Pause 20 min` and
  `20 minute break` say the same. Two sets with no break between them, such
  as the last set and the encore, follow on with the half minute between
  songs.
- The same line between two songs of one set is a break inside the set,
  such as five minutes for a raffle. The set carries on after it with its
  songs numbered on. The break has a row of its own with the time it starts,
  it takes the place of the half minute between those two songs, and it
  counts in the set's time against what the set is meant to run:
  `Set 1 - 46:01, 55:31 with gaps and breaks: 10:31 over 45:00`. What makes
  a break one between sets is the line that follows: the next set's name,
  or nothing more.
- `Done by 11:30` says when the gig has to be over, and the last line of
  the running order says how long before or after that the last song ends:
  `Done at 11:15, 14:20 before 11:30`. `Curfew 11:30` and `Finish: 11:30`
  say the same.
- A `?` stands where nothing gives a song's key or its length. The clock
  can't be told past a song with no length, so it shows `?` from there on. A set with
  such songs says how many its time leaves out:
  `Set 2 - 41:20 and 1 song with no length`. It can't be said how far over
  or under such a set is, so its line only repeats what it is meant to run.
- A set starts at a line such as `Set 1`, `Second set` or `Encore`. Any other
  name works in square brackets or with a colon after it: `[Acoustic]`,
  `Late show:`. Songs listed before any such line make one set. To give a
  set with a name of your own a time, use the square brackets:
  `[Acoustic] 30:00`.
- Any other line is a note, such as `Jo swaps to mandolin` or
  `straight in, no gap`. It is shown where it stands in the setlist: in the
  running order under the song it follows, or at the head of a set when it
  comes before the set's first song.
- The first line is the name of the gig, unless it is a set or a song. Notes
  before the first set, such as the date, are about the gig and go under its
  name. Both are optional.
- Blank lines and lines starting with `#` are skipped, so `#` is for a
  reminder to yourself that shouldn't be shown.
- If a line names a file that isn't there, or a key the song can't be in,
  segue lists every such line with its number and prints no running order.
- So that a mistyped song isn't passed off as a note, three kinds of line
  count as a mistake: one that starts with a song's title or file name and
  goes on to something that isn't a key or a length; one that is a letter or
  two away from a song's title or file name (`Amazing Grase Eb`), for which
  segue names the song it takes you to mean; and one that ends like a file
  name (`encore.text`). A note like that goes in round brackets, which make
  a note of anything: `(Amazing Grace again if there's time)`. A title
  mistyped more badly than that can't be told from a note and shows as one,
  so check the running order has every song. In the same way, a line that
  starts like `Set 2` and goes on to something that isn't a time counts as
  a mistake, and so does one that starts like `On at`, `Done by` or `Break`
  and goes on to a figure that can't be read (`Break 20`).

Add `-charts` for the charts of the night: every song in the setlist in
playing order, each moved to the key the setlist gives it.

```
$ segue -setlist examples/saturday.txt -charts
Saturday at the Crown

-- Set 1, song 1 of 1 --

Amazing Grace
John Newton
Key: Eb (moved from G)
Length: 3:30

[Verse 1]
 Eb     Eb7        Ab        Eb
Amazing grace, how sweet the sound
...

-- Break - 20:00 --

-- Set 2, song 1 of 1 --

(Jo swaps to mandolin)

Scarborough Fair
Traditional
Key: Em (moved from Am)
...
```

- Each chart is the one `segue SONG -key KEY` shows with the setlist's key,
  under a line saying where in the night the song comes. A song with no key
  in the setlist is shown the way it was typed.
- A note is shown in round brackets after the chart of the song it follows,
  so it is the last thing on screen as that song ends. A note before the
  first song of a set comes under that song's line instead.
- A break between sets has a line of its own between the charts, and one
  inside a set is shown like a note: `(Break - 5:00)`. The times on the
  clock are left to the running order.
- Lines are broken to fit the window as for a single chart, and `-width`
  works the same way: `segue -setlist GIG -charts -width 60 | less` scrolls
  through the night, and `segue -setlist GIG -charts > charts.txt` puts the
  charts in a file.
- Where a song file doesn't say what key it is in, segue works the key out
  from the chords, as it does for a single chart, and tells you what it
  assumed. A `Key:` line in the song file settles it.

Add `-play` instead to play the gig from those charts. They fill the
terminal window one screenful at a time, and a foot pedal that sends Page
Down and Page Up moves through them:

```
$ segue -setlist examples/saturday.txt -play
```

```
Amazing Grace   Key: Eb

[Verse 1]
 Eb     Eb7        Ab        Eb
Amazing grace, how sweet the sound
     Eb      Cm          Bb Bb7
That saved a wretch like me
  Eb       Eb7       Ab     Eb
I once was lost, but now am found
    Cm         Bb    Eb
Was blind, but now I see
More (screen 1 of 3)                   9:42
```

- Page Down shows the next screen and Page Up the one before. For a pedal
  that sends something else, Space, Enter and the down and right arrows
  also move on, and Backspace and the up and left arrows go back. Home goes
  to the start of the night and End to its last screen. `q` leaves, and the
  window is as it was before.
- `n` jumps to the start of the next song, for when one is dropped, and `p`
  to the start of the song before the one on the screen. A break between
  sets is a stop on the way in both directions, so dropping the last song
  of a set brings up the break and not the set after it. `n` does nothing
  in the last song of the night.
- It opens on the gig's name and notes. After that every song starts on a
  screen of its own, and so does a break between sets. Page Down on the last
  screen of the night does nothing.
- `-set` opens it at the first song of a set, for when the laptop was
  shut at the break: `segue -setlist examples/saturday.txt -play -set 2`.
  The set is asked for by its name as the setlist has it, capitals aside
  (`-set "Set 2"`, `-set encore`), or by a number alone: `-set 2` is the
  set called Set 2 or, in a setlist with no set of that name, the second
  set. Breaks aren't counted. Everything before the set is still there to
  go back to. If there is no such set, segue lists the ones there are.
- The screen for a break between sets says when you are back on, under
  the break's name: `Back on at 10:20`, on the same clock as the time in
  the bottom row. That is the length of the break after you reach the
  screen from the last song of the set. Going on into the next set and
  back again leaves the time as it is, so a tap too many doesn't move it;
  going back into the last song and reaching the break again starts it
  again. A break in the middle of a set has no screen of its own, and so
  no time.
- A song's title and its key for the night share the top row, so that the
  first verse comes up with them. The lines under the title, such as the
  band, and the length are left to `-charts`. The capo, tempo and time, for
  a song that gives any, share the row under the title:
  `Capo: 2   Tempo: 96   Time: 6/8`. In a window too narrow for either row,
  each thing has a row of its own.
- A direction in a song, such as `(let ring)`, is as plain as the words,
  where `-charts` has the ones written as `{comment: let ring}` faint.
- The bottom row says what is coming. `More (screen 1 of 3)` means the song
  goes on past this screen. On the last screen of a song it names the next
  one and its key, `Next: Scarborough Fair, Em`, with the set where that
  starts a new one, `Set 2 next: Scarborough Fair, Em`; at a break it is
  `Next: Break - 20:00`, and after the last song `End of the gig`.
- At the far end of the bottom row is the time of day, from the laptop's
  clock, for a stage with no clock in sight. It is shown the way the
  setlist writes `On at`: `9:42` after `On at 9:15`, `21:42` after
  `On at 21:15` or with no such line. In a wide enough window the row also
  says which song of the set this is, `Set 1, song 3 of 11   9:42`. The
  time stays when room is short: a long title of the next song is cut
  short to make way for it, and the key after the title never is.
- The charts are fitted to the window, so make the letters as big as you
  need them: lines are broken to fit as for a single chart. Change the size
  of the letters or of the window while it is running and the charts are
  fitted again, with the line that was at the top still on the screen.
- A screen never ends between a line of chords and its words, or straight
  after a heading. It ends between two verses wherever it can, even with
  room left under the first, so that the pedal is wanted in the gap between
  them and not in the middle of one. A first verse that won't fit under
  the title starts on the next screen for the same reason. A verse too long
  for one screen is divided between two of its lines.
- The setlist's notes are where `-charts` has them: after the chart of the
  song they follow, or over the first song of a set. Here they are the
  boldest thing on the screen, in heavy letters on a solid block, so that a
  change of capo can't be missed from across the stage. A break in the
  middle of a set is shown the same way.
- Anything wrong with the setlist is said before the screen is taken over,
  as for `-charts`. What segue assumed, such as a key worked out from the
  chords, is said then too, and is there to read after you leave.
- It needs a terminal window to itself, so nothing can be piped in or out,
  and the setlist has to be a file.

## Building

Needs [Go](https://go.dev/dl/) 1.26 or newer. The first build downloads one
small library, used to read the size of the terminal window and the keys
pressed in it. The result is a single file you can copy to another machine.

```
go build            # for this machine: ./segue
go test ./...
```

For a laptop with a different system, build for it here and copy the file over:

```
GOOS=windows GOARCH=amd64 go build -o segue.exe    # Windows
GOOS=darwin  GOARCH=arm64 go build -o segue        # Mac, Apple silicon
GOOS=darwin  GOARCH=amd64 go build -o segue        # Mac, Intel
GOOS=linux   GOARCH=amd64 go build -o segue        # Linux
```
