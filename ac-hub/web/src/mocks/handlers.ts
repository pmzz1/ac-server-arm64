import type {
  AdminSettings,
  ContentListResponse,
  LeaderboardEntry,
  LeaderboardResponse,
  NotifierConfig,
  PresetSummary,
  ServerFullConfig,
  ServerStatus,
} from "@/api/types";
import {
  MOCK_CARS,
  MOCK_CONTENT,
  MOCK_DRIVERS,
  MOCK_LEADERBOARD_ENTRIES,
  MOCK_LIVE_SNAPSHOT,
  MOCK_MAP_SPA,
  MOCK_NOTIFIERS,
  MOCK_PRESETS,
  MOCK_RECORDS,
  MOCK_SERVER_CONFIG,
  MOCK_SERVER_INFO,
  MOCK_SERVER_STATUS,
  MOCK_SESSIONS,
  MOCK_SETTINGS,
  MOCK_TRACKS,
  buildMockDriverDetail,
  buildMockSessionDetail,
} from "@/mocks/data";

// Mutable in-memory mock state for interactive VITE_MOCK=1 testing
let mockAuthenticated = true;
let mockUsername = "admin";
let mockConfig: ServerFullConfig = structuredClone(MOCK_SERVER_CONFIG);
let mockPresets: PresetSummary[] = structuredClone(MOCK_PRESETS);
let mockContent: ContentListResponse = structuredClone(MOCK_CONTENT);
let mockNotifiers: NotifierConfig[] = structuredClone(MOCK_NOTIFIERS);
let mockSettings: AdminSettings = structuredClone(MOCK_SETTINGS);
let mockLeaderboard = structuredClone(MOCK_LEADERBOARD_ENTRIES);
let mockInvalidatedAdminLap: LeaderboardEntry = {
  ...MOCK_LEADERBOARD_ENTRIES[0],
  rank: 8,
  lapId: 1099,
  driverName: "Alex_Nords",
  driverGuid: "90000008000000006",
  lapMs: 107410,
  cuts: 2,
  valid: false,
  invalidatedByAdmin: true,
};
let mockStatus: ServerStatus = structuredClone(MOCK_SERVER_STATUS);
const uploadSessions = new Map<string, { filename: string; received: number; size: number }>();

