import { useMemo, useState } from "react";
import { midiToFreq, midiToName, solveAxialDimension, speedOfSound } from "./acoustics.js";

const AXES = [
  { id: "length", label: "Length (L)" },
  { id: "width", label: "Width (W)" },
  { id: "height", label: "Height (H)" },
];

const NOTE_OPTS = [];
for (let midi = 28; midi <= 88; midi++) {
  NOTE_OPTS.push({ midi, name: midiToName(midi) });
}

export function PartitionSolver({ tempC }) {
  const [midi, setMidi] = useState(45);
  const [order, setOrder] = useState(1);
  const [axis, setAxis] = useState("length");

  const dim = useMemo(
    () => solveAxialDimension({ noteMidi: midi, order, axis, tempC }),
    [midi, order, axis, tempC],
  );
  const f = midiToFreq(midi);
  const c = speedOfSound(tempC);

  return (
    <section className="rounded-xl border border-stone-300/80 bg-white/90 p-5">
      <h2 className="font-serif text-lg font-semibold text-ink">Partition / wall length</h2>
      <p className="mt-1 text-sm text-stone-600">
        For a rigid partition, pick a note and axial order <em>n</em> along one axis. Required dimension:{" "}
        <span className="font-mono text-xs">L = n·c/(2f)</span>.
      </p>
      <div className="mt-4 flex flex-wrap gap-4 text-sm">
        <label className="flex flex-col gap-1">
          Note
          <select
            value={midi}
            onChange={(e) => setMidi(Number(e.target.value))}
            className="rounded border border-stone-300 px-2 py-1.5"
          >
            {NOTE_OPTS.map((o) => (
              <option key={o.midi} value={o.midi}>
                {o.name} ({midiToFreq(o.midi).toFixed(1)} Hz)
              </option>
            ))}
          </select>
        </label>
        <label className="flex flex-col gap-1">
          Order n
          <input
            type="number"
            min={1}
            max={32}
            value={order}
            onChange={(e) => setOrder(Math.max(1, Number(e.target.value)))}
            className="w-20 rounded border border-stone-300 px-2 py-1.5"
          />
        </label>
        <label className="flex flex-col gap-1">
          Axis
          <select
            value={axis}
            onChange={(e) => setAxis(e.target.value)}
            className="rounded border border-stone-300 px-2 py-1.5"
          >
            {AXES.map((a) => (
              <option key={a.id} value={a.id}>
                {a.label}
              </option>
            ))}
          </select>
        </label>
      </div>
      {dim != null && (
        <p className="mt-4 font-medium text-accent">
          {AXES.find((a) => a.id === axis)?.label}: {dim.toFixed(4)} m
          <span className="ml-2 text-sm font-normal text-stone-600">
            (c ≈ {c.toFixed(1)} m/s, f = {f.toFixed(2)} Hz)
          </span>
        </p>
      )}
    </section>
  );
}