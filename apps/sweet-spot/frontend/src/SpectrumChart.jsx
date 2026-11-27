import { useMemo } from "react";
import clsx from "clsx";

const KIND_Y = { axial: 0.78, tangential: 0.5, oblique: 0.22 };
const KIND_COLOR = { axial: "#2c5282", tangential: "#2f855a", oblique: "#6b46c1" };

export function SpectrumChart({ modes, fMax, selected, onSelect }) {
  const width = 920;
  const height = 280;
  const pad = { l: 56, r: 16, t: 28, b: 44 };
  const innerW = width - pad.l - pad.r;
  const innerH = height - pad.t - pad.b;

  const freqs = useMemo(() => {
    const ticks = [];
    const step = fMax <= 200 ? 25 : 50;
    for (let f = 0; f <= fMax; f += step) ticks.push(f);
    return ticks;
  }, [fMax]);

  const x = (f) => pad.l + (f / fMax) * innerW;
  const y = (kind) => pad.t + (1 - KIND_Y[kind]) * innerH;

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      className="w-full h-auto max-w-full rounded-lg border border-stone-300/80 bg-white/90"
      role="img"
      aria-label="Room modes by frequency"
    >
      <text x={width / 2} y={18} textAnchor="middle" className="fill-ink text-[13px] font-medium">
        Room modes (frequency)
      </text>
      {freqs.map((f) => (
        <g key={f}>
          <line
            x1={x(f)}
            y1={pad.t}
            x2={x(f)}
            y2={height - pad.b}
            stroke="#e7e5e4"
            strokeDasharray="2 3"
          />
          <text x={x(f)} y={height - 12} textAnchor="middle" className="fill-stone-500 text-[10px]">
            {f}
          </text>
        </g>
      ))}
      <text
        x={pad.l + innerW / 2}
        y={height - 4}
        textAnchor="middle"
        className="fill-stone-600 text-[11px]"
      >
        Frequency (Hz)
      </text>
      {modes.map((m, i) => {
        const cx = x(m.freq);
        const cy = y(m.kind);
        const stemTop = pad.t;
        const selectedHere =
          selected && selected.nx === m.nx && selected.ny === m.ny && selected.nz === m.nz;
        return (
          <g
            key={`${m.indices.join(",")}-${i}`}
            className="cursor-pointer"
            onClick={() => onSelect(m)}
          >
            <line
              x1={cx}
              y1={stemTop}
              x2={cx}
              y2={cy}
              stroke={KIND_COLOR[m.kind]}
              strokeWidth={selectedHere ? 2 : 1}
              opacity={0.45}
            />
            <circle
              cx={cx}
              cy={cy}
              r={selectedHere ? 7 : m.match ? 6 : 4}
              fill={KIND_COLOR[m.kind]}
              stroke={m.match ? "#c53030" : "transparent"}
              strokeWidth={m.match ? 2 : 0}
            />
            {m.match && (
              <text x={cx} y={cy - 10} textAnchor="middle" className="fill-red-700 text-[9px] font-medium">
                {m.noteName}
              </text>
            )}
          </g>
        );
      })}
    </svg>
  );
}