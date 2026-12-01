<script setup lang="ts">
  import type { FloormapShape } from "~~/lib/api/types/data-contracts";
  import { roomColor } from "~~/lib/floormap";

  export type MapRegion = {
    id: string;
    name: string;
    shape: FloormapShape;
    itemCount?: number;
    /** Cover photo, shown inside the box. */
    imageUrl?: string | null;
  };

  /** How a new room is drawn: drag a rectangle, or click its corners one by one. */
  export type DrawTool = "rect" | "poly";

  const props = withDefaults(
    defineProps<{
      regions: MapRegion[];
      editing?: boolean;
      /** Location being drawn: pressing on the canvas starts its shape. */
      placing?: { id: string; name: string } | null;
      tool?: DrawTool;
      highlightId?: string | null;
      selectedId?: string | null;
      /** Grid size in cells; every corner snaps to a grid line crossing. */
      cols?: number;
      rows?: number;
      /** Real-world size of one cell, used for the size and area labels. */
      cellMeters?: number;
      /**
       * Outline of the room this canvas is inside (0–1 of the canvas), drawn faded behind
       * everything so furniture can be placed against its walls.
       */
      backdrop?: { points: { x: number; y: number }[]; color?: string } | null;
    }>(),
    {
      cols: 60,
      rows: 40,
      cellMeters: 0.5,
      placing: null,
      tool: "rect",
      highlightId: null,
      selectedId: null,
      backdrop: null,
    }
  );

  const emit = defineEmits<{
    (e: "open", id: string): void;
    (e: "select", id: string | null): void;
    (e: "change", id: string, shape: FloormapShape): void;
  }>();

  // One cell is 20 user units; shapes are stored as 0–1 fractions of the canvas.
  const CELL = 20;
  const W = computed(() => props.cols * CELL);
  const H = computed(() => props.rows * CELL);
  const WALL = 6;

  const svg = ref<SVGSVGElement | null>(null);

  // ---- Geometry in grid cells -----------------------------------------------
  type Pt = { c: number; r: number };
  type Cells = { c0: number; r0: number; c1: number; r1: number };
  type Geo = { kind: "rect"; cells: Cells } | { kind: "poly"; pts: Pt[] };

  const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
  const samePt = (a: Pt, b: Pt) => a.c === b.c && a.r === b.r;

  function toGeo(s: FloormapShape): Geo {
    if (s.points && s.points.length >= 3) {
      return {
        kind: "poly",
        pts: s.points.map(p => ({ c: Math.round(p.x * props.cols), r: Math.round(p.y * props.rows) })),
      };
    }
    const c0 = Math.round(s.x * props.cols);
    const r0 = Math.round(s.y * props.rows);
    return {
      kind: "rect",
      cells: {
        c0,
        r0,
        c1: Math.max(c0 + 1, Math.round((s.x + s.w) * props.cols)),
        r1: Math.max(r0 + 1, Math.round((s.y + s.h) * props.rows)),
      },
    };
  }

  function corners(g: Geo): Pt[] {
    if (g.kind === "poly") return g.pts;
    const { c0, r0, c1, r1 } = g.cells;
    return [
      { c: c0, r: r0 },
      { c: c1, r: r0 },
      { c: c1, r: r1 },
      { c: c0, r: r1 },
    ];
  }

  function bbox(pts: Pt[]): Cells {
    return {
      c0: Math.min(...pts.map(p => p.c)),
      r0: Math.min(...pts.map(p => p.r)),
      c1: Math.max(...pts.map(p => p.c)),
      r1: Math.max(...pts.map(p => p.r)),
    };
  }

  function toShape(g: Geo, color?: string): FloormapShape {
    const r4 = (v: number) => Math.round(v * 10000) / 10000;
    const b = g.kind === "rect" ? g.cells : bbox(g.pts);
    const shape: FloormapShape = {
      x: r4(b.c0 / props.cols),
      y: r4(b.r0 / props.rows),
      w: r4((b.c1 - b.c0) / props.cols),
      h: r4((b.r1 - b.r0) / props.rows),
      color: color ?? "",
    };
    if (g.kind === "poly") {
      shape.points = g.pts.map(p => ({ x: r4(p.c / props.cols), y: r4(p.r / props.rows) }));
    }
    return shape;
  }

  /** Shoelace area in square cells. */
  function areaCells(pts: Pt[]) {
    let sum = 0;
    for (let i = 0; i < pts.length; i++) {
      const a = pts[i]!;
      const b = pts[(i + 1) % pts.length]!;
      sum += a.c * b.r - b.c * a.r;
    }
    return Math.abs(sum) / 2;
  }

  function inside(pts: Pt[], c: number, r: number) {
    let hit = false;
    for (let i = 0, j = pts.length - 1; i < pts.length; j = i++) {
      const a = pts[i]!;
      const b = pts[j]!;
      if (a.r > r !== b.r > r && c < ((b.c - a.c) * (r - a.r)) / (b.r - a.r) + a.c) hit = !hit;
    }
    return hit;
  }

  function distToSegment(c: number, r: number, a: Pt, b: Pt) {
    const dc = b.c - a.c;
    const dr = b.r - a.r;
    const len = dc * dc + dr * dr;
    const t = len ? clamp(((c - a.c) * dc + (r - a.r) * dr) / len, 0, 1) : 0;
    return Math.hypot(c - (a.c + t * dc), r - (a.r + t * dr));
  }

  /** Where to put the room's name: the spot deepest inside it (works for L-shapes). */
  function labelPoint(g: Geo): { c: number; r: number; room: number } {
    if (g.kind === "rect") {
      const { c0, r0, c1, r1 } = g.cells;
      return { c: (c0 + c1) / 2, r: (r0 + r1) / 2, room: Math.min(c1 - c0, r1 - r0) / 2 };
    }
    const b = bbox(g.pts);
    let best = { c: (b.c0 + b.c1) / 2, r: (b.r0 + b.r1) / 2, room: 0 };
    for (let c = b.c0 + 0.5; c < b.c1; c += 0.5) {
      for (let r = b.r0 + 0.5; r < b.r1; r += 0.5) {
        if (!inside(g.pts, c, r)) continue;
        let d = Infinity;
        for (let i = 0; i < g.pts.length; i++)
          d = Math.min(d, distToSegment(c, r, g.pts[i]!, g.pts[(i + 1) % g.pts.length]!));
        if (d > best.room) best = { c, r, room: d };
      }
    }
    return best;
  }

  // ---- Pointer ---------------------------------------------------------------
  /** Pointer position in (fractional) cells. */
  function pointerPos(ev: PointerEvent | MouseEvent) {
    const rect = svg.value!.getBoundingClientRect();
    // The viewBox has a wall-width margin on every side.
    const scale = rect.width / (W.value + WALL * 2);
    return {
      c: ((ev.clientX - rect.left) / scale - WALL) / CELL,
      r: ((ev.clientY - rect.top) / scale - WALL) / CELL,
    };
  }

  /** Nearest grid line crossing under the pointer. */
  function pointerCell(ev: PointerEvent | MouseEvent): Pt {
    const p = pointerPos(ev);
    return { c: clamp(Math.round(p.c), 0, props.cols), r: clamp(Math.round(p.r), 0, props.rows) };
  }

  function spanCells(a: Pt, b: Pt): Cells {
    return { c0: Math.min(a.c, b.c), r0: Math.min(a.r, b.r), c1: Math.max(a.c, b.c), r1: Math.max(a.r, b.r) };
  }

  type Drag =
    | { kind: "draw"; id: string; anchor: Pt; geo: Geo }
    | { kind: "move"; id: string; grab: Pt; start: Geo; geo: Geo }
    | { kind: "resize"; id: string; anchor: Pt; geo: Geo }
    | { kind: "vertex"; id: string; index: number; geo: Geo; changed: boolean };
  const drag = ref<Drag | null>(null);

  // Polygon being drawn corner by corner.
  const draft = ref<Pt[]>([]);
  const hover = ref<Pt | null>(null);

  watch(
    () => [props.placing?.id, props.tool, props.editing],
    () => {
      draft.value = [];
      hover.value = null;
    }
  );

  function finishDraft() {
    if (!props.placing || draft.value.length < 3 || areaCells(draft.value) <= 0) return;
    emit("change", props.placing.id, toShape({ kind: "poly", pts: draft.value }));
    draft.value = [];
    hover.value = null;
  }

  function onCanvasDown(ev: PointerEvent) {
    if (!props.editing) return;
    if (!props.placing) {
      emit("select", null);
      return;
    }
    const p = pointerCell(ev);
    if (props.tool === "poly") {
      const pts = draft.value;
      if (pts.length >= 3 && samePt(p, pts[0]!)) {
        finishDraft();
      } else if (!pts.length || !samePt(p, pts[pts.length - 1]!)) {
        draft.value = [...pts, p];
      }
      return;
    }
    svg.value!.setPointerCapture(ev.pointerId);
    drag.value = { kind: "draw", id: props.placing.id, anchor: p, geo: { kind: "rect", cells: spanCells(p, p) } };
  }

  function onRegionDown(ev: PointerEvent, r: MapRegion) {
    if (!props.editing) {
      emit("open", r.id);
      return;
    }
    ev.stopPropagation();
    // While placing a new room, a press anywhere starts drawing it, so rooms can share walls.
    if (props.placing) {
      onCanvasDown(ev);
      return;
    }
    emit("select", r.id);
    const geo = toGeo(r.shape);
    const p = pointerPos(ev);
    svg.value!.setPointerCapture(ev.pointerId);
    drag.value = { kind: "move", id: r.id, grab: p, start: geo, geo };
  }

  /** Rectangle corner: resize with the opposite corner fixed. */
  function onCornerDown(ev: PointerEvent, r: MapRegion, index: number) {
    ev.stopPropagation();
    if (props.placing) return onCanvasDown(ev);
    const g = toGeo(r.shape);
    svg.value!.setPointerCapture(ev.pointerId);
    if (g.kind === "rect") {
      const opposite = corners(g)[(index + 2) % 4]!;
      drag.value = { kind: "resize", id: r.id, anchor: opposite, geo: g };
    } else {
      drag.value = { kind: "vertex", id: r.id, index, geo: g, changed: false };
    }
  }

  /** Polygon edge midpoint: dragging it adds a new corner there. */
  function onMidDown(ev: PointerEvent, r: MapRegion, index: number) {
    ev.stopPropagation();
    if (props.placing) return onCanvasDown(ev);
    const g = toGeo(r.shape);
    if (g.kind !== "poly") return;
    const p = pointerCell(ev);
    const pts = [...g.pts];
    pts.splice(index + 1, 0, p);
    svg.value!.setPointerCapture(ev.pointerId);
    drag.value = { kind: "vertex", id: r.id, index: index + 1, geo: { kind: "poly", pts }, changed: true };
  }

  /** Double-click a polygon corner to remove it. */
  function onCornerDblClick(r: MapRegion, index: number) {
    const g = toGeo(r.shape);
    if (g.kind !== "poly" || g.pts.length <= 3) return;
    const pts = g.pts.filter((_, i) => i !== index);
    if (areaCells(pts) > 0) emit("change", r.id, toShape({ kind: "poly", pts }, r.shape.color));
  }

  // Pointer capture sends the double-click to the canvas, not the handle, so find the corner here.
  function onDblClick(ev: MouseEvent) {
    if (!props.editing) return;
    if (props.placing) {
      if (props.tool === "poly") finishDraft();
      return;
    }
    const r = props.regions.find(x => x.id === props.selectedId);
    if (!r) return;
    const g = toGeo(r.shape);
    if (g.kind !== "poly") return;
    const p = pointerPos(ev);
    const index = g.pts.findIndex(q => Math.hypot(q.c - p.c, q.r - p.r) < 0.8);
    if (index >= 0) onCornerDblClick(r, index);
  }

  function onMove(ev: PointerEvent) {
    if (props.editing && props.placing && props.tool === "poly") hover.value = pointerCell(ev);
    const d = drag.value;
    if (!d) return;
    if (d.kind === "move") {
      const p = pointerPos(ev);
      const b = bbox(corners(d.start));
      const dc = clamp(Math.round(p.c - d.grab.c), -b.c0, props.cols - b.c1);
      const dr = clamp(Math.round(p.r - d.grab.r), -b.r0, props.rows - b.r1);
      d.geo =
        d.start.kind === "rect"
          ? { kind: "rect", cells: { c0: b.c0 + dc, r0: b.r0 + dr, c1: b.c1 + dc, r1: b.r1 + dr } }
          : { kind: "poly", pts: d.start.pts.map(q => ({ c: q.c + dc, r: q.r + dr })) };
      return;
    }
    if (d.kind === "vertex" && d.geo.kind === "poly") {
      const p = pointerCell(ev);
      if (!samePt(p, d.geo.pts[d.index]!)) {
        const pts = [...d.geo.pts];
        pts[d.index] = p;
        d.geo = { kind: "poly", pts };
        d.changed = true;
      }
      return;
    }
    if (d.kind === "draw" || d.kind === "resize") {
      d.geo = { kind: "rect", cells: spanCells(d.anchor, pointerCell(ev)) };
    }
  }

  function onUp() {
    const d = drag.value;
    drag.value = null;
    if (!d) return;
    const pts = corners(d.geo);
    const b = bbox(pts);
    if (b.c1 - b.c0 < 1 || b.r1 - b.r0 < 1 || areaCells(pts) <= 0) return; // a click, or a flat shape
    if (d.kind === "vertex" && !d.changed) return;
    const orig = props.regions.find(r => r.id === d.id);
    const next = toShape(d.geo, orig?.shape.color);
    // A press that changed nothing is not worth a save.
    if (orig && JSON.stringify(next) === JSON.stringify(toShape(toGeo(orig.shape), orig.shape.color))) return;
    emit("change", d.id, next);
  }

  function onKey(ev: KeyboardEvent) {
    if (!draft.value.length) return;
    const target = ev.target as HTMLElement | null;
    if (target && ["INPUT", "TEXTAREA"].includes(target.tagName)) return;
    if (ev.key === "Escape") {
      draft.value = [];
    } else if (ev.key === "Backspace") {
      ev.preventDefault();
      draft.value = draft.value.slice(0, -1);
    } else if (ev.key === "Enter") {
      finishDraft();
    }
  }
  onMounted(() => window.addEventListener("keydown", onKey));
  onBeforeUnmount(() => window.removeEventListener("keydown", onKey));

  // ---- Rendering helpers -----------------------------------------------------
  const rooms = computed(() =>
    props.regions.map(r => {
      const geo = drag.value && drag.value.id === r.id && drag.value.kind !== "draw" ? drag.value.geo : toGeo(r.shape);
      const pts = corners(geo);
      return { ...r, geo, pts, label: labelPoint(geo), area: areaCells(pts) };
    })
  );
  const drawingRect = computed(() => (drag.value?.kind === "draw" ? corners(drag.value.geo) : null));

  const toPoints = (pts: Pt[]) => pts.map(p => `${p.c * CELL},${p.r * CELL}`).join(" ");

  const colorFor = (r: MapRegion) => roomColor(r.id, r.shape);

  const fmt = (v: number) => (Math.round(v * 10) / 10).toString();
  const meters = (cells: number) => `${fmt(cells * props.cellMeters)} m`;
  const areaLabel = (cells2: number) => `${fmt(cells2 * props.cellMeters * props.cellMeters)} m²`;
  function sizeLabel(pts: Pt[]) {
    const b = bbox(pts);
    return `${fmt((b.c1 - b.c0) * props.cellMeters)} × ${fmt((b.r1 - b.r0) * props.cellMeters)} m`;
  }

  // Font size follows the room so small cupboards stay legible.
  const labelSize = (room: number) => clamp((room * 2 * CELL) / 4, 12, 30);

  const backdropPoints = computed(() =>
    props.backdrop ? props.backdrop.points.map(p => `${p.x * W.value},${p.y * H.value}`).join(" ") : ""
  );
  // Everything outside the room's walls, shaded so it reads as "not part of this room".
  const outsidePath = computed(() => {
    if (!props.backdrop) return "";
    const ring = props.backdrop.points.map((p, i) => `${i ? "L" : "M"} ${p.x * W.value} ${p.y * H.value}`).join(" ");
    return `M 0 0 H ${W.value} V ${H.value} H 0 Z ${ring} Z`;
  });

  const draftLast = computed(() => draft.value[draft.value.length - 1] ?? null);
  const closing = computed(
    () => draft.value.length >= 3 && hover.value !== null && samePt(hover.value, draft.value[0]!)
  );
