import { describe, expect, test } from "vitest";
import { FLOOR_HEIGHT_M, FLOOR_WIDTH_M, formatLength, gridFor, levelSize, outlineInOwnBox } from ".";

const shape = (x: number, y: number, w: number, h: number, points?: { x: number; y: number }[]) => ({
  x,
  y,
  w,
  h,
  color: "",
  points,
});

describe("levelSize", () => {
  test("a floor is the full canvas", () => {
    expect(levelSize([])).toEqual({ widthM: FLOOR_WIDTH_M, heightM: FLOOR_HEIGHT_M });
  });

  test("a room is its share of the floor, furniture its share of the room", () => {
    const room = shape(0.1, 0.1, 0.3, 0.35); // 9 m × 7 m
    const cabinet = shape(0, 0, 0.2, 0.05); // 1.8 m × 0.35 m
    const r = levelSize([room]);
    expect(r.widthM).toBeCloseTo(9);
    expect(r.heightM).toBeCloseTo(7);
    const c = levelSize([room, cabinet]);
    expect(c.widthM).toBeCloseTo(1.8);
    expect(c.heightM).toBeCloseTo(0.35);
  });

  test("a level not drawn on its parent starts again at floor size", () => {
    expect(levelSize([shape(0, 0, 0.5, 0.5), null])).toEqual({ widthM: FLOOR_WIDTH_M, heightM: FLOOR_HEIGHT_M });
  });
});

describe("gridFor", () => {
  test("keeps the floor at half-metre squares", () => {
    expect(gridFor(30, 20)).toMatchObject({ cellMeters: 0.5, cols: 60, rows: 40 });
  });

  test("uses 10 cm squares inside a living room", () => {
    expect(gridFor(9, 7)).toMatchObject({ cellMeters: 0.1, cols: 90, rows: 70 });
  });

  test("uses 2 cm squares inside a cabinet", () => {
    expect(gridFor(1.8, 0.4)).toMatchObject({ cellMeters: 0.02, cols: 90, rows: 20 });
  });
});

describe("outlineInOwnBox", () => {
  test("a rectangle fills its own box", () => {
    expect(outlineInOwnBox(shape(0.2, 0.2, 0.1, 0.1))).toEqual([
      { x: 0, y: 0 },
      { x: 1, y: 0 },
      { x: 1, y: 1 },
      { x: 0, y: 1 },
    ]);
  });

  test("a polygon is mapped into its bounding box", () => {
    const pts = [
      { x: 0.2, y: 0.2 },
      { x: 0.6, y: 0.2 },
      { x: 0.6, y: 0.4 },
      { x: 0.2, y: 0.6 },
    ];
    const out = outlineInOwnBox(shape(0.2, 0.2, 0.4, 0.4, pts));
    expect(out.map(p => [p.x, p.y].map(v => Math.round(v * 100) / 100))).toEqual([
      [0, 0],
      [1, 0],
      [1, 0.5],
      [0, 1],
    ]);
  });
});

test("formatLength", () => {
  expect(formatLength(0.5)).toBe("0.5 m");
  expect(formatLength(0.1)).toBe("10 cm");
  expect(formatLength(0.02)).toBe("2 cm");
});
