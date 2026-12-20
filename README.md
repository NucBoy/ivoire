# Ivoire

Play piano, practise songs and record a take.

## Run

Download the [desktop preview](https://ivoire.froment.software/#atelier) for Linux or Windows x86-64.
Extract the archive before you start Ivoire. Keep the Windows runtime files next to `ivoire.exe`.
Linux needs Vulkan and a PulseAudio server or PipeWire with PulseAudio support.
On Linux with Nix, run the following commands from the repository:

```sh
nix run .
nix run . -- "/path/to/playlist.html"
```

## Play

Use **Ctrl +** and **Ctrl −** or hold **Ctrl** and turn the mouse wheel to zoom.
Press **Ctrl 0** to reset the zoom. The entire keyboard stays visible.

Select **Free Play**. Use the mouse or the letters on the keys.
Open **Steinway B** in the register to choose a piano. You can switch during a loop.
Only installed pianos appear in the register and settings.
Open **Songbook → Piano sounds** (**Ctrl+P**) to download or remove a Yamaha C5, Knight upright or Kawai grand.
You can also select **Piano sounds** at the bottom of the piano menu.
Start several downloads at once. Each piano has its own progress indicator and cancel button.
Restart Ivoire after a change. Downloads work offline once installed.
Use **↑** and **↓** to highlight a piano. Press **Enter** to select it or **Esc** to cancel.
Select **English** to switch to French.
The computer keys cover the whole piano. Each letter appears on its note.

| Notes | AZERTY | QWERTY |
| --- | --- | --- |
| White, F3 to A4 | **W X C V B N , ; : !** | **Z X C V B N M , . /** |
| Black, F♯3 to A♯4 | **S D F H J L M Ù** | **S D F H J L ; '** |
| White, B4 to E6 | **A Z E R T Y U I O P ^** | **Q W E R T Y U I O P [** |
| Black, C♯5 to D♯6 | **3 4 6 7 8 0 )** | **3 4 6 7 8 0 -** |

In a lesson, the keys slide left or right so the bottom row starts under the lowest notes of the exercise, on a C, F or G.
When an exercise starts on C4, **W X C V B N ,** play C4 to B4 and **S D G H J** play the black keys between them.
The letters on the piano follow.

Select **Keys** to change them. Your changes follow the keys when they slide. The **From F3** button shows the other positions. Click a note, then press its new key. If the key is taken, the two notes trade places.
Use the same page to switch between QWERTY and AZERTY, or to restore the original keys.
On Windows, Ivoire starts with the layout of your keyboard.
Press **Space** or click **Sustain** to toggle the pedal. A blue line marks each sustained key after release.
On acoustic pianos, the pedal movement, felt hammers and soundboard contribute to the sound.
During playback, Ivoire phrases the accompaniment and lifts the pedal between harmonies. Holding the pedal overrides these lifts.
Press **Escape** to stop all sound and release the pedal.
Click lower on a key to play louder.

Select **Workshop**. Start with **Dm7**: press D, F, A and C together: **N ; ! Z** on AZERTY, **N , / W** on QWERTY.
Amber marks the target. Red warns of a note outside the chord.
When the blue lamp lights up, release the chord to advance.
Ivoire accepts inversions. Play each pitch class once.
Select **Play chord** to hear one chord or **Loop** to hear the sequence.
Select **Right hand** to play a study. Follow the green notes. A note above the last mapped key borrows **1**, **2** or **5**.
For imported changes of one quarter note or less, play only the first note.
In **Both hands**, hold the amber chord while you play the green notes one at a time.
Release all keys to advance. The melody follows transposition.
**Chord study** starts with the chords. Select **Right hand** or **Both hands** to hear a generated exercise.
**Written melody** uses a score. **Adaptation** identifies a partial arrangement.

### Follow the lessons

Select **Lessons**. Twenty-four lessons go from the first interval to Coltrane changes, with 162 exercises.
Select **Go further** to see the second half of the course.
Start anywhere. Select **Continue the course** to open the first exercise you have not completed.
Read the explanation, then select **Your turn**. Select **Read the explanation** to return to it.
Select the name of a recording to search for it on YouTube. The reference next to it points to *The Jazz Theory Book*.
Select **Listen** to hear the exercise. Use **−** and **+** to move it to another key.

- **Play.** Follow the amber keys. Keep the common notes down between two chords. With a mouse, click the notes one by one.
- **Echo.** Listen, then play the phrase by ear. After two mistakes, the next key lights up. **Hint** shows every note.
- **Listen and answer.** Press **1**, **2** or **3**, or click the answer.
- **Rhythm.** Select **Start the band**. Let one bar go by, then play on the marks. Ivoire says if you are early or late.
- **Improvise.** Select **Start the band**. Green keys belong to the scale. Amber keys are the third and seventh of the current chord. Select **Listen** first to hear and follow a written solo.

Ivoire plays the bass and the chords below your melody. Clear **Play the chords for me** to keep only the bass and play them with your left hand.

Press **Enter** to move on after a completed exercise. Ivoire remembers your progress on this computer.

### Set the sound and tempo

Drag **Volume** or **Tempo** up or right to increase its value. Drag down or left to decrease it.
Turn the mouse wheel over either dial to adjust it.

Select **Metronome** to hear the beat. The first beat of each bar gets an accent.
The click stays out of recordings and MIDI output.

Open **Songbook** and select a category. **All** includes the built-in pieces and your imported charts.
Press **Tab** to focus the sidebar. Combine a playlist with tempo, meter, swing and text filters.
Press **Ctrl+D** to toggle a favorite. Press **Ctrl+T** to edit comma-separated personal tags.
Favorites and tags stay on this computer.
**Studies** has two cadences. **Jazz** includes passages from five standards.
Choose **Both hands** and **Loop** to hear a complete 32-bar piece:

| Category | Piece | Meter | Tempo |
| --- | --- | --- | --- |
| Bossa nova | Lanterns on the Quay | 4/4 | 112 bpm |
| Pop | Streetlights in the Rear Window | 4/4 | 102 bpm |
| Waltz | Waltz at First Light | 3/4 | 138 bpm |

Try the four-chord loop in **Pop** or the chord sequence from Pachelbel’s Canon in **Classical**.
Named playlists add categories. Individual charts without a playlist appear in **Uncategorized**.
Drop one iReal Pro HTML export onto Ivoire. You can also select **Import iReal…** in **Songbook**.
Review the selection before saving. Local files start with all new charts selected. Online charts start unchecked.
Search by title, composer or playlist. **All** and **None** affect only matching rows.
Press **Enter** to toggle a row. Press **Ctrl+Enter** to review the total. Confirm with **Import**.
Use **Manage imports** to remove saved charts. Ivoire keeps your original files.

Open **Online catalog** to browse the public index. To download charts, verify your email in the browser.
Check the pairing code against the one in Ivoire before you approve the connection.
You can add a passkey for a second check at sign-in. Downloaded charts remain available offline.
See [Registry setup](registry/README.md) for deployment instructions.

To add **Personal server**, put its HTTPS base URL in `~/.config/ivoire/catalogue-url` on Linux or
`%APPDATA%\ivoire\catalogue-url` on Windows. Ivoire never sends your public account token to this server.
See [Publish a catalogue](src/library/README.md#publish-a-catalogue) for server setup.

Save an iReal Pro HTML export as `~/Music/Ivoire/Songbook.html` to load it at every start.
To use a different collection for one session, launch Ivoire with that export.
Type a title or composer in **Songbook**. Gold marks the matching text.
Scroll with the wheel or drag the scrollbar. Use **↑** and **↓** to select a chart. Press **Enter** to open it.
Use **←** and **→** to edit the search. Press **Ctrl+A** to replace it. Select **×** to clear it.
With an empty search, **Home** and **End** reach the first and last results.
Search ignores case, common Latin accents and apostrophes.
Imported sequences follow the written order, chord spacing and meter.
Each bundled piece has a starting tempo. For an imported chart, Ivoire uses its tempo when available.
If the chart has no tempo, Ivoire uses an arrangement or style suggestion, or 90 bpm if neither applies.
**≈** marks a suggested tempo. Changing the tempo clears the mark.
Reopening the current piece keeps your tempo. Selecting a different piece uses that piece's starting tempo.
The demonstration keeps written rests and meter changes. The metronome follows the same audio clock.
On swing charts, the right hand delays offbeat eighth notes.
The Jazz 1400 charts for **Danny Boy**, **Fascination**, **Bill Bailey** and **Down by the Riverside**
include instrumental melodies from [OpenEWLD](src/assets/OpenEWLD-LICENSE.txt).
To add a personal melody, open an imported chart in Workshop. Drop a single-line MIDI file into the window.
See [MIDI melodies and the So What excerpt](src/library/README.md#local-midi-melodies).
For Bobby Timmons’ **Moanin’**, choose **Both hands** and start **Loop** at the first **Call**.
The matching swing chart includes a piano exercise with an opening pickup, four calls and syncopated responses.
The responses rise from G to A flat over B flat and F minor.
If the export has no tempo, Ivoire starts at 141 bpm. The trio varies its tempo during the performance.
See [import limits](src/library/README.md) for repeats and chord reductions.

## MIDI and OSC

On Linux, open **MIDI / OSC**. To use a MIDI keyboard, connect its ALSA output to the Ivoire input.
Use a patch bay or run `aconnect -l` to find the client and port numbers.
Run `aconnect sender:port receiver:port` with those numbers.
Ivoire handles note velocity and sustain (CC64) on all 16 channels.
Enable MIDI output to send local playing, examples and replay to an external instrument.
Ivoire does not forward incoming notes to the MIDI output.

Enable OSC to receive UDP messages on `127.0.0.1:9000`.
Use integer arguments. Channels start at 0. Notes, velocities and pedal values range from 0 to 127.

| Address | Types | Arguments |
| --- | --- | --- |
| `/note` | `,iii` | Channel, note, velocity. Use zero velocity to release. |
| `/pedal` | `,ii` | Channel, value. Values of 64 or more sustain notes. |
| `/panic` | `,` | Release OSC notes and pedals. |

Select **Record** to start a new take. This replaces the previous take in memory.
Select **Stop**, then **Replay** to listen.
Before closing Ivoire, select **MIDI / OSC → Save as MIDI** to save the take under `~/Music/Ivoire/`.
The MIDI file stores performance events, not audio.

## Settings

Open **Settings** with **Ctrl+,**. Choose the instrument, volume, keyboard layout, language and appearance.
Ivoire saves your preferences in the standard Trame configuration folder. Development builds use separate preferences.
In portable releases, open **Updates** to check manually or enable daily checks.
You choose when to install a signed update and restart. For Nix installations, update the package with Nix.

## Trial and licence

Ivoire is paid software. The desktop trial starts on first launch and includes all features for 30 consecutive days.
After the trial, open a valid `.ivoirelicence` file with Ivoire to keep playing.
Ivoire checks the licence offline. A personal, perpetual licence costs €29 including tax.
[Download Ivoire](https://ivoire.froment.software/#atelier) or [buy a licence](https://ivoire.froment.software/pricing/).
To activate Ivoire, open **Settings → License**. Choose the downloaded file or paste the key.

## Development

Development builds display the trial status but never block play. They use separate trial data.
Run `nix run .#dev` for development. To inspect the expiry card, run `IVOIRE_TRIAL_DAYS_LEFT=0 nix run .#dev`.
Use values from 1 to 30 to check the countdown. Distributed builds ignore this setting.

```sh
nix develop
./build.sh test
./build/ivoiretool screenshot
./build/ivoiretool package
./build/ivoiretool site
nix flake check
```

The tests render offscreen. The screenshot goes to `build/ivoire.png`. The website goes to `build/site/`.
The Linux preview archive is `build/ivoire-linux-x86_64.tar.gz`. See the [runtime requirements](tools/ivoiretool/README-linux.md).

The cabinet uses a tinted crop of [American Walnut Veneer](https://polyhaven.com/a/american_walnut_veneer) from Poly Haven (CC0).
The display typeface is Cormorant Garamond, under the [SIL Open Font License](src/assets/OFL.txt).
The controls use [Source Sans 3 Semibold](src/assets/SourceSans3-OFL.txt). The gold wordmark uses Cinzel.
The score uses Steinberg's [Bravura](src/assets/Bravura-LICENSE.txt) music font.
The website uses [Source Serif 4](web/source-serif-4-OFL.txt) and [DM Sans](web/dm-sans-OFL.txt).
The Steinway B, Knight upright and Kawai grand use recordings from the [Versilian Community Sample Library](https://github.com/sgossner/VCSL) (CC0).
The Yamaha C5 uses [Accurate Salamander 6.3](https://www.ir.isas.jaxa.jp/~cyamauch/AccurateSalamander/), based on Alexander Holm’s recordings.
See the [CC BY 3.0 license and edits](src/assets/Salamander-LICENSE.txt).
Play lower on a key or increase MIDI velocity for a harder attack.
Keep `ivoire-steinway.ivp` beside the executable.
Ivoire keeps the FLAC attacks in memory and decodes the rest during playback.
To rebuild the banks, set `IVOIRE_BANK` and `IVOIRE_VCSL` to the original IVP1 and IVP2 files.
Run `./build.sh banks` in the Nix development shell with FLAC 1.5.0.
Run `./build/ivoiretool split-banks build/ivoire-vcsl.ivp build/split` to separate the three VCSL pianos.
