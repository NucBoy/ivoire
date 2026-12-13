const keybed = document.querySelector('#keys');
const keys = new Map();
const firstPitch = 36;
const lastPitch = 67;

function key(x, width, height, pitch, material) {
  const shape = document.createElementNS(keybed.namespaceURI, 'rect');
  for (const [name, value] of Object.entries({x, width, height, rx: 2, fill: `url(#${material})`})) {
    shape.setAttribute(name, value);
  }
  shape.dataset.pitch = pitch;
  keybed.append(shape);
  keys.set(pitch, shape);
}

const whites = [0, 2, 4, 5, 7, 9, 11];
const whiteKeyCount = 19;
for (let i = 0; i < whiteKeyCount; i++) {
  key(i * 42 + 1, 40, 133, firstPitch + 12 * Math.floor(i / 7) + whites[i % 7], 'ivory');
}
for (let i = 0; i < whiteKeyCount - 1; i++) {
  if ([2, 6].includes(i % 7)) continue;
  key(i * 42 + 30, 24, 81, firstPitch + 1 + 12 * Math.floor(i / 7) + whites[i % 7], 'ebony');
}

const tonic = document.querySelector('#tonic');
const chords = [...document.querySelectorAll('[data-notes]')];
const guideLabels = [...document.querySelectorAll('[data-guide]')];
const output = document.querySelector('output');
const cadence = {button: document.querySelector('#play'), label: 'Play cadence'};
const guides = {button: document.querySelector('#guides'), label: 'Hear the guide tones'};
const letters = 'CDEFGAB';
const tonicLetters = 'CDDEEFGGAABB';
const lesson = [
  {root: 1, suffix: 'm7', notes: [50, 57, 60, 65], guides: [65, 60]},
  {root: 4, suffix: '7', notes: [43, 55, 59, 65], guides: [65, 59]},
  {root: 0, suffix: 'maj7', notes: [48, 55, 59, 64], guides: [64, 59]},
];

function transpose() {
  stopPlayback();
  const semitones = Number(tonic.value);
  const tonicLetter = letters.indexOf(tonicLetters[semitones]);
  const names = new Map(whites.map((interval, degree) => {
    const letter = (tonicLetter + degree) % letters.length;
    const pitchClass = (semitones + interval) % 12;
    const accidental = (pitchClass - whites[letter] + 18) % 12 - 6;
    return [pitchClass, letters[letter] + (accidental === 1 ? '♯' : accidental === -1 ? '♭' : '')];
  }));
  const name = pitch => names.get(pitch % 12);
  // Move both guide lines together so every tonic keeps the same voice leading.
  const shift = 65 + semitones > lastPitch ? semitones - 12 : semitones;
  const voicings = lesson.map((chord, index) => {
    const [bass, ...upper] = chord.notes.map(pitch => pitch + shift);
    const lowNote = bass < firstPitch ? bass + 12 : bass;
    // Keep the doubled root distinct when the bass must move up an octave.
    const pitches = [lowNote, ...upper.map(pitch => pitch === lowNote ? pitch + 12 : pitch)]
      .sort((left, right) => left - right);
    const button = chords[index];
    button.dataset.notes = pitches.join(' ');
    button.querySelector('strong').textContent =
      names.get((semitones + whites[chord.root]) % 12) + chord.suffix;
    button.querySelector('span').textContent = pitches.map(name).join(' · ');
    return {button, pitches, guides: chord.guides.map(pitch => pitch + shift)};
  });
  const guideNotes = [0, 1].flatMap(voice => voicings.map(chord => chord.guides[voice]));
  guideLabels.forEach((label, index) => { label.textContent = name(guideNotes[index]); });
  return voicings;
}

let audio;
let bank;
let request = 0;
const loading = fetch('salamander.mp3')
  .then(response => {
    if (!response.ok) throw new Error('Piano download failed');
    return response.arrayBuffer();
  })
  .then(bytes => new OfflineAudioContext(2, 1, 32000).decodeAudioData(bytes))
  .then(buffer => { bank = buffer; })
  .catch(() => { output.textContent = 'Could not load the piano. Reload the page to try again.'; });
let playback;
const held = new Map();
const pointers = new Map();
const keyboard = new Map();

function updateKeys() {
  const column = chords.indexOf(playback?.button);
  guideLabels.forEach((label, index) => {
    label.classList.toggle('playing', index % 3 === column);
  });
  for (const [pitch, shape] of keys) {
    shape.classList.toggle('sounding', held.has(pitch) || (playback?.pitches.includes(pitch) ?? false));
  }
}

function audioError() {
  stopPlayback();
  releaseInput();
  output.textContent = 'This browser cannot play audio.';
}

async function play(action) {
  try {
    audio ??= new AudioContext();
    if (audio.state !== 'running') await audio.resume();
    if (!bank) await loading;
    if (!bank) return;
    output.textContent = '';
    action();
  } catch {
    audioError();
  }
}

