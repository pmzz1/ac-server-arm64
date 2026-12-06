import type {
  AdminSettings,
  AuthMeResponse,
  CarItem,
  ContentListResponse,
  DriverDetailResponse,
  DriverSummary,
  LeaderboardEntry,
  LeaderboardResponse,
  LiveSnapshot,
  NotifierConfig,
  PresetSummary,
  ServerFullConfig,
  ServerInfo,
  ServerStatus,
  SessionDetailResponse,
  SessionSummary,
  TrackItem,
  TrackMapData,
  TrackRecord,
  UploadChunkResponse,
  UploadCompleteResponse,
  UploadInitResponse,
} from "@/api/types";
import { ApiError, handleMockRequest } from "@/mocks/handlers";

export const IS_MOCK = import.meta.env.VITE_MOCK === "1";
export const CHUNK_SIZE_BYTES = 32 * 1024 * 1024; // 33554432 bytes, strictly <= 32MB per CONTRACT.md

async function request<T>(method: string, path: string, body?: unknown, isAdminMutation = false): Promise<T> {
  if (IS_MOCK) {
    return handleMockRequest<T>(method, path, body);
  }

  const headers: Record<string, string> = {};
  if (isAdminMutation) {
    headers["X-Requested-With"] = "XMLHttpRequest";
  }

  let fetchBody: BodyInit | undefined;
  if (body instanceof Blob) {
    fetchBody = body;
  } else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    fetchBody = JSON.stringify(body);
  }

  const res = await fetch(path, {
    method,
    headers,
    credentials: "same-origin",
    body: fetchBody,
  });

  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const errData = (await res.json()) as { error?: string; message?: string };
      msg = errData.error || errData.message || msg;
    } catch {
      const txt = await res.text().catch(() => "");
      if (txt) msg = txt;
    }
    throw new ApiError(res.status, msg);
  }

  const text = await res.text();
  if (!text) return undefined as T;
  return JSON.parse(text) as T;
}

