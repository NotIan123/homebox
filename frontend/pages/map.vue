<script setup lang="ts">
  import { useI18n } from "vue-i18n";
  import { toast } from "@/components/ui/sonner";
  import { Button } from "@/components/ui/button";
  import { Badge } from "@/components/ui/badge";
  import { Input } from "@/components/ui/input";
  import {
    Breadcrumb,
    BreadcrumbItem,
    BreadcrumbLink,
    BreadcrumbList,
    BreadcrumbPage,
    BreadcrumbSeparator,
  } from "@/components/ui/breadcrumb";
  import BaseContainer from "@/components/Base/Container.vue";
  import BaseSectionHeader from "@/components/Base/SectionHeader.vue";
  import BaseCard from "@/components/Base/Card.vue";
  import FloorMap, { type DrawTool, type MapRegion } from "~/components/Location/FloorMap.vue";
  import type { EntityPath, EntitySummary, FloormapShape } from "~~/lib/api/types/data-contracts";
  import { AttachmentTypes } from "~~/lib/api/types/non-generated";
  import { formatLength, gridFor, levelSize, outlineInOwnBox, roomColor } from "~~/lib/floormap";
  import MdiPencil from "~icons/mdi/pencil";
  import MdiCheck from "~icons/mdi/check";
  import MdiMagnify from "~icons/mdi/magnify";
  import MdiClose from "~icons/mdi/close";
  import MdiDelete from "~icons/mdi/delete-outline";
  import MdiOpenInNew from "~icons/mdi/open-in-new";
  import MdiMapMarker from "~icons/mdi/map-marker";
  import MdiPlus from "~icons/mdi/plus";
  import MdiCamera from "~icons/mdi/camera";
  import MdiSquareOutline from "~icons/mdi/square-outline";
  import MdiVectorPolygon from "~icons/mdi/vector-polygon";

  definePageMeta({
    middleware: ["auth"],
  });

  const { t } = useI18n();
  useHead({ title: "HomeBox | " + t("map.title") });

  const api = useUserApi();
  const route = useRoute();
  const router = useRouter();

  // ?at=<location id> is the level being shown (none = top level of the home);
  // ?find=<entity id> highlights the way to that entity.
  const atId = computed(() => (route.query.at as string) || null);
  const findId = computed(() => (route.query.find as string) || null);

  function go(query: { at?: string | null; find?: string | null }) {
    const next: Record<string, string> = {};
    const at = "at" in query ? query.at : atId.value;
    const find = "find" in query ? query.find : findId.value;
    if (at) next.at = at;
    if (find) next.find = find;
    router.push({ path: "/map", query: next });
  }

  // ---- Floors ---------------------------------------------------------------
  // Top-level locations are the floors (1楼, 2楼, …); each floor has its own plan.
  const { data: floors, refresh: refreshFloors } = useAsyncData("map-floors", async () => {
    const { data, error } = await api.items.getLocations({ filterChildren: true });
    if (error) return [] as EntitySummary[];
    return [...data].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
  });

  const { data: entityTypes } = useAsyncData("map-entity-types", async () => {
    const { data } = await api.entityTypes.getAll();
    return data ?? [];
  });
  const locationTypeId = computed(() => entityTypes.value?.find(t => t.isLocation)?.id ?? null);
  const itemTypeId = computed(() => entityTypes.value?.find(t => !t.isLocation)?.id ?? null);

  // ---- Current level ------------------------------------------------------
  const { data: level, refresh: refreshLevel } = useAsyncData(
    () => "map-level-" + (atId.value ?? "root"),
    async () => {
      if (!atId.value) return { name: "", children: [] as EntitySummary[] };
      const { data, error } = await api.items.getLocation(atId.value);
      if (error || !data) {
        toast.error(t("locations.toast.failed_load_location"));
        return { name: "", children: [] as EntitySummary[] };
      }
      return { name: data.name, children: data.children ?? [] };
    },
    { watch: [atId] }
  );

  const { data: path } = useAsyncData(
    () => "map-path-" + (atId.value ?? "root"),
    async () => {
      if (!atId.value) return [] as EntityPath[];
      const { data } = await api.items.fullpath(atId.value);
      return data ?? [];
    },
    { watch: [atId] }
  );

  const { data: items, refresh: refreshItems } = useAsyncData(
    () => "map-items-" + (atId.value ?? "root"),
    async () => {
      if (!atId.value) return [] as EntitySummary[];
      const { data } = await api.items.getAll({ parentIds: [atId.value], pageSize: 200 });
      return data?.items ?? [];
    },
    { watch: [atId] }
  );

  // ---- This level's canvas ----------------------------------------------------
  // Inside a room the canvas is the room itself (its bounding box), with a finer grid,
  // and the room's outline drawn faded behind the furniture.
  const { data: frame } = useAsyncData(
    () => "map-frame-" + (atId.value ?? "root"),
    async () => {
      if (!atId.value) return { shapes: [] as (FloormapShape | null)[] };
      const { data: p } = await api.items.fullpath(atId.value);
      // Everything below the floor, down to this level.
      const below = (p ?? []).slice(1);
      const shapes = await Promise.all(below.map(async e => (await api.items.get(e.id)).data?.mapShape ?? null));
      return { shapes };
    },
    { watch: [atId] }
  );

  const grid = computed(() => {
    const { widthM, heightM } = levelSize(frame.value?.shapes ?? []);
    return gridFor(widthM, heightM);
  });

  const backdrop = computed(() => {
    const own = frame.value?.shapes[frame.value.shapes.length - 1];
    if (!atId.value || !own) return null;
    return { points: outlineInOwnBox(own), color: roomColor(atId.value, own) };
  });

  /** Below floor level, what gets drawn is furniture rather than rooms. */
  const insideRoom = computed(() => (path.value?.length ?? 0) >= 2);

  // Local copy of shapes so edits show at once, before the save returns.
  // Everything that can sit on this level's map: places (rooms, furniture) and items
  // (photo boxes). Items open their item page; places open their own map.
  const mapChildren = computed(() => [...(level.value?.children ?? []), ...(items.value ?? [])]);
  const itemIds = computed(() => new Set((items.value ?? []).map(i => i.id)));

  const shapes = ref<Record<string, FloormapShape | null>>({});
  watch(
    mapChildren,
    all => {
      shapes.value = Object.fromEntries(all.map(c => [c.id, c.mapShape ?? null]));
    },
    { immediate: true }
  );

  function openRegion(id: string) {
    if (itemIds.value.has(id)) navigateTo(`/item/${id}`);
    else go({ at: id });
  }

  const regions = computed<MapRegion[]>(() =>
    mapChildren.value
      .filter(c => shapes.value[c.id])
      .map(c => {
        const photoId = c.thumbnailId ?? c.imageId;
        return {
          id: c.id,
          name: c.name,
          shape: shapes.value[c.id]!,
          itemCount: c.itemCount,
          imageUrl: photoId ? api.authURL(`/entities/${c.id}/attachments/${photoId}`) : null,
        };
      })
  );
  const unplaced = computed(() => (level.value?.children ?? []).filter(c => !shapes.value[c.id]));

  // ---- Editing ------------------------------------------------------------
  const editing = ref(false);
  const placing = ref<{ id: string; name: string } | null>(null);
  const selectedId = ref<string | null>(null);
  const selected = computed(() => mapChildren.value.find(c => c.id === selectedId.value) ?? null);
  const selectedShape = computed(() => (selectedId.value ? (shapes.value[selectedId.value] ?? null) : null));
  const tool = ref<DrawTool>("rect");

  /** Turn a rectangle into a 4-corner polygon so its corners can be moved one by one. */
  function toPolygon(id: string) {
    const s = shapes.value[id];
    if (!s) return;
    save(id, {
      ...s,
      points: [
        { x: s.x, y: s.y },
        { x: s.x + s.w, y: s.y },
        { x: s.x + s.w, y: s.y + s.h },
        { x: s.x, y: s.y + s.h },
      ],
    });
  }

  /** Back to a plain rectangle covering the same area as the polygon's outer edges. */
  function toRectangle(id: string) {
    const s = shapes.value[id];
    if (!s) return;
    save(id, { x: s.x, y: s.y, w: s.w, h: s.h, color: s.color ?? "" });
  }

  watch(atId, () => {
    placing.value = null;
    selectedId.value = null;
    if (creating.value === "room") creating.value = null;
  });

  async function save(id: string, shape: FloormapShape | null) {
    const before = shapes.value[id] ?? null;
    shapes.value = { ...shapes.value, [id]: shape };
    const { error } = await api.items.setMapShape(id, shape);
    if (error) {
      shapes.value = { ...shapes.value, [id]: before };
      toast.error(t("map.save_failed"));
    }
  }

  async function onChange(id: string, shape: FloormapShape) {
    await save(id, shape);
    if (placing.value?.id === id) {
      placing.value = null;
      selectedId.value = id;
    }
  }

  function toggleEditing() {
    editing.value = !editing.value;
    placing.value = null;
    selectedId.value = null;
    if (!editing.value) {
      refreshLevel();
      refreshItems();
    }
  }

  // ---- Find an item -------------------------------------------------------
  const query = ref("");
  const results = ref<EntitySummary[]>([]);
  let searchTimer: ReturnType<typeof setTimeout> | undefined;
  watch(query, q => {
    clearTimeout(searchTimer);
    if (!q.trim()) {
      results.value = [];
      return;
    }
    searchTimer = setTimeout(async () => {
      const { data } = await api.items.getAll({ q, pageSize: 8 });
      results.value = data?.items ?? [];
    }, 250);
  });

  const { data: findPath } = useAsyncData(
    () => "map-find-" + (findId.value ?? "none"),
    async () => {
      if (!findId.value) return [] as EntityPath[];
      const { data } = await api.items.fullpath(findId.value);
      return data ?? [];
    },
    { watch: [findId] }
  );
  const found = computed(() => findPath.value?.[findPath.value.length - 1] ?? null);

  function pickResult(e: EntitySummary) {
    query.value = "";
    results.value = [];
    go({ at: null, find: e.id });
  }

  // With no level chosen, open the floor holding the found item, else the first floor.
  watchEffect(() => {
    if (atId.value || !floors.value?.length) return;
    const target = findPath.value?.[0]?.id ?? floors.value[0]!.id;
    router.replace({ path: "/map", query: { at: target, ...(findId.value ? { find: findId.value } : {}) } });
  });

  const currentFloorId = computed(() => path.value?.[0]?.id ?? null);

  // ---- Creating floors and rooms -------------------------------------------
  const creating = ref<"floor" | "room" | "photo" | null>(null);

  // ---- Add by photo ---------------------------------------------------------
  // Take (or pick) a photo, name it, and it becomes a box on this level's map with the photo inside.
  const photoInput = ref<HTMLInputElement | null>(null);
  const pendingPhoto = ref<File | null>(null);
  const pendingPreview = ref<string | null>(null);

  function clearPhoto() {
    if (pendingPreview.value) URL.revokeObjectURL(pendingPreview.value);
    pendingPhoto.value = null;
    pendingPreview.value = null;
  }

  function onPhotoPicked(ev: Event) {
    const input = ev.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file) return;
    clearPhoto();
    pendingPhoto.value = file;
    pendingPreview.value = URL.createObjectURL(file);
    startCreate("photo");
  }

  function cancelCreate() {
    creating.value = null;
    clearPhoto();
  }
  onBeforeUnmount(clearPhoto);

  /** A square about a quarter of the canvas, in the middle, snapped to the grid. */
  function defaultBox(): FloormapShape {
    const { cols, rows } = grid.value;
    const side = Math.max(2, Math.round(Math.min(cols, rows) / 4));
    const c0 = Math.round((cols - side) / 2);
    const r0 = Math.round((rows - side) / 2);
    const r4 = (v: number) => Math.round(v * 10000) / 10000;
    return { x: r4(c0 / cols), y: r4(r0 / rows), w: r4(side / cols), h: r4(side / rows), color: "" };
  }
  const newName = ref("");

  function startCreate(kind: "floor" | "room" | "photo") {
    creating.value = kind;
    newName.value = "";
    nextTick(() => document.querySelector<HTMLInputElement>("[data-map-new-name]")?.focus());
  }

  /** "Add from photo": a new item in this place, with the photo as its picture and a box on the map. */
  async function createPhotoItem(name: string) {
    if (!itemTypeId.value || !atId.value) {
      toast.error(t("map.save_failed"));
      return;
    }
    const { data, error } = await api.items.create({
      name,
      description: "",
      quantity: 1,
      parentId: atId.value,
      entityTypeId: itemTypeId.value,
      tagIds: [],
    });
    if (error || !data) {
      toast.error(t("map.save_failed"));
      return;
    }
    creating.value = null;
    const file = pendingPhoto.value;
    clearPhoto();
    if (file) {
      const up = await api.items.attachments.add(data.id, file, file.name, AttachmentTypes.Photo, true);
      if (up.error) toast.error(t("map.photo_failed"));
    }
    // Put it straight on the map; it can be moved and resized from there.
    await save(data.id, defaultBox());
    await refreshItems();
    // Thumbnails (and HEIC conversion) are made in the background; look again shortly.
    setTimeout(() => refreshItems(), 3000);
    placing.value = null;
    selectedId.value = data.id;
  }

  async function submitCreate() {
    const name = newName.value.trim();
    const kind = creating.value;
    if (!name || !kind) return;
    if (kind === "photo") return createPhotoItem(name);
    if (!locationTypeId.value) {
      toast.error(t("map.save_failed"));
      return;
    }
    const parentId = kind === "floor" ? null : atId.value;
    const { data, error } = await api.items.createLocation({
      name,
      description: "",
      quantity: 1,
      parentId,
      entityTypeId: locationTypeId.value,
      tagIds: [],
    });
    if (error || !data) {
      toast.error(t("map.save_failed"));
      return;
    }
    creating.value = null;
    if (kind === "floor") {
      await refreshFloors();
      editing.value = true;
      go({ at: data.id });
    } else {
      await refreshLevel();
      placing.value = { id: data.id, name: data.name };
      selectedId.value = null;
    }
  }

  // The region on this level that leads towards the found entity.
  const highlightId = computed(() => {
    const ids = new Set((findPath.value ?? []).map(p => p.id));
    return regions.value.find(r => ids.has(r.id))?.id ?? null;
  });
