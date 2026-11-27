/** Rectangular room modes (rigid walls) and equal-temperament pitch matching. */

const NOTE_NAMES = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];

export function speedOfSound(tempC = 20) {
  return 331.3 * Math.sqrt(1 + tempC / 273.15);
}

export function midiToFreq(midi) {
  return 440 * 2 ** ((midi - 69) / 12);
}

export function midiToName(midi) {
  const name = NOTE_NAMES[((midi % 12) + 12) % 12];
  const octave = Math.floor(midi / 12) - 1;
  return `${name}${octave}`;
}

export function centsBetween(fMode, fNote) {
  return 1200 * Math.log2(fMode / fNote);
}

export function hzToleranceAtFreq(freq, toleranceCents) {
  return freq * (2 ** (toleranceCents / 1200) - 1);
}

export function maxOrder(dimensionM, fMax, c) {
  return Math.max(0, Math.floor((2 * fMax * dimensionM) / c));
}

export function modeKind(nx, ny, nz) {
  const n = [nx, ny, nz].filter((v) => v > 0).length;
  if (n === 1) return "axial";
  if (n === 2) return "tangential";
  return "oblique";
}

export function nearestNote(freq, midiMin = 21, midiMax = 108) {
  let best = { midi: midiMin, name: midiToName(midiMin), freq: midiToFreq(midiMin) };
  let bestCents = Infinity;
  for (let midi = midiMin; midi <= midiMax; midi++) {
    const f = midiToFreq(midi);
    const cents = Math.abs(centsBetween(freq, f));
    if (cents < bestCents) {
      bestCents = cents;
      best = { midi, name: midiToName(midi), freq: f, cents, centsSigned: centsBetween(freq, f) };
    }
  }
  return best;
}

export function computeModes({ L, W, H, fMax, tempC = 20, toleranceCents = 5 }) {
  const c = speedOfSound(tempC);
  const nxMax = maxOrder(L, fMax, c);
  const nyMax = maxOrder(W, fMax, c);
  const nzMax = maxOrder(H, fMax, c);
  const modes = [];

  for (let nx = 0; nx <= nxMax; nx++) {
    for (let ny = 0; ny <= nyMax; ny++) {
      for (let nz = 0; nz <= nzMax; nz++) {
        if (nx === 0 && ny === 0 && nz === 0) continue;
        const freq =
          (c / 2) * Math.sqrt((nx / L) ** 2 + (ny / W) ** 2 + (nz / H) ** 2);
        if (freq > fMax) continue;

        const note = nearestNote(freq);
        const match = Math.abs(note.cents) <= toleranceCents;
        modes.push({
          nx,
          ny,
          nz,
          indices: [nx, ny, nz],
          freq,
          kind: modeKind(nx, ny, nz),
          noteName: note.name,
          noteFreq: note.freq,
          noteMidi: note.midi,
          cents: note.centsSigned,
          match,
        });
      }
    }
  }

  modes.sort((a, b) => a.freq - b.freq || a.nx - b.nx || a.ny - b.ny || a.nz - b.nz);
  return { modes, c };
}

/** Rigid-wall pressure magnitude |cos| product, normalized 0–1 at antinodes. */
export function pressureAt(x, y, z, { nx, ny, nz }, L, W, H) {
  const px = nx === 0 ? 1 : Math.abs(Math.cos((nx * Math.PI * x) / L));
  const py = ny === 0 ? 1 : Math.abs(Math.cos((ny * Math.PI * y) / W));
  const pz = nz === 0 ? 1 : Math.abs(Math.cos((nz * Math.PI * z) / H));
  return px * py * pz;
}

/**
 * Axial order n along one axis: L = n * c / (2f).
 * axis: 'length' | 'width' | 'height'
 */
export function solveAxialDimension({ noteMidi, order, axis, tempC = 20 }) {
  const c = speedOfSound(tempC);
  const f = midiToFreq(noteMidi);
  if (order < 1 || f <= 0) return null;
  return (order * c) / (2 * f);
}