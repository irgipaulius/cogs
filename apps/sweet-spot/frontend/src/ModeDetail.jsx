import katex from "katex";
import "katex/dist/katex.min.css";
import { hzToleranceAtFreq } from "./acoustics.js";
import { PressureHeatmap } from "./PressureHeatmap.jsx";
import { RoomScene } from "./RoomScene.jsx";

function modeBlurb(m, L, W, H) {
  const axes = [];
  if (m.nx > 0) axes.push(`length (${L.toFixed(3)} m)`);
  if (m.ny > 0) axes.push(`width (${W.toFixed(3)} m)`);
  if (m.nz > 0) axes.push(`height (${H.toFixed(3)} m)`);
  if (m.kind === "axial") {
    return `Axial resonance along ${axes[0]}. Pressure antinodes sit on the pair of walls normal to that axis.`;
  }
  if (m.kind === "tangential") {
    return `Tangential resonance between ${axes.join(" and ")}. Rule of thumb: often a few dB weaker than axial modes at the same frequency.`;
  }
  return `Oblique resonance involving ${axes.join(", ")}. Typically weaker than tangential modes.`;
}

function treatmentHint(freq) {
  if (freq < 100) return "Low mode: thick bass trapping at pressure maxima (corners / wall midpoints for axial).";
  if (freq < 300) return "Mid-low: 3–4 in porous absorption at antinodes on the driving walls.";
  return "Higher mode: 2 in panels at reflection points; diffusion can even out hot spots.";
}

export function ModeDetail({ mode, L, W, H, c, toleranceCents }) {
  if (!mode) {
    return (
      <p className="text-sm text-stone-600">
        Select a mode in the spectrum or table to see the formula, pressure field, and room view.
      </p>
    );
  }

  const [nx, ny, nz] = mode.indices;
  const latex = String.raw`f = \frac{c}{2}\sqrt{\left(\frac{${nx}}{${L.toFixed(4)}}\right)^2 + \left(\frac{${ny}}{${W.toFixed(4)}}\right)^2 + \left(\frac{${nz}}{${H.toFixed(4)}}\right)^2} = ${mode.freq.toFixed(2)}\ \mathrm{Hz}`;
  const html = katex.renderToString(latex, { throwOnError: false, displayMode: true });
  const tolHz = hzToleranceAtFreq(mode.noteFreq, toleranceCents);

  return (
    <div className="space-y-4">
      <header>
        <h2 className="font-serif text-xl text-ink">
          Mode ({nx},{ny},{nz}) — {mode.freq.toFixed(2)} Hz
        </h2>
        <p className="text-sm text-stone-600 capitalize">{mode.kind} mode</p>
      </header>
      <div className="rounded-md bg-stone-100/80 px-3 py-2" dangerouslySetInnerHTML={{ __html: html }} />
      <p className="text-sm">
        Nearest note: <strong>{mode.noteName}</strong> ({mode.noteFreq.toFixed(2)} Hz) —{" "}
        {mode.match ? (
          <span className="text-red-700">within {toleranceCents} ¢ ({tolHz.toFixed(2)} Hz at this pitch)</span>
        ) : (
          <span>
            {mode.cents >= 0 ? "+" : ""}
            {mode.cents.toFixed(1)} ¢ off
          </span>
        )}
      </p>
      <p className="text-sm leading-relaxed text-stone-700">{modeBlurb(mode, L, W, H)}</p>
      <p className="text-xs text-stone-500">{treatmentHint(mode.freq)}</p>
      <div className="grid gap-4 lg:grid-cols-2">
        <RoomScene L={L} W={W} H={H} mode={mode} />
        <div className="space-y-3">
          <PressureHeatmap L={L} W={W} H={H} mode={mode} plane="floor" />
          <PressureHeatmap L={L} W={W} H={H} mode={mode} plane="section" />
        </div>
      </div>
      <p className="text-xs text-stone-500">
        Red / green / blue markers: length (x), height (y), width (z). Slice points show |cos| pressure at mid-height.
      </p>
    </div>
  );
}