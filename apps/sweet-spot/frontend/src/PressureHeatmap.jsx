import { useEffect, useRef } from "react";
import { pressureAt } from "./acoustics.js";

export function PressureHeatmap({ L, W, H, mode, plane = "floor" }) {
  const ref = useRef(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas || !mode) return;
    const ctx = canvas.getContext("2d");
    const w = canvas.width;
    const h = canvas.height;
    const img = ctx.createImageData(w, h);

    for (let j = 0; j < h; j++) {
      for (let i = 0; i < w; i++) {
        let x;
        let y;
        let z;
        if (plane === "floor") {
          x = (i / (w - 1)) * L;
          z = (j / (h - 1)) * W;
          y = 0.02;
        } else {
          x = (i / (w - 1)) * L;
          y = (j / (h - 1)) * H;
          z = W / 2;
        }
        const p = pressureAt(x, y, z, mode, L, W, H);
        const idx = (j * w + i) * 4;
        const t = Math.pow(p, 0.55);
        img.data[idx] = Math.round(44 + t * 160);
        img.data[idx + 1] = Math.round(60 + t * 120);
        img.data[idx + 2] = Math.round(120 + t * 100);
        img.data[idx + 3] = 255;
      }
    }
    ctx.putImageData(img, 0, 0);
  }, [L, W, H, mode, plane]);

  const label =
    plane === "floor"
      ? "Floor plan (pressure at y ≈ 0)"
      : "Section (mid width, z = W/2)";

  return (
    <div>
      <p className="mb-1 text-xs text-stone-600">{label}</p>
      <canvas ref={ref} width={256} height={160} className="w-full rounded border border-stone-200" />
    </div>
  );
}