export const api = {
  // Public endpoints
  getServerInfo: () => request<ServerInfo>("GET", "/api/server/info"),
  getLiveState: () => request<LiveSnapshot>("GET", "/api/live/state"),
  getTracks: () => request<TrackItem[]>("GET", "/api/tracks"),
  getCars: () => request<CarItem[]>("GET", "/api/cars"),
  getTrackMap: (trackId: string) => request<TrackMapData>("GET", `/api/tracks/${encodeURIComponent(trackId)}/map`),
  getLeaderboard: (params: { track?: string; car?: string; period?: string; validOnly?: boolean; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params.track) qs.set("track", params.track);
    if (params.car) qs.set("car", params.car);
    if (params.period) qs.set("period", params.period);
    qs.set("validOnly", params.validOnly === false ? "0" : "1");
    if (params.limit) qs.set("limit", String(params.limit));
    return request<LeaderboardResponse>("GET", `/api/leaderboard?${qs.toString()}`);
  },
  getRecords: () => request<TrackRecord[]>("GET", "/api/records"),
  getDrivers: () => request<DriverSummary[]>("GET", "/api/drivers"),
  getDriverDetail: (guid: string) => request<DriverDetailResponse>("GET", `/api/drivers/${encodeURIComponent(guid)}`),
  getSessions: (limit = 50) => request<SessionSummary[]>("GET", `/api/sessions?limit=${limit}`),
  getSessionDetail: (id: string) => request<SessionDetailResponse>("GET", `/api/sessions/${encodeURIComponent(id)}`),

  // Auth endpoints
  login: (username: string, password: string) =>
    request<{ username: string }>("POST", "/api/auth/login", { username, password }, false),
  logout: () => request<{ ok: boolean }>("POST", "/api/auth/logout", {}, true),
  getMe: () => request<AuthMeResponse>("GET", "/api/auth/me"),

  // Admin endpoints
  getServerStatus: () => request<ServerStatus>("GET", "/api/admin/server/status"),
  startServer: () => request<{ ok: boolean }>("POST", "/api/admin/server/start", {}, true),
  stopServer: () => request<{ ok: boolean }>("POST", "/api/admin/server/stop", {}, true),
  restartServer: () => request<{ ok: boolean }>("POST", "/api/admin/server/restart", {}, true),

  nextSession: () => request<{ ok: boolean }>("POST", "/api/admin/session/next", {}, true),
  restartSession: () => request<{ ok: boolean }>("POST", "/api/admin/session/restart", {}, true),
  sendChat: (carId: number | null, message: string) =>
    request<{ ok: boolean }>("POST", "/api/admin/chat", { carId, message }, true),
  kickDriver: (carId: number) => request<{ ok: boolean }>("POST", "/api/admin/kick", { carId }, true),

  getAdminConfig: () => request<ServerFullConfig>("GET", "/api/admin/config"),
  saveAdminConfig: (cfg: ServerFullConfig) => request<{ ok: boolean }>("PUT", "/api/admin/config", cfg, true),

  getPresets: () => request<PresetSummary[]>("GET", "/api/admin/presets"),
  createPreset: (name: string, config: ServerFullConfig) =>
    request<PresetSummary>("POST", "/api/admin/presets", { name, config }, true),
  updatePreset: (id: string, name: string, config: ServerFullConfig) =>
    request<{ ok: boolean }>("PUT", `/api/admin/presets/${encodeURIComponent(id)}`, { name, config }, true),
  deletePreset: (id: string) => request<{ ok: boolean }>("DELETE", `/api/admin/presets/${encodeURIComponent(id)}`, undefined, true),
  applyPreset: (id: string) => request<{ ok: boolean }>("POST", `/api/admin/presets/${encodeURIComponent(id)}/apply`, {}, true),

  getContent: () => request<ContentListResponse>("GET", "/api/admin/content"),
  deleteContent: (kind: "car" | "track", id: string) =>
    request<{ ok: boolean }>("DELETE", `/api/admin/content/${kind}/${encodeURIComponent(id)}`, undefined, true),
  uploadInit: (filename: string, size: number, kind: "auto" | "car" | "track") =>
    request<UploadInitResponse>("POST", "/api/admin/content/upload/init", { filename, size, kind }, true),
  uploadChunk: (uploadId: string, index: number, chunk: Blob) =>
    request<UploadChunkResponse>(
      "POST",
      `/api/admin/content/upload/chunk?uploadId=${encodeURIComponent(uploadId)}&index=${index}`,
      chunk,
      true
    ),
  uploadComplete: (uploadId: string) =>
    request<UploadCompleteResponse>("POST", "/api/admin/content/upload/complete", { uploadId }, true),

  getNotifiers: () => request<NotifierConfig[]>("GET", "/api/admin/notifiers"),
  createNotifier: (item: Omit<NotifierConfig, "id">) =>
    request<NotifierConfig>("POST", "/api/admin/notifiers", item, true),
  updateNotifier: (id: string, item: NotifierConfig) =>
    request<NotifierConfig>("PUT", `/api/admin/notifiers/${encodeURIComponent(id)}`, item, true),
  deleteNotifier: (id: string) =>
    request<{ ok: boolean }>("DELETE", `/api/admin/notifiers/${encodeURIComponent(id)}`, undefined, true),
  testNotifier: (id: string) =>
    request<{ ok: boolean }>("POST", `/api/admin/notifiers/${encodeURIComponent(id)}/test`, {}, true),

  getAdminLaps: (params?: { onlyInvalidated?: boolean; track?: string; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.onlyInvalidated) qs.set("onlyInvalidated", "1");
    if (params?.track) qs.set("track", params.track);
    if (params?.limit) qs.set("limit", String(params.limit));
    const query = qs.toString();
    return request<LeaderboardEntry[]>("GET", `/api/admin/laps${query ? `?${query}` : ""}`);
  },
  invalidateLap: (lapId: number, invalidated: boolean) =>
    request<{ ok: boolean }>("POST", `/api/admin/laps/${lapId}/invalidate`, { invalidated }, true),
  getSettings: () => request<AdminSettings>("GET", "/api/admin/settings"),
  saveSettings: (settings: AdminSettings) => request<AdminSettings>("PUT", "/api/admin/settings", settings, true),
};