</script>

<template>
  <!-- Never taller than ~65% of the screen: tall or square levels (a cabinet) shrink in width instead. -->
  <div
    class="relative mx-auto w-full self-start overflow-hidden rounded-lg border bg-white dark:bg-zinc-900"
    :style="{ maxWidth: `calc(65vh * ${(W + WALL * 2) / (H + WALL * 2)})` }"
  >
    <svg
      ref="svg"
      :viewBox="`${-WALL} ${-WALL} ${W + WALL * 2} ${H + WALL * 2}`"
      class="block w-full touch-none select-none"
      :class="{ 'cursor-crosshair': editing && placing }"
      @pointerdown="onCanvasDown"
      @pointermove="onMove"
      @pointerup="onUp"
      @pointercancel="onUp"
      @pointerleave="hover = null"
      @dblclick="onDblClick"
    >
      <defs>
        <pattern id="floormap-minor" :width="CELL" :height="CELL" patternUnits="userSpaceOnUse">
          <path :d="`M ${CELL} 0 L 0 0 0 ${CELL}`" fill="none" stroke="#94a3b8" stroke-opacity="0.3" stroke-width="1" />
        </pattern>
        <pattern id="floormap-major" :width="CELL * 5" :height="CELL * 5" patternUnits="userSpaceOnUse">
          <rect :width="CELL * 5" :height="CELL * 5" fill="url(#floormap-minor)" />
          <path
            :d="`M ${CELL * 5} 0 L 0 0 0 ${CELL * 5}`"
            fill="none"
            stroke="#64748b"
            stroke-opacity="0.45"
            stroke-width="1.5"
          />
        </pattern>
      </defs>
      <rect :width="W" :height="H" fill="url(#floormap-major)" />
      <rect :width="W" :height="H" fill="none" stroke="#64748b" stroke-opacity="0.5" stroke-width="1.5" />

      <!-- The room we are inside: faded floor and walls, outside area shaded -->
      <g v-if="backdrop" class="pointer-events-none">
        <path :d="outsidePath" fill="#94a3b8" fill-opacity="0.35" fill-rule="evenodd" />
        <polygon
          :points="backdropPoints"
          :fill="backdrop.color || '#e2e8f0'"
          fill-opacity="0.35"
          stroke="#334155"
          stroke-opacity="0.35"
          :stroke-width="WALL * 2"
          stroke-linejoin="miter"
        />
      </g>

      <g v-for="r in rooms" :key="r.id">
        <polygon
          :points="toPoints(r.pts)"
          :fill="colorFor(r)"
          :fill-opacity="highlightId && highlightId !== r.id ? 0.35 : 0.9"
          :stroke="highlightId === r.id ? '#ef4444' : selectedId === r.id ? '#2563eb' : '#334155'"
          :stroke-width="highlightId === r.id || selectedId === r.id ? WALL + 2 : WALL"
          stroke-linejoin="miter"
          :class="[editing ? 'cursor-move' : 'cursor-pointer', highlightId === r.id ? 'animate-pulse' : '']"
          @pointerdown="onRegionDown($event, r)"
        >
          <title>{{ r.name }}</title>
        </polygon>
        <template v-if="r.imageUrl">
          <clipPath :id="`floormap-clip-${r.id}`">
            <polygon :points="toPoints(r.pts)" />
          </clipPath>
          <image
            :href="r.imageUrl"
            :x="bbox(r.pts).c0 * CELL"
            :y="bbox(r.pts).r0 * CELL"
            :width="(bbox(r.pts).c1 - bbox(r.pts).c0) * CELL"
            :height="(bbox(r.pts).r1 - bbox(r.pts).r0) * CELL"
            preserveAspectRatio="xMidYMid slice"
            :clip-path="`url(#floormap-clip-${r.id})`"
            :opacity="highlightId && highlightId !== r.id ? 0.35 : 0.9"
            class="pointer-events-none"
          />
          <!-- Walls again on top of the photo -->
          <polygon
            :points="toPoints(r.pts)"
            fill="none"
            :stroke="highlightId === r.id ? '#ef4444' : selectedId === r.id ? '#2563eb' : '#334155'"
            :stroke-width="highlightId === r.id || selectedId === r.id ? WALL + 2 : WALL"
            class="pointer-events-none"
          />
        </template>
        <text
          :x="r.label.c * CELL"
          :y="r.label.r * CELL - labelSize(r.label.room) * 0.35"
          text-anchor="middle"
          dominant-baseline="middle"
          :font-size="labelSize(r.label.room)"
          font-weight="600"
          fill="#0f172a"
          :stroke="r.imageUrl ? '#ffffff' : 'none'"
          :stroke-width="labelSize(r.label.room) * 0.25"
          paint-order="stroke"
          class="pointer-events-none"
        >
          {{ r.name }}
        </text>
        <text
          :x="r.label.c * CELL"
          :y="r.label.r * CELL + labelSize(r.label.room) * 0.7"
          text-anchor="middle"
          dominant-baseline="middle"
          :font-size="labelSize(r.label.room) * 0.6"
          fill="#475569"
          :stroke="r.imageUrl ? '#ffffff' : 'none'"
          :stroke-width="labelSize(r.label.room) * 0.15"
          paint-order="stroke"
          class="pointer-events-none"
        >
          {{ drag && drag.id === r.id && r.geo.kind === "rect" ? sizeLabel(r.pts) : areaLabel(r.area)
          }}{{ r.itemCount && !(drag && drag.id === r.id) ? ` · ${r.itemCount}` : "" }}
        </text>

        <!-- Handles: corners (resize / move a corner) and, for polygons, edge midpoints (add a corner) -->
        <template v-if="editing && !placing && selectedId === r.id">
          <template v-if="r.geo.kind === 'poly'">
            <circle
              v-for="(p, i) in r.pts"
              :key="`m${i}`"
              :cx="((p.c + r.pts[(i + 1) % r.pts.length]!.c) / 2) * CELL"
              :cy="((p.r + r.pts[(i + 1) % r.pts.length]!.r) / 2) * CELL"
              r="7"
              fill="#2563eb"
              fill-opacity="0.35"
              stroke="#2563eb"
              stroke-width="2"
              class="cursor-copy"
              @pointerdown="onMidDown($event, r, i)"
            />
          </template>
          <rect
            v-for="(p, i) in r.pts"
            :key="`c${i}`"
            :x="p.c * CELL - 9"
            :y="p.r * CELL - 9"
            width="18"
            height="18"
            rx="3"
            fill="#ffffff"
            stroke="#2563eb"
            stroke-width="3"
            :class="r.geo.kind === 'poly' ? 'cursor-grab' : i % 2 === 0 ? 'cursor-nwse-resize' : 'cursor-nesw-resize'"
            @pointerdown="onCornerDown($event, r, i)"
          />
        </template>
      </g>

      <!-- Rectangle being dragged out -->
      <g v-if="drawingRect && placing">
        <polygon
          :points="toPoints(drawingRect)"
          fill="#2563eb"
          fill-opacity="0.12"
          stroke="#2563eb"
          :stroke-width="WALL"
          stroke-dasharray="14 8"
        />
        <text
          v-if="areaCells(drawingRect) > 0"
          :x="((drawingRect[0]!.c + drawingRect[2]!.c) / 2) * CELL"
          :y="((drawingRect[0]!.r + drawingRect[2]!.r) / 2) * CELL"
          text-anchor="middle"
          dominant-baseline="middle"
          font-size="22"
          font-weight="600"
          fill="#1d4ed8"
          class="pointer-events-none"
        >
          {{ sizeLabel(drawingRect) }}
        </text>
      </g>

      <!-- Polygon being drawn corner by corner -->
      <g v-if="editing && placing && tool === 'poly'" class="pointer-events-none">
        <polygon
          v-if="draft.length >= 2"
          :points="toPoints(hover && !closing ? [...draft, hover] : draft)"
          fill="#2563eb"
          fill-opacity="0.1"
          stroke="none"
        />
        <polyline
          v-if="draft.length"
          :points="toPoints(hover ? [...draft, hover] : draft)"
          fill="none"
          stroke="#2563eb"
          :stroke-width="WALL"
          stroke-linejoin="miter"
          stroke-dasharray="14 8"
        />
        <circle
          v-for="(p, i) in draft"
          :key="i"
          :cx="p.c * CELL"
          :cy="p.r * CELL"
          :r="i === 0 ? (closing ? 13 : 9) : 6"
          :fill="i === 0 ? '#ffffff' : '#2563eb'"
          stroke="#2563eb"
          stroke-width="3"
        />
        <circle v-if="hover && !closing" :cx="hover.c * CELL" :cy="hover.r * CELL" r="5" fill="#2563eb" />
        <text
          v-if="hover && draftLast && !samePt(hover, draftLast)"
          :x="((hover.c + draftLast.c) / 2) * CELL"
          :y="((hover.r + draftLast.r) / 2) * CELL - 14"
          text-anchor="middle"
          font-size="20"
          font-weight="600"
          fill="#1d4ed8"
          stroke="#ffffff"
          stroke-width="4"
          paint-order="stroke"
        >
          {{ meters(Math.hypot(hover.c - draftLast.c, hover.r - draftLast.r)) }}
        </text>
      </g>
    </svg>
    <slot />
  </div>
</template>
