# Imported repertoire

Pass the path to one local iReal Pro HTML export when you launch Ivoire.
Ivoire reads the first argument with an `.html` or `.htm` suffix, ignoring case.
It imports the iReal links in the file in order. It does not open a browser, follow external links or contact a service.

The worker reads the file, decodes the playlist, prepares the practice voicings and indexes the titles.
Each playable occurrence receives an ID in import order. Duplicate titles are allowed.
IDs stay the same across searches and across imports of the same file.
Without an argument, Ivoire looks for `~/Music/Ivoire/Songbook.html`. If it is absent, only the built-in studies appear.
An unreadable file or a file without playable songs gives an import failure.

Call `start()` before entering the interface loop and `stop()` during shutdown.
Call the public API from the same thread. `ready()` and `failed()` are false while the worker loads the file.
After `ready()`, use `total()`, `title(id)`, `count(id)` and `chord(id, step, transpose)` to read the imported data.
IDs and steps start at zero. Invalid IDs and steps return empty values.
Transposition is in semitones.

- `beats(id, step)` gives the step duration in quarter notes. It returns zero for an invalid ID or step.
- `meter(id)` and `meter_denominator(id)` give the opening time signature. For 6/8, they return 6 and 8.
  An unspecified signature defaults to 4/4. An invalid ID returns zero for both values.
- `tempo(id)` gives the explicit playback tempo in beats per minute. It returns zero if the export omits the tempo.
- `style_tempo(id)` gives a practice starting tempo for Ballad, Ballad Swing, Slow Swing, Medium Swing, Medium Up Swing and Up Tempo Swing.
  It returns zero for other styles. Use the explicit tempo first. Both tempo functions return zero for an invalid ID.

When the library is ready, an empty or whitespace-only query returns all songs immediately.
For these queries, the result index is the song ID in import order.
The initial query is empty.

For other queries, `search(query)` sends a request to the worker.
Search matches a trimmed, case-insensitive substring of the title or composer. Accents remain significant.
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
It uses the active time signature for each measure, including inline changes.
Chord lengths follow the share of the measure occupied by each chord and its following cells.
Ivoire rounds to the beat grid when the measure has room, including half-beats in 3/4.
For example, two equal cells in 5/4 give three beats and two beats.
Beat slashes hold a chord. A slash at the start of a measure carries the preceding harmony into that measure.
N.C. occupies space in the measure but adds no practice step. Alternate chords take no space.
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
