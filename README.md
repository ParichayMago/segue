# segue

Shows a song file as a chord chart in the terminal, with the chords over the
words, and moves the song to another key.

```
$ segue examples/amazing-grace.txt -key Eb
Amazing Grace
John Newton
Key: Eb (moved from G)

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
- `Key: G`, `Capo: 2`, `Tempo: 90` and `Time: 3/4` lines near the top.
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
- ChordPro directives such as `{title: ...}`, `{key: G}`, `{comment: ...}` and
  `{start_of_chorus}`.

## Building

Needs [Go](https://go.dev/dl/) 1.26 or newer. The first build downloads one
small library, used to read the width of the terminal window. The result is a
single file you can copy to another machine.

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
