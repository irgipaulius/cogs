import { useMemo, useState } from "react";
import { computeModes } from "./acoustics.js";
import { ModeDetail } from "./ModeDetail.jsx";
import { ModeTable } from "./ModeTable.jsx";
import { PartitionSolver } from "./PartitionSolver.jsx";
import { ProseSection } from "./ProseSection.jsx";
import { SpectrumChart } from "./SpectrumChart.jsx";

const DEFAULTS = {
  L: 3.11818,
  W: 2.0856,
  H: 2.0856,
  fMax: 450,
  tempC: 20,
  toleranceCents: 5,
};

function Num({ label, value, onChange, step = 0.01, min = 0.1 }) {
  return (
    <label className="flex flex-col gap-1 text-sm">
      <span className="text-stone-600">{label}</span>
      <input
        type="number"
        step={step}
        min={min}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        className="w-28 rounded border border-stone-300 bg-white px-2 py-1.5 tabular-nums"
      />
    </label>
  );
}

export default function App() {
  const [L, setL] = useState(DEFAULTS.L);
  const [W, setW] = useState(DEFAULTS.W);
  const [H, setH] = useState(DEFAULTS.H);
  const [fMax, setFMax] = useState(DEFAULTS.fMax);
  const [tempC, setTempC] = useState(DEFAULTS.tempC);
  const [toleranceCents, setToleranceCents] = useState(DEFAULTS.toleranceCents);
  const [selected, setSelected] = useState(null);

  const { modes, c } = useMemo(
    () =>
      computeModes({
        L: Math.max(0.1, L),
        W: Math.max(0.1, W),
        H: Math.max(0.1, H),
        fMax: Math.max(50, fMax),
        tempC,
        toleranceCents,
      }),
    [L, W, H, fMax, tempC, toleranceCents],
  );

  const matchCount = modes.filter((m) => m.match).length;

  return (
    <div className="min-h-screen bg-paper">
      <header className="border-b border-stone-300/60 bg-white/60 px-4 py-8 text-center">
        <h1 className="font-serif text-3xl font-semibold tracking-tight text-ink">Sweet Spot</h1>
        <p className="mt-2 text-sm text-stone-600">
          Room resonance modes vs equal-temperament notes · client-side only
        </p>
      </header>

      <main className="mx-auto max-w-5xl space-y-8 px-4 py-8">
        <section className="rounded-xl border border-stone-300/80 bg-white/90 p-5 shadow-sm">
          <div className="flex flex-wrap gap-x-6 gap-y-4">
            <Num label="Length L (m)" value={L} onChange={setL} />
            <Num label="Width W (m)" value={W} onChange={setW} />
            <Num label="Height H (m)" value={H} onChange={setH} />
            <Num label="Max frequency (Hz)" value={fMax} onChange={setFMax} step={10} min={50} />
            <Num label="Temperature (°C)" value={tempC} onChange={setTempC} step={1} min={-20} />
            <Num label="Match tolerance (¢)" value={toleranceCents} onChange={setToleranceCents} step={0.5} min={0.1} />
          </div>
          <p className="mt-3 text-sm text-stone-600">
            Speed of sound c&nbsp;≈&nbsp;{c.toFixed(1)}&nbsp;m/s · {modes.length} modes · {matchCount} within tolerance
          </p>
        </section>

        <section className="space-y-3">
          <SpectrumChart modes={modes} fMax={fMax} selected={selected} onSelect={setSelected} />
          <p className="text-xs text-stone-500">Click a marker to inspect the mode below.</p>
        </section>

        <section className="grid gap-6 lg:grid-cols-2">
          <div>
            <h2 className="mb-2 font-serif text-lg font-semibold">Mode list</h2>
            <ModeTable modes={modes} selected={selected} onSelect={setSelected} />
          </div>
          <div className="rounded-xl border border-stone-300/80 bg-white/90 p-5">
            <ModeDetail
              mode={selected}
              L={L}
              W={W}
              H={H}
              c={c}
              toleranceCents={toleranceCents}
            />
          </div>
        </section>

        <PartitionSolver tempC={tempC} />

        <section className="rounded-xl border border-stone-300/80 bg-white/90 p-6">
          <ProseSection />
        </section>
      </main>
    </div>
  );
}