function sound(pitch, attack) {
  // Four seconds per recording, from C2 to F♯4 in minor thirds.
  const index = Math.round((pitch - firstPitch) / 3);
  const rate = 2 ** ((pitch - firstPitch - index * 3) / 12);
  const source = audio.createBufferSource();
  source.buffer = bank;
  source.playbackRate.value = rate;
  const bus = audio.createGain();
  bus.gain.value = .32;
  source.connect(bus).connect(audio.destination);
  source.onended = () => bus.disconnect();
  source.start(attack, index * 4, 3.99);
  return () => {
    const now = audio.currentTime;
    if (now >= attack + 3.99 / rate) return;
    if (now <= attack) source.stop();
    else {
      bus.gain.setTargetAtTime(0, now, .045);
      source.stop(now + .28);
    }
  };
}

function setControl(control, active) {
  control.button.textContent = active ? 'Stop' : control.label;
  control.button.setAttribute('aria-pressed', String(active));
}

function stopPlayback() {
  request++;
  if (!playback) return;
  clearTimeout(playback.timer);
  for (const release of playback.voices) release();
  playback.button.classList.remove('playing');
  if (playback.control) setControl(playback.control, false);
  playback = undefined;
  updateKeys();
}

function playStep(sequence, index, control) {
  stopPlayback();
  const chord = sequence[index];
  const pitches = control === guides ? chord.guides : chord.pitches;
  const start = audio.currentTime;
  const hasNext = index + 1 < sequence.length;
  playback = {button: chord.button, control, pitches, voices: []};
  pitches.forEach((pitch, order) => {
    playback.voices.push(sound(pitch, start + (control === guides ? 0 : order * .018)));
  });
  chord.button.classList.add('playing');
  if (control) setControl(control, true);
  updateKeys();
  playback.timer = setTimeout(() => {
    if (hasNext) play(() => playStep(sequence, index + 1, control));
    else stopPlayback();
  }, hasNext ? 1100 : 3200);
}

function startPlayback(sequence, control) {
  const id = ++request;
  play(() => {
    if (id === request) playStep(sequence, 0, control);
  });
}

let voicings = transpose();
tonic.addEventListener('change', () => { voicings = transpose(); });
chords.forEach((button, index) => {
  button.addEventListener('click', () => startPlayback([voicings[index]]));
});
for (const control of [cadence, guides]) {
  setControl(control, false);
  control.button.addEventListener('click', () => {
    if (playback?.control === control) stopPlayback();
    else startPlayback(voicings, control);
  });
}

function releasePitch(pitch) {
  const note = held.get(pitch);
  if (!note) return;
  note.sources--;
  if (note.sources === 0) {
    note.release();
    held.delete(pitch);
  }
}

function setInput(inputs, id, pitch) {
  const previous = inputs.get(id);
  if (previous === pitch) return;
  releasePitch(previous);
  inputs.set(id, pitch);
  if (pitch !== undefined) {
    play(() => {
      if (inputs.get(id) !== pitch) return;
      const note = held.get(pitch);
      if (note) note.sources++;
      else held.set(pitch, {sources: 1, release: sound(pitch, audio.currentTime)});
      updateKeys();
    });
  }
  updateKeys();
}

function releaseInput() {
  for (const note of held.values()) note.release();
  held.clear();
  pointers.clear();
  keyboard.clear();
  updateKeys();
}

function endInput(inputs, id) {
  setInput(inputs, id, undefined);
  inputs.delete(id);
}

const svg = keybed.ownerSVGElement;
svg.style.touchAction = 'none';

function pointerPitch(event) {
  const shape = document.elementFromPoint(event.clientX, event.clientY);
  return shape?.parentNode === keybed ? Number(shape.dataset.pitch) : undefined;
}

svg.addEventListener('pointerdown', event => {
  if (event.button !== 0) return;
  event.preventDefault();
  svg.setPointerCapture(event.pointerId);
  pointers.set(event.pointerId, undefined);
  setInput(pointers, event.pointerId, pointerPitch(event));
});
svg.addEventListener('pointermove', event => {
  if (pointers.has(event.pointerId)) setInput(pointers, event.pointerId, pointerPitch(event));
});
for (const type of ['pointerup', 'pointercancel', 'lostpointercapture']) {
  svg.addEventListener(type, event => endInput(pointers, event.pointerId));
}

const computerKeys = new Map([...'AWSEDFTGYHUJK'].map((letter, index) => [`Key${letter}`, 48 + index]));
window.addEventListener('keydown', event => {
  const pitch = computerKeys.get(event.code);
  if (pitch === undefined || event.defaultPrevented || event.ctrlKey || event.altKey || event.metaKey ||
      event.target.isContentEditable || event.target.matches?.('input, select, textarea')) return;
  event.preventDefault();
  if (!event.repeat) setInput(keyboard, event.code, pitch);
});
window.addEventListener('keyup', event => endInput(keyboard, event.code));
window.addEventListener('blur', releaseInput);
document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    stopPlayback();
    releaseInput();
  }
});
