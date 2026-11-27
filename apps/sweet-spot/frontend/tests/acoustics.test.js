import { describe, it } from "node:test";
import assert from "node:assert/strict";
import {
  centsBetween,
  computeModes,
  midiToFreq,
  midiToName,
  nearestNote,
  pressureAt,
  solveAxialDimension,
  speedOfSound,
} from "../src/acoustics.js";

const DEFAULT = { L: 3.11818, W: 2.0856, H: 2.0856, fMax: 450, tempC: 20, toleranceCents: 5 };

describe("acoustics", () => {
  it("speedOfSound at 20°C", () => {
    assert.ok(Math.abs(speedOfSound(20) - 343.2) < 1);
  });

  it("default (1,0,0) is A1", () => {
    const { modes } = computeModes(DEFAULT);
    const m = modes.find((x) => x.nx === 1 && x.ny === 0 && x.nz === 0);
    assert.ok(m);
    assert.ok(Math.abs(m.freq - 55) < 1);
    assert.equal(m.noteName, "A1");
    assert.equal(m.match, true);
  });

  it("includes length orders 6–8", () => {
    const { modes } = computeModes(DEFAULT);
    for (const n of [6, 7, 8]) {
      assert.ok(modes.find((x) => x.nx === n && x.ny === 0 && x.nz === 0), `n=${n}`);
    }
    const m8 = modes.find((x) => x.nx === 8 && x.ny === 0 && x.nz === 0);
    assert.ok(Math.abs(m8.freq - 440) < 2);
    assert.equal(m8.noteName, "A4");
  });

  it("2.08 m cube fundamental is E2", () => {
    const { modes } = computeModes({
      L: 2.08,
      W: 2.08,
      H: 2.08,
      fMax: 500,
      tempC: 20,
      toleranceCents: 5,
    });
    const fund = modes.find((x) => x.nx === 1 && x.ny === 0 && x.nz === 0);
    assert.ok(Math.abs(fund.freq - 82.5) < 1);
    assert.equal(fund.noteName, "E2");
  });

  it("pressure max at wall for axial", () => {
    const mode = { nx: 1, ny: 0, nz: 0 };
    const L = 3.11818;
    const W = 2.0856;
    const H = 2.0856;
    const atWall = pressureAt(0, W / 2, H / 2, mode, L, W, H);
    const center = pressureAt(L / 2, W / 2, H / 2, mode, L, W, H);
    assert.ok(atWall > 0.99);
    assert.ok(center < 0.01);
  });

  it("solve A4 order 8 length", () => {
    const L = solveAxialDimension({ noteMidi: 69, order: 8, axis: "length" });
    assert.ok(Math.abs(L - 3.118) < 0.02);
  });

  it("midiToName A4", () => {
    assert.equal(midiToName(69), "A4");
  });

  it("tight cents window rejects a semitone away", () => {
    const a2 = midiToFreq(45);
    const off = a2 * 2 ** (90 / 1200);
    const strict = computeModes({ ...DEFAULT, toleranceCents: 5 });
    const marked = strict.modes.filter(
      (m) => m.noteName === "A2" && Math.abs(m.freq - off) < 0.5,
    );
    assert.equal(marked.length, 0);
    assert.ok(Math.abs(centsBetween(off, a2)) > 50);
  });
});