import type { FloormapShape } from "~~/lib/api/types/data-contracts";

/** A floor's canvas covers this much of the real world. */
export const FLOOR_WIDTH_M = 30;
export const FLOOR_HEIGHT_M = 20;

/** Grid sizes to choose from, largest first (metres per square). */
const CELL_SIZES = [0.5, 0.25, 0.1, 0.05, 0.02, 0.01];
/** Aim for at least this many squares along the long side, so furniture can be drawn precisely. */
const MIN_CELLS = 60;

export type LevelGrid = { widthM: number; heightM: number; cols: number; rows: number; cellMeters: number };

/**
 * Real size of a level's canvas. A floor is FLOOR_WIDTH_M × FLOOR_HEIGHT_M; a room (or furniture)
 * that is drawn on its parent's map gets a canvas that is exactly its own bounding box, so
 * whatever is drawn inside it lines up with its walls. `shapes` runs from just below the floor
 * down to this level; a level that is not drawn on its parent's map starts again at floor size.
 */
export function levelSize(shapes: (FloormapShape | null | undefined)[]): { widthM: number; heightM: number } {
  let widthM = FLOOR_WIDTH_M;
  let heightM = FLOOR_HEIGHT_M;
  for (const s of shapes) {
    if (s && s.w > 0 && s.h > 0) {
      widthM *= s.w;
      heightM *= s.h;
    } else {
      widthM = FLOOR_WIDTH_M;
      heightM = FLOOR_HEIGHT_M;
    }
  }
  return { widthM, heightM };
}

/** The coarsest grid that still gives MIN_CELLS squares along the long side. */
export function gridFor(widthM: number, heightM: number): LevelGrid {
  const long = Math.max(widthM, heightM);
  const cellMeters = CELL_SIZES.find(s => long / s >= MIN_CELLS - 1e-9) ?? CELL_SIZES[CELL_SIZES.length - 1]!;
  return {
    widthM,
    heightM,
    cellMeters,
    cols: Math.max(1, Math.round(widthM / cellMeters)),
    rows: Math.max(1, Math.round(heightM / cellMeters)),
  };
}

/** A shape's outline in its own bounding box (0–1), i.e. how it looks on its own canvas. */
export function outlineInOwnBox(s: FloormapShape): { x: number; y: number }[] {
  if (s.points && s.points.length >= 3 && s.w > 0 && s.h > 0) {
    return s.points.map(p => ({ x: (p.x - s.x) / s.w, y: (p.y - s.y) / s.h }));
  }
  return [
    { x: 0, y: 0 },
    { x: 1, y: 0 },
    { x: 1, y: 1 },
    { x: 0, y: 1 },
  ];
}

/** "0.5 m", "10 cm", "2 cm". */
export function formatLength(m: number): string {
  if (m >= 1) return `${Math.round(m * 10) / 10} m`;
  if (m >= 0.5) return `${m} m`;
  return `${Math.round(m * 100)} cm`;
}

const PALETTE = ["#dbeafe", "#dcfce7", "#fef3c7", "#fce7f3", "#ede9fe", "#ffedd5", "#ccfbf1", "#f1f5f9"];

/** A room's fill colour: its own colour if set, else one picked from its id so it never changes. */
export function roomColor(id: string, shape?: FloormapShape | null): string {
  if (shape?.color) return shape.color;
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return PALETTE[h % PALETTE.length]!;
}
