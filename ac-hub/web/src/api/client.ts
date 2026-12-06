import type {
  AdminSettings,
  AuthMeResponse,
  CarItem,
  ContentListResponse,
  DriverDetailResponse,
  DriverSummary,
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

  invalidateLap: (lapId: number, invalidated: boolean) =>
    request<{ ok: boolean }>("POST", `/api/admin/laps/${lapId}/invalidate`, { invalidated }, true),
  getSettings: () => request<AdminSettings>("GET", "/api/admin/settings"),
  saveSettings: (settings: AdminSettings) => request<AdminSettings>("PUT", "/api/admin/settings", settings, true),
};