function buildMockCarPreviewSvg(model: string): string {
  const safeLabel = model.replace(/^ks_/, "").replace(/_/g, " ").toUpperCase().slice(0, 28);
  let hash = 0;
  for (let i = 0; i < model.length; i++) {
    hash = (hash * 31 + model.charCodeAt(i)) >>> 0;
  }
  const accents = ["#e10600", "#2563eb", "#16a34a", "#d97706", "#7c3aed", "#0891b2"];
  const accent = accents[hash % accents.length];
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 360" width="640" height="360">
    <defs>
      <linearGradient id="bg" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0%" stop-color="#171920"/>
        <stop offset="65%" stop-color="#101218"/>
        <stop offset="100%" stop-color="#090a0d"/>
      </linearGradient>
      <radialGradient id="spot" cx="50%" cy="48%" r="48%">
        <stop offset="0%" stop-color="${accent}" stop-opacity="0.28"/>
        <stop offset="100%" stop-color="${accent}" stop-opacity="0"/>
      </radialGradient>
      <linearGradient id="body" x1="0" y1="0" x2="1" y2="0">
        <stop offset="0%" stop-color="#3f4554"/>
        <stop offset="50%" stop-color="#717a8f"/>
        <stop offset="100%" stop-color="#2c313d"/>
      </linearGradient>
    </defs>
    <rect width="640" height="360" fill="url(#bg)"/>
    <rect width="640" height="360" fill="url(#spot)"/>
    <ellipse cx="320" cy="264" rx="220" ry="18" fill="#000000" fill-opacity="0.65"/>
    <path d="M98 228 L122 204 L194 196 L262 154 L392 152 L462 188 L536 198 L548 220 L534 234 L486 234 A36 36 0 0 0 414 234 L226 234 A36 36 0 0 0 154 234 L106 234 Z" fill="url(#body)" stroke="${accent}" stroke-width="2.5"/>
    <path d="M268 160 L384 159 L436 188 L244 188 Z" fill="#0f172a" fill-opacity="0.88"/>
    <path d="M510 194 L538 170 L552 170 L536 198 Z" fill="${accent}"/>
    <circle cx="190" cy="234" r="30" fill="#111318" stroke="#9ca3af" stroke-width="5"/>
    <circle cx="190" cy="234" r="14" fill="#27272a" stroke="${accent}" stroke-width="2"/>
    <circle cx="450" cy="234" r="30" fill="#111318" stroke="#9ca3af" stroke-width="5"/>
    <circle cx="450" cy="234" r="14" fill="#27272a" stroke="${accent}" stroke-width="2"/>
    <rect x="70" y="24" width="6" height="24" rx="2" fill="${accent}"/>
    <text x="86" y="42" fill="#e5e7eb" font-family="monospace" font-size="16" font-weight="700">${safeLabel}</text>
  </svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

function buildMockCarBadgeSvg(model: string): string {
  const letters = model.replace(/^ks_/, "").slice(0, 2).toUpperCase();
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64">
    <circle cx="32" cy="32" r="29" fill="#131316" stroke="#e10600" stroke-width="3"/>
    <text x="32" y="38" text-anchor="middle" fill="#f4f4f5" font-family="sans-serif" font-size="20" font-weight="800">${letters}</text>
  </svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

export function getCarPreviewUrl(model: string): string {
  if (IS_MOCK) return buildMockCarPreviewSvg(model);
  return `/api/cars/${encodeURIComponent(model)}/preview`;
}

export function getCarBadgeUrl(model: string): string {
  if (IS_MOCK) return buildMockCarBadgeSvg(model);
  return `/api/cars/${encodeURIComponent(model)}/badge`;
}

function buildMockTrackPreviewSvg(trackId: string): string {
  const safeLabel = trackId
    .replace(/^ks_/, "")
    .replace(/\|/g, " · ")
    .replace(/_/g, " ")
    .toUpperCase()
    .slice(0, 32);
  let hash = 0;
  for (let i = 0; i < trackId.length; i++) {
    hash = (hash * 31 + trackId.charCodeAt(i)) >>> 0;
  }
  const tints = ["#1d352a", "#1f2d3d", "#2b2538", "#2d2a1f", "#193036"];
  const tint = tints[hash % tints.length];
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 360" width="640" height="360">
    <defs>
      <linearGradient id="aerial" x1="0" y1="0" x2="1" y2="1">
        <stop offset="0%" stop-color="#0d1117"/>
        <stop offset="55%" stop-color="${tint}"/>
        <stop offset="100%" stop-color="#090b10"/>
      </linearGradient>
      <radialGradient id="vignette" cx="50%" cy="48%" r="60%">
        <stop offset="0%" stop-color="#ffffff" stop-opacity="0.06"/>
        <stop offset="100%" stop-color="#000000" stop-opacity="0.55"/>
      </radialGradient>
    </defs>
    <rect width="640" height="360" fill="url(#aerial)"/>
    <path d="M-20 80 Q160 35 320 90 T660 70" stroke="#ffffff" stroke-opacity="0.06" stroke-width="2" fill="none"/>
    <path d="M-20 185 Q180 140 350 200 T660 170" stroke="#ffffff" stroke-opacity="0.05" stroke-width="1.5" fill="none"/>
    <path d="M-20 290 Q200 245 380 300 T660 275" stroke="#ffffff" stroke-opacity="0.05" stroke-width="1.5" fill="none"/>
    <rect width="640" height="360" fill="url(#vignette)"/>
    <text x="24" y="336" fill="#9ca3af" fill-opacity="0.7" font-family="monospace" font-size="13" font-weight="600">${safeLabel}</text>
  </svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

function buildMockTrackOutlineSvg(trackId: string): string {
  const lower = trackId.toLowerCase();
  let path = "M130 230 C95 215 95 140 155 110 C220 75 340 65 445 95 C525 118 545 185 495 230 C445 275 360 220 295 250 C235 278 175 250 130 230 Z";
  let arrow = "M240 248 L266 239 L246 263 Z";

  if (lower.startsWith("spa")) {
    path = "M165 275 L235 245 C265 232 250 198 205 170 C150 136 125 90 195 62 C255 38 355 55 435 88 C515 122 520 185 455 212 C395 236 375 180 330 192 C290 202 315 268 255 288 C205 304 145 288 165 275 Z";
    arrow = "M188 264 L214 252 L198 278 Z";
  } else if (lower.includes("silverstone") && lower.includes("national")) {
    path = "M145 235 L335 125 C395 92 475 120 465 185 C455 245 360 265 255 270 C175 274 115 255 145 235 Z";
    arrow = "M215 194 L240 180 L226 206 Z";
  } else if (lower.includes("silverstone")) {
    path = "M150 265 L295 160 C340 128 310 75 375 62 C445 48 515 95 495 155 C478 205 425 200 435 248 C445 292 365 308 275 295 C195 284 125 282 150 265 Z";
    arrow = "M212 220 L236 202 L224 230 Z";
  } else if (lower.startsWith("monza")) {
    path = "M125 250 L435 250 C495 250 520 205 495 165 C470 125 390 135 345 105 C300 75 215 70 155 110 C110 140 95 215 125 250 Z";
    arrow = "M285 250 L262 240 L262 260 Z";
  }

  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 360" width="640" height="360">
    <path d="${path}" fill="none" stroke="#ffffff" stroke-width="11" stroke-linecap="round" stroke-linejoin="round" stroke-opacity="0.95"/>
    <path d="${arrow}" fill="#e10600" stroke="#ffffff" stroke-width="2" stroke-linejoin="round"/>
  </svg>`;
  return `data:image/svg+xml;utf8,${encodeURIComponent(svg)}`;
}

export function getTrackPreviewUrl(trackId: string): string {
  if (IS_MOCK) return buildMockTrackPreviewSvg(trackId);
  return `/api/tracks/${encodeURIComponent(trackId)}/preview`;
}

export function getTrackOutlineUrl(trackId: string): string {
  if (IS_MOCK) return buildMockTrackOutlineSvg(trackId);
  return `/api/tracks/${encodeURIComponent(trackId)}/outline`;
}
