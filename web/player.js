const svg = document.querySelector('#keys');
const keys = new Map();
function key(x, width, height, pitch, material) {
  const shape = document.createElementNS(svg.namespaceURI, 'rect');
  for (const [name, value] of Object.entries({x, width, height, rx: 2, fill: `url(#${material})`})) {
    shape.setAttribute(name, value);
  }
  svg.append(shape);
  keys.set(pitch, shape);
}
const whites = [0, 2, 4, 5, 7, 9, 11];
const whiteKeyCount = 19;
for (let i = 0; i < whiteKeyCount; i++) {
  key(i * 42 + 1, 40, 133, 36 + 12 * Math.floor(i / 7) + whites[i % 7], 'ivory');
}
for (let i = 0; i < whiteKeyCount - 1; i++) {
  if ([2, 6].includes(i % 7)) continue;
  key(i * 42 + 30, 24, 81, 37 + 12 * Math.floor(i / 7) + whites[i % 7], 'ebony');
}

let audio;
let current;
const buttons = document.querySelectorAll('[data-notes]');
const output = document.querySelector('output');
for (const button of buttons) {
  button.addEventListener('click', async () => {
    try {
      audio ??= new AudioContext();
      await audio.resume();
      output.textContent = '';
      const start = audio.currentTime;
      if (current) current.gain.setTargetAtTime(0, start, 0.02);
      const bus = audio.createGain();
      bus.connect(audio.destination);
      current = bus;
      for (const b of buttons) b.classList.toggle('playing', b === button);
      const notes = button.dataset.notes.split(' ').map(Number);
      for (const [pitch, shape] of keys) {
        shape.classList.toggle('sounding', notes.includes(pitch));
      }
      for (const [index, note] of notes.entries()) {
        const attack = start + index * 0.018;
        const frequency = 440 * 2 ** ((note - 69) / 12);
        for (const [partial, volume] of [[1, .10], [2, .042], [3, .018], [5, .006]]) {
          const tone = audio.createOscillator();
          const envelope = audio.createGain();
          tone.frequency.value = frequency * partial;
          envelope.gain.setValueAtTime(0, attack);
          envelope.gain.linearRampToValueAtTime(volume, attack + .009);
          envelope.gain.exponentialRampToValueAtTime(.0001, attack + 3 / Math.sqrt(partial));
          tone.connect(envelope).connect(bus);
          tone.start(attack);
          tone.stop(attack + 3.1);
          if (index === notes.length - 1 && partial === 1) {
            tone.onended = () => {
              bus.disconnect();
              if (current !== bus) return;
              current = null;
              button.classList.remove('playing');
              for (const shape of keys.values()) shape.classList.remove('sounding');
            };
          }
        }
      }
    } catch {
      output.textContent = 'Le navigateur ne peut pas lire le son.';
    }
  });
}