</script>

<template>
  <BaseContainer class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <BaseSectionHeader>{{ $t("map.title") }}</BaseSectionHeader>
      <div class="flex items-center gap-2">
        <div class="relative">
          <MdiMagnify class="absolute left-2 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input v-model="query" :placeholder="$t('map.find_placeholder')" class="w-48 pl-8 sm:w-64" />
          <div
            v-if="results.length"
            class="absolute right-0 z-20 mt-1 w-full overflow-hidden rounded-md border bg-popover shadow-md"
          >
            <button
              v-for="r in results"
              :key="r.id"
              class="block w-full truncate px-3 py-2 text-left text-sm hover:bg-accent"
              @click="pickResult(r)"
            >
              {{ r.name }}
            </button>
          </div>
        </div>
        <Button :variant="editing ? 'default' : 'outline'" @click="toggleEditing">
          <MdiCheck v-if="editing" class="mr-1" />
          <MdiPencil v-else class="mr-1" />
          {{ editing ? $t("map.done") : $t("map.edit") }}
        </Button>
      </div>
    </div>

    <!-- Where the found item lives -->
    <div
      v-if="found"
      class="flex flex-wrap items-center gap-2 rounded-md border border-red-300 bg-red-50 px-3 py-2 text-sm dark:bg-red-950/30"
    >
      <MdiMapMarker class="text-red-500" />
      <span>{{ $t("map.found_in", { name: found.name }) }}</span>
      <template v-for="(p, i) in findPath!.slice(0, -1)" :key="p.id">
        <span v-if="i > 0" class="text-muted-foreground">›</span>
        <button class="font-medium underline-offset-2 hover:underline" @click="go({ at: p.id })">{{ p.name }}</button>
      </template>
      <Button size="sm" variant="ghost" class="ml-auto" @click="go({ find: null })">
        <MdiClose class="mr-1" /> {{ $t("map.clear_find") }}
      </Button>
    </div>

    <!-- Floor tabs -->
    <div class="flex flex-wrap items-center gap-2">
      <Button
        v-for="f in floors ?? []"
        :key="f.id"
        size="sm"
        :variant="f.id === currentFloorId ? 'default' : 'outline'"
        :class="{ 'ring-2 ring-red-400': findPath?.[0]?.id === f.id && f.id !== currentFloorId }"
        @click="go({ at: f.id })"
      >
        {{ f.name }}
      </Button>
      <form v-if="creating === 'floor'" class="flex items-center gap-2" @submit.prevent="submitCreate">
        <Input v-model="newName" :placeholder="$t('map.new_floor_placeholder')" class="h-9 w-36" data-map-new-name />
        <Button size="sm" type="submit">{{ $t("map.create") }}</Button>
        <Button size="sm" variant="ghost" type="button" @click="creating = null">{{ $t("map.cancel") }}</Button>
      </form>
      <Button v-else size="sm" variant="ghost" @click="startCreate('floor')">
        <MdiPlus class="mr-1" /> {{ $t("map.add_floor") }}
      </Button>
      <span class="ml-auto text-xs text-muted-foreground">{{
        $t("map.grid_hint", { size: formatLength(grid.cellMeters) })
      }}</span>
    </div>

    <!-- Path inside the floor -->
    <Breadcrumb v-if="(path?.length ?? 0) > 1">
      <BreadcrumbList>
        <template v-for="(p, i) in path ?? []" :key="p.id">
          <BreadcrumbSeparator v-if="i > 0" />
          <BreadcrumbItem>
            <BreadcrumbPage v-if="i === (path?.length ?? 0) - 1">{{ p.name }}</BreadcrumbPage>
            <BreadcrumbLink v-else class="cursor-pointer" @click="go({ at: p.id })">{{ p.name }}</BreadcrumbLink>
          </BreadcrumbItem>
        </template>
      </BreadcrumbList>
    </Breadcrumb>

    <p v-if="floors && !floors.length" class="rounded-md border border-dashed p-6 text-center text-muted-foreground">
      {{ $t("map.no_floors") }}
    </p>

    <div v-if="atId" class="grid gap-4 xl:grid-cols-[1fr_18rem]">
      <div class="flex min-w-0 flex-col gap-2">
        <FloorMap
          :regions="regions"
          :editing="editing"
          :placing="placing"
          :tool="tool"
          :cols="grid.cols"
          :rows="grid.rows"
          :cell-meters="grid.cellMeters"
          :backdrop="backdrop"
          :highlight-id="highlightId"
          :selected-id="selectedId"
          @open="openRegion"
          @select="id => (selectedId = id)"
          @change="onChange"
        >
          <template #toolbar>
            <template v-if="editing">
              <div class="inline-flex shrink-0 gap-0.5 rounded-md bg-muted p-0.5" role="group">
                <Button
                  size="sm"
                  class="h-8"
                  :variant="tool === 'rect' ? 'default' : 'ghost'"
                  :aria-pressed="tool === 'rect'"
                  @click="tool = 'rect'"
                >
                  <MdiSquareOutline class="mr-1" /> {{ $t("map.tool_rect") }}
                </Button>
                <Button
                  size="sm"
                  class="h-8"
                  :variant="tool === 'poly' ? 'default' : 'ghost'"
                  :aria-pressed="tool === 'poly'"
                  @click="tool = 'poly'"
                >
                  <MdiVectorPolygon class="mr-1" /> {{ $t("map.tool_poly") }}
                </Button>
              </div>
              <span
                class="min-w-0 flex-1 text-sm"
                :class="placing ? 'font-medium text-primary' : 'text-muted-foreground'"
              >
                {{
                  placing
                    ? $t(tool === "poly" ? "map.drawing_poly" : "map.drawing", { name: placing.name })
                    : $t("map.unplaced_hint")
                }}
              </span>
            </template>
            <span v-else class="text-sm text-muted-foreground">{{ $t("map.zoom_hint") }}</span>
          </template>
        </FloorMap>
        <p v-if="!regions.length && !editing" class="text-center text-sm text-muted-foreground">
          {{ level?.children.length ? $t("map.empty") : $t(insideRoom ? "map.no_furniture" : "map.no_children") }}
        </p>
      </div>

      <div class="flex flex-col gap-4">
        <!-- Edit panel -->
        <BaseCard v-if="editing">
          <template #title>{{ $t("map.unplaced") }}</template>
          <div class="flex flex-col gap-2 p-4 pt-0">
            <p v-if="level?.children.length && !unplaced.length" class="text-sm text-muted-foreground">
              {{ $t("map.all_placed") }}
            </p>
            <!-- Add by photo -->
            <input
              ref="photoInput"
              type="file"
              accept="image/*"
              capture="environment"
              class="hidden"
              @change="onPhotoPicked"
            />
            <form v-if="creating === 'photo'" class="flex flex-col gap-2" @submit.prevent="submitCreate">
              <img v-if="pendingPreview" :src="pendingPreview" alt="" class="h-32 w-full rounded-md object-cover" />
              <Input v-model="newName" :placeholder="$t('map.photo_name_placeholder')" class="h-9" data-map-new-name />
              <div class="flex gap-2">
                <Button size="sm" type="submit">{{ $t("map.create") }}</Button>
                <Button size="sm" variant="ghost" type="button" @click="cancelCreate">{{ $t("map.cancel") }}</Button>
              </div>
            </form>
            <Button
              v-if="creating !== 'photo'"
              size="sm"
              variant="secondary"
              class="self-start"
              @click="photoInput?.click()"
            >
              <MdiCamera class="mr-1" /> {{ $t("map.add_photo") }}
            </Button>
            <form v-if="creating === 'room'" class="flex items-center gap-2" @submit.prevent="submitCreate">
              <Input
                v-model="newName"
                :placeholder="$t(insideRoom ? 'map.new_furniture_placeholder' : 'map.new_room_placeholder')"
                class="h-9"
                data-map-new-name
              />
              <Button size="sm" type="submit">{{ $t("map.create") }}</Button>
            </form>
            <Button
              v-else-if="creating !== 'photo'"
              size="sm"
              variant="secondary"
              class="self-start"
              @click="startCreate('room')"
            >
              <MdiPlus class="mr-1" /> {{ $t(insideRoom ? "map.add_furniture" : "map.add_room") }}
            </Button>
            <div class="flex flex-wrap gap-2">
              <Button
                v-for="c in unplaced"
                :key="c.id"
                size="sm"
                :variant="placing?.id === c.id ? 'default' : 'outline'"
                @click="
                  placing = placing?.id === c.id ? null : { id: c.id, name: c.name };
                  selectedId = null;
                "
              >
                {{ c.name }}
              </Button>
            </div>
            <div v-if="selected" class="mt-2 flex flex-col gap-2 border-t pt-3">
              <div class="font-medium">{{ selected.name }}</div>
              <p v-if="selectedShape?.points?.length" class="text-sm text-muted-foreground">
                {{ $t("map.poly_edit_hint") }}
              </p>
              <div class="flex flex-wrap gap-2">
                <Button
                  v-if="selectedShape && !selectedShape.points?.length"
                  size="sm"
                  variant="outline"
                  @click="toPolygon(selected.id)"
                >
                  <MdiVectorPolygon class="mr-1" /> {{ $t("map.to_polygon") }}
                </Button>
                <Button v-else-if="selectedShape" size="sm" variant="outline" @click="toRectangle(selected.id)">
                  <MdiSquareOutline class="mr-1" /> {{ $t("map.to_rectangle") }}
                </Button>
                <Button size="sm" variant="outline" @click="openRegion(selected.id)">
                  <MdiOpenInNew class="mr-1" /> {{ $t("map.open") }}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  @click="
                    save(selected.id, null);
                    selectedId = null;
                  "
                >
                  <MdiDelete class="mr-1" /> {{ $t("map.remove") }}
                </Button>
              </div>
            </div>
          </div>
        </BaseCard>

        <!-- Rooms / furniture / photo boxes drawn on this map -->
        <BaseCard v-if="atId && regions.length">
          <template #title>{{ $t("map.on_this_map") }}</template>
          <div class="flex flex-col gap-1 p-4 pt-0">
            <button
              v-for="r in regions"
              :key="r.id"
              type="button"
              class="flex items-center gap-2 rounded px-2 py-1 text-left text-sm hover:bg-accent"
              :class="{
                'bg-accent font-semibold': editing && selectedId === r.id,
                'bg-red-100 font-semibold dark:bg-red-950/40': highlightId === r.id,
              }"
              @click="editing ? (selectedId = r.id) : openRegion(r.id)"
            >
              <img
                v-if="r.imageUrl"
                :src="r.imageUrl"
                alt=""
                class="size-8 shrink-0 rounded object-cover"
                @error="($event.target as HTMLImageElement).style.display = 'none'"
              />
              <span v-else class="size-8 shrink-0 rounded border" :style="{ background: roomColor(r.id, r.shape) }" />
              <span class="truncate">{{ r.name }}</span>
            </button>
          </div>
        </BaseCard>

        <!-- Items stored directly at this level -->
        <BaseCard v-if="atId">
          <template #title>{{ $t("map.items_here") }}</template>
          <div class="flex flex-col gap-1 p-4 pt-0">
            <p v-if="!items?.length" class="text-sm text-muted-foreground">{{ $t("map.no_items") }}</p>
            <NuxtLink
              v-for="it in items"
              :key="it.id"
              :to="`/item/${it.id}`"
              class="flex items-center justify-between rounded px-2 py-1 text-sm hover:bg-accent"
              :class="{ 'bg-red-100 font-semibold dark:bg-red-950/40': it.id === findId }"
            >
              <span class="truncate">{{ it.name }}</span>
              <Badge v-if="it.quantity > 1" variant="secondary">×{{ it.quantity }}</Badge>
            </NuxtLink>
          </div>
        </BaseCard>
        <NuxtLink v-if="atId" :to="`/location/${atId}`" class="text-sm text-muted-foreground hover:underline">
          {{ $t("map.open") }} →
        </NuxtLink>
      </div>
    </div>
  </BaseContainer>
</template>
