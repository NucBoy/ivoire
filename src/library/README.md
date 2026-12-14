# Imported repertoire

Pass the path to one local iReal Pro HTML export when you launch Ivoire.
Ivoire reads the first argument with an `.html` or `.htm` suffix, ignoring case.
It imports each iReal link in the file in order. It does not open a browser, follow external links or contact a service.
The Songbook starts on All. Each named playlist supplies a category.
The Jazz 1400 playlist appears in Jazz. Playlists named Jazz, Pop or Classical join those categories.
Individual links and unnamed playlists appear in Uncategorized. The chart format and style do not set its category.
Several links with the same playlist name share a category. Each chart occurrence keeps its own ID.

The worker reads the file, decodes the playlist, prepares the practice voicings and indexes the titles.
Each playable occurrence receives an ID in import order. Duplicate titles are allowed.
IDs stay the same across searches and across imports of the same file.
Without an argument, Ivoire looks for `~/Music/Ivoire/Songbook.html`. If it is absent, only the built-in pieces appear.
An unreadable file or a file without playable songs gives an import failure.

Call `start()` before entering the interface loop and `stop()` during shutdown.
Keep search and lifecycle calls on the interface thread. `ready()` and `failed()` are false while the worker loads the file.
After publication, the audio worker can read immutable song data. Stop audio lookups before calling `stop()`.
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
- `style_tempo(id)` gives a practice starting tempo for Ballad, Ballad Swing, Slow Swing, Medium Swing, Medium Up Swing and Up Tempo Swing.
  It returns zero for other styles. Use the explicit tempo first. Both tempo functions return zero for an invalid ID.
- `swing(id)` reports an explicit Swing label in the playback groove or, without a groove, the chart style.
  It returns false for an invalid ID.

Use `category_count()`, `category_at(row)` and `category_name(category)` to read the category menu.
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
