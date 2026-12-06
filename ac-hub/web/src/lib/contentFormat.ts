import type { ServerEntrySlot } from "@/api/types";

export function prettyContentName(id: string): string {
  const cleaned = id.replace(/^ks_/, "").replace(/[|_]+/g, " ").trim();
  if (!cleaned) return id;
  return cleaned
    .split(/\s+/)
    .map((word) => (word.length > 0 ? word.charAt(0).toUpperCase() + word.slice(1) : word))
    .join(" ");
}

export function getDisplayContentName(rawName: string | undefined, rawId: string): string {
  const trimmed = rawName?.trim() ?? "";
  if (trimmed && trimmed !== rawId) {
    return trimmed;
  }
  return prettyContentName(rawId);
}

export function formatTrackName(rawName: string | undefined, trackId: string): string {
  const name = rawName?.trim() ?? "";
  if (name && name !== trackId && !name.includes("|")) return name;
  const src = name.includes("|") ? name : trackId;
  if (!src) return "—";
  const [base, layout] = src.split("|");
  const b = prettyContentName(base);
  return layout && layout.trim() ? `${b} · ${prettyContentName(layout)}` : b;
}

export function formatCarName(rawName: string | undefined, carModel: string): string {
  return getDisplayContentName(rawName, carModel);
}

export function generateEntryList(
  cars: string[],
  maxClients: number,
  existingSlots?: ServerEntrySlot[]
): ServerEntrySlot[] {
  const validCars = cars.map((c) => c.trim()).filter(Boolean);
  if (validCars.length === 0) return [];
  const validCarSet = new Set(validCars);
  const count = Math.max(1, Math.min(64, Math.floor(maxClients) || 1));

  const kept: ServerEntrySlot[] = (existingSlots ?? [])
    .filter((slot) => validCarSet.has(slot.model))
    .slice(0, count)
    .map((slot, idx) => ({
      ...slot,
      carId: idx,
    }));

  const needed = count - kept.length;
  const added: ServerEntrySlot[] = Array.from({ length: needed }, (_, i) => ({
    carId: kept.length + i,
    model: validCars[i % validCars.length],
    skin: "random_skin",
    driverName: "",
    team: "",
    guid: "",
    ballast: 0,
    restrictor: 0,
    spectatorMode: 0,
    fixedSetup: "",
  }));

  return [...kept, ...added];
}
