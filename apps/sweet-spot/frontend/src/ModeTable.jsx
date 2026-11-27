import clsx from "clsx";

const KIND_LABEL = { axial: "Axial", tangential: "Tang.", oblique: "Oblique" };

export function ModeTable({ modes, selected, onSelect }) {
  return (
    <div className="max-h-64 overflow-auto rounded-lg border border-stone-300/80 bg-white/90 text-sm">
      <table className="w-full text-left">
        <thead className="sticky top-0 bg-stone-100 text-xs uppercase tracking-wide text-stone-600">
          <tr>
            <th className="px-3 py-2">(nx,ny,nz)</th>
            <th className="px-3 py-2">Hz</th>
            <th className="px-3 py-2">Type</th>
            <th className="px-3 py-2">Note</th>
            <th className="px-3 py-2">¢</th>
          </tr>
        </thead>
        <tbody>
          {modes.map((m, i) => (
            <tr
              key={`${m.indices.join("-")}-${i}`}
              onClick={() => onSelect(m)}
              className={clsx(
                "cursor-pointer border-t border-stone-200 hover:bg-stone-50",
                selected &&
                  selected.nx === m.nx &&
                  selected.ny === m.ny &&
                  selected.nz === m.nz &&
                  "bg-blue-50",
              )}
            >
              <td className="px-3 py-1.5 font-mono text-xs">{m.indices.join(",")}</td>
              <td className="px-3 py-1.5 tabular-nums">{m.freq.toFixed(2)}</td>
              <td className="px-3 py-1.5">{KIND_LABEL[m.kind]}</td>
              <td className="px-3 py-1.5">{m.noteName}</td>
              <td className={clsx("px-3 py-1.5 tabular-nums", m.match && "font-medium text-red-700")}>
                {m.cents >= 0 ? "+" : ""}
                {m.cents.toFixed(1)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}