function delay(ms = 140) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export async function handleMockRequest<T>(method: string, path: string, body?: unknown): Promise<T> {
  await delay(90);
  const url = new URL(path, "http://127.0.0.1");
  const pathname = url.pathname;

  if (pathname === "/api/server/info") {
    return MOCK_SERVER_INFO as T;
  }
  if (pathname === "/api/live/state") {
    return MOCK_LIVE_SNAPSHOT as T;
  }
  if (pathname === "/api/tracks") {
    return MOCK_TRACKS as T;
  }
  if (pathname === "/api/cars") {
    return MOCK_CARS as T;
  }
  if (pathname.startsWith("/api/tracks/") && pathname.endsWith("/map")) {
    const trackId = decodeURIComponent(pathname.slice("/api/tracks/".length, -"/map".length));
    return {
      ...MOCK_MAP_SPA,
      trackId,
    } as T;
  }
  if (pathname === "/api/leaderboard") {
    const track = url.searchParams.get("track") || "";
    const car = url.searchParams.get("car") || "";
    const period = url.searchParams.get("period") || "all";
    const validOnly = url.searchParams.get("validOnly") !== "0";

    const nowSec = Math.floor(Date.now() / 1000);
    const cutoff =
      period === "7d" ? nowSec - 7 * 86400 : period === "30d" ? nowSec - 30 * 86400 : 0;

    let filtered = mockLeaderboard.filter((e) => {
      if (track && e.trackId !== track) return false;
      if (car && e.carModel !== car) return false;
      if (validOnly && (!e.valid || e.invalidatedByAdmin)) return false;
      if (cutoff && e.recordedAt < cutoff) return false;
      return true;
    });
    filtered = filtered.sort((a, b) => a.lapMs - b.lapMs);
    const bestLap = filtered.find((e) => e.valid && !e.invalidatedByAdmin)?.lapMs ?? filtered[0]?.lapMs ?? 0;
    const entries = filtered.map((e, idx) => ({
      ...e,
      rank: idx + 1,
      gapMs: bestLap ? Math.max(0, e.lapMs - bestLap) : 0,
    }));
    const s1 = entries.reduce<number | null>((min, e) => (e.s1Ms && (min === null || e.s1Ms < min) ? e.s1Ms : min), null);
    const s2 = entries.reduce<number | null>((min, e) => (e.s2Ms && (min === null || e.s2Ms < min) ? e.s2Ms : min), null);
    const s3 = entries.reduce<number | null>((min, e) => (e.s3Ms && (min === null || e.s3Ms < min) ? e.s3Ms : min), null);
    const res: LeaderboardResponse = {
      trackId: track || "spa",
      carModel: car || "",
      theoreticalBest: {
        lapMs: s1 && s2 && s3 ? s1 + s2 + s3 : bestLap || null,
        s1Ms: s1,
        s2Ms: s2,
        s3Ms: s3,
      },
      entries,
    };
    return res as T;
  }
  if (pathname === "/api/records") {
    return MOCK_RECORDS as T;
  }
  if (pathname === "/api/drivers") {
    return MOCK_DRIVERS as T;
  }
  if (pathname.startsWith("/api/drivers/")) {
    const guid = decodeURIComponent(pathname.slice("/api/drivers/".length));
    return buildMockDriverDetail(guid) as T;
  }
  if (pathname === "/api/sessions") {
    return MOCK_SESSIONS as T;
  }
  if (pathname.startsWith("/api/sessions/")) {
    const id = decodeURIComponent(pathname.slice("/api/sessions/".length));
    return buildMockSessionDetail(id) as T;
  }

  // Auth endpoints
  if (pathname === "/api/auth/login" && method === "POST") {
    const payload = (body ?? {}) as { username?: string; password?: string };
    if (!payload.username || !payload.password) {
      throw new ApiError(400, "请输入用户名和密码");
    }
    mockAuthenticated = true;
    mockUsername = payload.username;
    return { username: mockUsername } as T;
  }
  if (pathname === "/api/auth/logout" && method === "POST") {
    mockAuthenticated = false;
    return { ok: true } as T;
  }
  if (pathname === "/api/auth/me") {
    if (!mockAuthenticated) throw new ApiError(401, "未登录");
    return { authenticated: true, username: mockUsername } as T;
  }

  if (pathname.startsWith("/api/admin/") && !mockAuthenticated) {
    throw new ApiError(401, "请先登录管理后台");
  }

  // Admin endpoints
  if (pathname === "/api/admin/server/status") {
    return mockStatus as T;
  }
  if (pathname === "/api/admin/server/start" || pathname === "/api/admin/server/stop" || pathname === "/api/admin/server/restart") {
    if (!mockStatus.managed) {
      throw new ApiError(409, "Phase A 只读观察模式下不允许重写并重启受控服务");
    }
    return { ok: true } as T;
  }
  if (pathname === "/api/admin/session/next" || pathname === "/api/admin/session/restart" || pathname === "/api/admin/chat" || pathname === "/api/admin/kick") {
    return { ok: true } as T;
  }
  if (pathname === "/api/admin/config" && method === "GET") {
    return mockConfig as T;
  }
  if (pathname === "/api/admin/config" && method === "PUT") {
    const nextCfg = body as ServerFullConfig;
    if (!nextCfg.server.cars || nextCfg.server.cars.length === 0) {
      throw new ApiError(400, "服务端校验失败：可用车型列表不能为空");
    }
    if (!nextCfg.entryList || nextCfg.entryList.length === 0) {
      throw new ApiError(400, "服务端校验失败：Entry List 不能为空");
    }
    const invalidModels = nextCfg.entryList.filter((s) => !nextCfg.server.cars.includes(s.model));
    if (invalidModels.length > 0) {
      throw new ApiError(
        400,
        `服务端校验失败：Entry List 包含未允许车型 (${invalidModels.map((m) => m.model).join(", ")})`
      );
    }
    mockConfig = structuredClone(nextCfg);
    return { ok: true } as T;
  }
  if (pathname === "/api/admin/presets" && method === "GET") {
    return mockPresets as T;
  }
  if (pathname === "/api/admin/presets" && method === "POST") {
    const p = body as { name: string; config: ServerFullConfig };
    const created: PresetSummary = {
      id: `preset-${Date.now()}`,
      name: p.name,
      updatedAt: Math.floor(Date.now() / 1000),
    };
    mockPresets = [created, ...mockPresets];
    return created as T;
  }
  if (pathname.startsWith("/api/admin/presets/") && pathname.endsWith("/apply") && method === "POST") {
    if (!mockStatus.managed) {
      throw new ApiError(409, "Phase A 只读观察模式下不允许重写并重启受控服务");
    }
    return { ok: true } as T;
  }
  if (pathname.startsWith("/api/admin/presets/") && method === "PUT") {
    const id = pathname.split("/")[4];
    const p = body as { name: string };
    mockPresets = mockPresets.map((item) =>
      item.id === id ? { ...item, name: p.name, updatedAt: Math.floor(Date.now() / 1000) } : item
    );
    return { ok: true } as T;
  }
  if (pathname.startsWith("/api/admin/presets/") && method === "DELETE") {
    const id = pathname.split("/")[4];
    mockPresets = mockPresets.filter((item) => item.id !== id);
    return { ok: true } as T;
  }
  if (pathname === "/api/admin/content" && method === "GET") {
    return mockContent as T;
  }
  if (pathname === "/api/admin/content/upload/init" && method === "POST") {
    const p = body as { filename: string; size: number };
    const uploadId = `mock-up-${Date.now()}`;
    uploadSessions.set(uploadId, { filename: p.filename, received: 0, size: p.size });
    return { uploadId, chunkSize: 33554432 } as T;
  }
  if (pathname === "/api/admin/content/upload/chunk" && method === "POST") {
    const uploadId = url.searchParams.get("uploadId") || "";
    const sess = uploadSessions.get(uploadId);
    const chunkLen = body instanceof Blob ? body.size : 1024;
    if (sess) {
      sess.received += chunkLen;
      return { receivedBytes: sess.received } as T;
    }
    return { receivedBytes: chunkLen } as T;
  }
  if (pathname === "/api/admin/content/upload/complete" && method === "POST") {
    const p = body as { uploadId: string };
    const sess = uploadSessions.get(p.uploadId);
    const name = (sess?.filename || "custom_mod.zip").replace(/\.zip$/i, "");
    uploadSessions.delete(p.uploadId);
    mockContent = {
      ...mockContent,
      cars: [
        ...mockContent.cars,
        { model: name, name: name.toUpperCase(), brand: "Custom", skins: ["00_default"], hasDataAcd: true },
      ],
    };
    return { kind: "car", installed: [name] } as T;
  }
  if (pathname.startsWith("/api/admin/content/") && method === "DELETE") {
    const parts = pathname.split("/");
    const kind = parts[4];
    const id = decodeURIComponent(parts.slice(5).join("/"));
    if (kind === "car") {
      mockContent = { ...mockContent, cars: mockContent.cars.filter((c) => c.model !== id) };
    } else if (kind === "track") {
      mockContent = { ...mockContent, tracks: mockContent.tracks.filter((t) => t.id !== id) };
    }
    return { ok: true } as T;
  }
  if (pathname === "/api/admin/notifiers" && method === "GET") {
    return mockNotifiers as T;
  }
  if (pathname === "/api/admin/notifiers" && method === "POST") {
    const item = { ...(body as Omit<NotifierConfig, "id">), id: `notif-${Date.now()}` };
    mockNotifiers = [...mockNotifiers, item];
    return item as T;
  }
  if (pathname.startsWith("/api/admin/notifiers/") && pathname.endsWith("/test") && method === "POST") {
    return { ok: true } as T;
  }
  if (pathname.startsWith("/api/admin/notifiers/") && method === "PUT") {
    const id = pathname.split("/")[4];
    const updated = { ...(body as NotifierConfig), id };
    mockNotifiers = mockNotifiers.map((n) => (n.id === id ? updated : n));
    return updated as T;
  }
  if (pathname.startsWith("/api/admin/notifiers/") && method === "DELETE") {
    const id = pathname.split("/")[4];
    mockNotifiers = mockNotifiers.filter((n) => n.id !== id);
    return { ok: true } as T;
  }
  if (pathname === "/api/admin/laps" && method === "GET") {
    const onlyInvalidated =
      url.searchParams.get("onlyInvalidated") === "1" ||
      url.searchParams.get("onlyInvalidated") === "true";
    const track = url.searchParams.get("track") || "";
    const limit = Number(url.searchParams.get("limit")) || 100;
    const allLaps = [...mockLeaderboard, mockInvalidatedAdminLap].filter((e) => {
      if (onlyInvalidated && !e.invalidatedByAdmin) return false;
      if (track && e.trackId !== track) return false;
      return true;
    });
    return allLaps.slice(0, limit) as T;
  }
  if (pathname.startsWith("/api/admin/laps/") && pathname.endsWith("/invalidate") && method === "POST") {
    const lapId = Number(pathname.split("/")[4]);
    const p = body as { invalidated: boolean };
    mockLeaderboard = mockLeaderboard.map((l) =>
      l.lapId === lapId ? { ...l, invalidatedByAdmin: p.invalidated } : l
    );
    if (mockInvalidatedAdminLap.lapId === lapId) {
      mockInvalidatedAdminLap = { ...mockInvalidatedAdminLap, invalidatedByAdmin: p.invalidated };
    }
    return { ok: true } as T;
  }
  if (pathname === "/api/admin/settings" && method === "GET") {
    return mockSettings as T;
  }
  if (pathname === "/api/admin/settings" && method === "PUT") {
    mockSettings = { ...(body as AdminSettings) };
    return mockSettings as T;
  }

  throw new ApiError(404, `Mock 路由未实现: ${method} ${pathname}`);
}
