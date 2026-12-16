# Imported repertoire

Drop an iReal Pro HTML file into Ivoire to review and save a selection.
The Songbook shortcuts are **Ctrl+O** for a file, **Ctrl+L** for the online catalogue and **Ctrl+M** for saved imports.
An identical decoded chart appears once in saved imports. Different arrangements can share a title.
The library file is `$XDG_DATA_HOME/ivoire/songbook.ivr` (normally `~/.local/share/ivoire/songbook.ivr`)
or `%LOCALAPPDATA%\ivoire\songbook.ivr`. Close Ivoire before restoring a backup.

## Local MIDI melodies

Open a saved chart in Workshop. Drop one `.mid` or `.midi` file into Ivoire.
Use Standard MIDI format 0 or 1 with quarter-note timing and one monophonic part.
Match the key and bar order to the chart. Start at its first beat. Include any initial rests.
Ivoire uses the chart tempo. The MIDI file stays in `~/Music/Ivoire/Melodies/` under the chart's SHA-256 name.

For **So What** by Miles Davis, open the Jazz 1400 chart.
Download the [Hit Trax MIDI preview](https://www.mididb.com/miles-davis/so-what-midi/).
Drop the original `AUD_HO0449.mid` into Workshop. Select **Both hands**, then **Loop**.
Ivoire recognizes this specific preview. It plays 12 bars at 160 bpm without the count-in.
The piano plays the bass calls and chord responses. This excerpt ends before the bridge.

## Local HTML files

For a read-only collection, pass the path to one local iReal Pro HTML export when you launch Ivoire.
Ivoire reads the first argument with an `.html` or `.htm` suffix, ignoring case.
It reads each iReal link in the file in order. Opening a local file does not contact the server.
The Songbook starts on All. Each named playlist supplies a category.
The Jazz 1400 playlist appears in Jazz. Playlists named Jazz, Pop or Classical join those categories.
Individual links and unnamed playlists appear in Uncategorized. The chart format and style do not set its category.
Several links with the same playlist name share a category. Each chart occurrence keeps its own ID.

The worker reads the file, decodes the playlist, prepares the practice voicings and indexes the titles.
Each playable occurrence receives an ID in import order. Duplicate titles are allowed.
IDs stay the same across searches and across imports of the same file.
Without an argument, Ivoire looks for `~/Music/Ivoire/Songbook.html`. The built-in pieces and saved imports remain available without this file.
An unreadable file or a file without playable songs gives an import failure.

## Publish a catalogue

On Linux, build a directory from one or more exports. Use a fresh directory for each publication.
Include all collections that you want in the index.

```sh
nix develop
./build.sh catalogue build/catalogue first.html second.html
```

Serve this directory over HTTPS. Restrict access to your private network.
Upload `charts/` first. Replace `index.tsv` last so every listed chart is available.
The directory contains the chart data. Keep it outside public repositories.
For example, to update an existing directory over SSH:

```sh
rsync -a build/catalogue/charts user@server:catalogue/
rsync -a build/catalogue/index.tsv user@server:catalogue/
```

Set the client address as described in the [README](../../README.md).
The index has four tab-separated fields per line: lowercase SHA-256, title, composer and playlist.
Each file at `charts/<sha256>.ireal` contains one decoded chart without the playlist name.
The client rejects redirects, malformed rows and downloads that do not match the index.

## Library API

Call `start()` before entering the interface loop and `stop()` during shutdown.
Keep search and lifecycle calls on the interface thread. `ready()` and `failed()` are false while the worker loads the file.
Call `poll_review()` between frames. If it returns true, discard old song IDs and search results.
Do not retain references to rows after the next review operation.
After `ready()`, use `total()`, `title(id)`, `count(id)` and `chord(id, step, transpose)` to read the imported data.
IDs and steps start at zero. Invalid IDs and steps return empty values.
Transposition is in semitones.

- `beats(id, step)` gives the step duration in quarter notes. It returns zero for an invalid ID or step.
- `bar_offset(id, step)` gives the step's start in quarter notes from the start of its bar.
  It returns zero for an invalid ID or step.
- `meter(id)` and `meter_denominator(id)` give the opening time signature. For 6/8, they return 6 and 8.
  An unspecified signature defaults to 4/4. An invalid ID returns zero for both values.
- `meter_at(id, step)` and `meter_denominator_at(id, step)` give the time signature at the step.
  They return zero for an invalid ID or step.
- `is_rest(id, step)` reports whether a step is N.C. It returns false for an invalid ID or step.
  For a rest, `chord(id, step, transpose)` returns the symbol `N.C.` and zero notes at every transposition.
- `next_playable(id, step)` gives the first chord step at or after the given step, wrapping at the end.
  It returns `-1` for an invalid ID or negative step.
- `tempo(id)` gives the explicit playback tempo in beats per minute. It returns zero if the export omits the tempo.
- `style_tempo(id)` suggests a practice tempo from the arrangement or style, including swing, waltz, bossa nova and funk.
  It returns zero for unknown styles. Use the explicit tempo first. Both tempo functions return zero for an invalid ID.
- `swing(id)` reports an explicit Swing label in the playback groove or, without a groove, the chart style.
  It returns false for an invalid ID.

Use `category_count()`, `category_at(row)` and `category_name(category)` to read sidebar categories.
After publication, the chosen category does not change until the player selects another.
When the library is ready, an empty or whitespace-only query returns the selected category immediately.
With All and an empty query, the result index is the song ID in import order.
The initial query is empty.

Call `search(query, category)` to select a category and set the query. The category defaults to All.
For a nonblank query, the worker scans the selected category.
Search ignores case, common Latin accents and apostrophes. Spaces also match hyphens and dashes.
A nonblank query longer than 512 bytes gives no results.
A new query invalidates the previous result set. The worker can skip or stop older requests.

Call `results()` to adopt a completed result set and read its count.
Then call `pending()` to read the status from the same observation.
It returns true during loading or while the current query has no adopted response.
It returns false if loading failed, the library is empty, or the result set is available.
A completed query with no matches has a count of zero and is not pending.
Call `result(index)` to read each ID. Invalid result indices return `-1`.

## Practice sequence

The importer supports plain `irealbook://` charts and scrambled `irealb://` charts.
It keeps the written chord order, resolves one- and two-bar similes, and retains slash bass notes.
Each measure uses the time signature in force at that bar. A simile copies the source cell pattern into the destination meter.
Chord lengths follow the share of the measure occupied by each chord and its following cells.
Ivoire keeps exact whole-beat and dotted-beat lengths. It rounds other changes to the beat grid when there is room.
For example, two equal cells in 5/4 give three beats and two beats. Cells in the ratio 3:3:4 give 1½, 1½ and 2 beats.
If a bar has more events than beats, the practice sequence keeps every event and uses the written proportions.
Leading blanks and empty bars take no time. Alternate chords take no space.
Beat slashes hold the preceding chord or rest. A slash at the start of a measure carries it into that measure.
N.C. silences the accompaniment. A chart with only rests has no play target and receives no ID.
The opening of Bobby Timmons’ Moanin’ has a piano call over the N.C. steps in the matching swing chart.
The exercise adds a three-beat pickup. Each subsequent pair of measures lasts eight beats.
`performance(id, step)` gives the played duration, offset and response flag. The F response anticipates the downbeat by a third of a beat.
It does not perform repeat brackets, numbered endings, codas or other jumps.
It does not use the export's playback transposition.

Recognised symbols retain their quality and slash bass. When you transpose, Ivoire uses a fixed spelling for each pitch class.
The play target uses up to four notes. It can omit extensions and can substitute a raised or lowered fifth for an altered dominant.
A slash bass can displace an upper chord tone. Each chord uses a fixed voicing; the importer does not optimise voice leading.

HTML support covers quoted and unquoted anchor URLs and common HTML entities.
Ivoire skips malformed songs it can separate from the rest of the playlist, and does not report individual omissions.
An invalid percent escape invalidates its link. The file size limit is 16 MiB.

Format references: [iReal Pro custom protocol](https://www.irealpro.com/ireal-pro-custom-chord-chart-protocol/),
[chart spacing](https://www.irealpro.com/learn/chart-layout/),
and [ireal-musicxml](https://github.com/infojunkie/ireal-musicxml/blob/main/src/lib/parser.js).
