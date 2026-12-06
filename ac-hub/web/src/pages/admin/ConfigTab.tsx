import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertCircle,
  AlertTriangle,
  BookmarkPlus,
  Car,
  Check,
  ChevronDown,
  CloudSun,
  Cpu,
  Gauge,
  MapPin,
  Plus,
  Save,
  Search,
  Settings2,
  Sparkles,
  Timer,
  Trash2,
  X,
} from "lucide-react";
import {
  api,
  getCarBadgeUrl,
  getCarPreviewUrl,
  getTrackOutlineUrl,
  getTrackPreviewUrl,
} from "@/api/client";
import type {
  ContentCar,
  ContentTrack,
  ServerFullConfig,
  ServerSessionBlock,
  ServerWeatherItem,
} from "@/api/types";
import { cn } from "@/lib/cn";
import {
  formatTrackName,
  generateEntryList,
  getDisplayContentName,
  prettyContentName,
} from "@/lib/contentFormat";
import { formatTimestamp } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input, Select, Switch, Textarea } from "@/components/ui/FormControls";

const STANDARD_TYRES = ["SS", "S", "M", "H", "SH", "SM", "ST", "SV", "HR", "I", "W"] as const;

const SUN_TIME_OPTIONS = Array.from({ length: 21 }, (_, idx) => {
  const hour = 8 + idx * 0.5;
  const hh = String(Math.floor(hour)).padStart(2, "0");
  const mm = hour % 1 === 0 ? "00" : "30";
  const angle = Math.round(16 * (hour - 13));
  return { label: `${hh}:${mm}`, angle };
});

const WEATHER_PRESETS = [
  { id: "1_heavy_fog", label: "大雾" },
  { id: "2_light_fog", label: "轻雾" },
  { id: "3_clear", label: "晴朗" },
  { id: "4_mid_clear", label: "少云" },
  { id: "5_light_clouds", label: "多云" },
  { id: "6_mid_clouds", label: "阴云" },
  { id: "7_heavy_clouds", label: "重阴" },
] as const;

const STANDARD_WEATHER_IDS = new Set<string>(WEATHER_PRESETS.map((w) => w.id));
const STANDARD_TYRE_SET = new Set<string>(STANDARD_TYRES);

interface TrackGroup {
  track: string;
  displayName: string;
  layouts: ContentTrack[];
  allUnready: boolean;
}

function CarSilhouetteFallback() {
  return (
    <div className="flex h-full w-full flex-col items-center justify-center gap-2 bg-[var(--bg-subtle)] text-[var(--text-muted)]">
      <svg
        viewBox="0 0 240 100"
        className="w-40 h-16 text-[var(--text-muted)]"
        fill="none"
        aria-hidden="true"
      >
        <path
          d="M22 68 L34 54 L68 50 L98 30 L152 30 L182 48 L216 54 L222 66 L212 72 L192 72 A15 15 0 0 0 162 72 L78 72 A15 15 0 0 0 48 72 L26 72 Z"
          stroke="currentColor"
          strokeWidth="2.5"
          strokeLinejoin="round"
        />
        <circle cx="63" cy="72" r="11" stroke="currentColor" strokeWidth="2.5" />
        <circle cx="177" cy="72" r="11" stroke="currentColor" strokeWidth="2.5" />
      </svg>
      <span className="text-xs">暂无预览图</span>
    </div>
  );
}

export function ConfigTab({ managed }: { managed: boolean }) {
  const queryClient = useQueryClient();
  const { data: remoteCfg, isLoading } = useQuery({
    queryKey: ["admin-config"],
    queryFn: api.getAdminConfig,
  });
  const { data: presets = [] } = useQuery({
    queryKey: ["admin-presets"],
    queryFn: api.getPresets,
  });
  const { data: content } = useQuery({
    queryKey: ["admin-content"],
    queryFn: api.getContent,
  });

  const [cfg, setCfg] = useState<ServerFullConfig | null>(null);
  const [presetName, setPresetName] = useState("");
  const [trackDropdownOpen, setTrackDropdownOpen] = useState(false);
  const [trackSearch, setTrackSearch] = useState("");
  const [hoverTrackId, setHoverTrackId] = useState<string | null>(null);
  const [trackPreviewError, setTrackPreviewError] = useState(false);
  const [trackOutlineError, setTrackOutlineError] = useState(false);
  const [trackMapFallbackError, setTrackMapFallbackError] = useState(false);
  const [carSearch, setCarSearch] = useState("");
  const [previewModel, setPreviewModel] = useState("");
  const [previewImgError, setPreviewImgError] = useState(false);
  const [badgeImgError, setBadgeImgError] = useState(false);
  const [customTyreInput, setCustomTyreInput] = useState("");
  const [customWeatherIdx, setCustomWeatherIdx] = useState<Record<number, boolean>>({});
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    text: string;
    canAutoFixEntryList?: boolean;
  } | null>(null);

  const trackDropdownRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (remoteCfg) {
      setCfg(structuredClone(remoteCfg));
      const tokens = (remoteCfg.server.legalTyres || "")
        .split(";")
        .map((s) => s.trim())
        .filter(Boolean);
      const customTokens = tokens.filter((t) => !STANDARD_TYRE_SET.has(t));
      setCustomTyreInput(customTokens.join(";"));
      setCustomWeatherIdx({});
    }
  }, [remoteCfg]);

  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      if (trackDropdownRef.current && !trackDropdownRef.current.contains(e.target as Node)) {
        setTrackDropdownOpen(false);
        setHoverTrackId(null);
      }
    };
    document.addEventListener("mousedown", handleClickOutside);
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, []);

  const trackGroups = useMemo<TrackGroup[]>(() => {
    const map = new Map<string, ContentTrack[]>();
    for (const item of content?.tracks ?? []) {
      const list = map.get(item.track) ?? [];
      list.push(item);
      map.set(item.track, list);
    }
    const groups: TrackGroup[] = [];
    for (const [track, layouts] of map.entries()) {
      const isSingleDefault = layouts.length === 1 && !layouts[0].layout;
      const displayName = isSingleDefault
        ? getDisplayContentName(layouts[0].name, track)
        : prettyContentName(track);
      const allUnready = layouts.every((l) => l.ready === false);
      groups.push({ track, displayName, layouts, allUnready });
    }
    return groups.sort((a, b) => a.displayName.localeCompare(b.displayName));
  }, [content?.tracks]);

  const filteredTrackGroups = useMemo(() => {
    const q = trackSearch.trim().toLowerCase();
    if (!q) return trackGroups;
    return trackGroups.filter(
      (g) =>
        g.track.toLowerCase().includes(q) ||
        g.displayName.toLowerCase().includes(q) ||
        g.layouts.some((l) => l.name.toLowerCase().includes(q) || l.layout.toLowerCase().includes(q))
    );
  }, [trackGroups, trackSearch]);

  const trackMap = useMemo(() => {
    const m = new Map<string, ContentTrack>();
    for (const t of content?.tracks ?? []) {
      m.set(t.id, t);
    }
    return m;
  }, [content?.tracks]);

  const carMap = useMemo(() => {
    const m = new Map<string, ContentCar>();
    for (const c of content?.cars ?? []) {
      m.set(c.model, c);
    }
    return m;
  }, [content?.cars]);

  const filteredCars = useMemo(() => {
    const list = content?.cars ?? [];
    const q = carSearch.trim().toLowerCase();
    if (!q) return list;
    return list.filter((c) => {
      const disp = getDisplayContentName(c.name, c.model).toLowerCase();
      return (
        disp.includes(q) ||
        c.model.toLowerCase().includes(q) ||
        (c.brand || "").toLowerCase().includes(q)
      );
    });
  }, [content?.cars, carSearch]);

  const activePreviewModel = useMemo(() => {
    if (previewModel && (carMap.has(previewModel) || cfg?.server.cars.includes(previewModel))) {
      return previewModel;
    }
    return cfg?.server.cars[0] || filteredCars[0]?.model || content?.cars[0]?.model || "";
  }, [previewModel, carMap, cfg?.server.cars, filteredCars, content?.cars]);

  const activeTrackId = useMemo(() => {
    if (!cfg) return "";
    const layouts =
      trackGroups.find((g) => g.track === cfg.server.track)?.layouts ?? [];
    const matched = layouts.find((l) => l.layout === cfg.server.configTrack);
    if (matched) return matched.id;
    if (layouts.length > 0 && !cfg.server.configTrack) return layouts[0].id;
    return cfg.server.configTrack
      ? `${cfg.server.track}|${cfg.server.configTrack}`
      : cfg.server.track;
  }, [cfg, trackGroups]);

  const previewTrackId = hoverTrackId || activeTrackId;

  useEffect(() => {
    setTrackPreviewError(false);
    setTrackOutlineError(false);
    setTrackMapFallbackError(false);
  }, [previewTrackId]);

  useEffect(() => {
    setPreviewImgError(false);
    setBadgeImgError(false);
  }, [activePreviewModel]);

  const isDirty = useMemo(
    () => Boolean(cfg && remoteCfg && JSON.stringify(cfg) !== JSON.stringify(remoteCfg)),
    [cfg, remoteCfg]
  );

  const notifySuccess = (text: string) => {
    setFeedback({ type: "success", text });
    window.setTimeout(() => {
      setFeedback((prev) => (prev?.type === "success" && prev.text === text ? null : prev));
    }, 4500);
  };

  const notifyError = (text: string, canAutoFixEntryList = false) => {
    setFeedback({ type: "error", text, canAutoFixEntryList });
  };

  const saveConfigMutation = useMutation({
    mutationFn: (payload: ServerFullConfig) => api.saveAdminConfig(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-config"] });
      notifySuccess("配置已保存");
    },
    onError: (err) => notifyError(err instanceof Error ? err.message : "保存配置失败"),
  });

  const createPresetMutation = useMutation({
    mutationFn: (payload: { name: string; config: ServerFullConfig }) =>
      api.createPreset(payload.name, payload.config),
    onSuccess: () => {
      setPresetName("");
      queryClient.invalidateQueries({ queryKey: ["admin-presets"] });
      notifySuccess("已保存为新预设");
    },
    onError: (err) => notifyError(err instanceof Error ? err.message : "创建预设失败"),
  });

  const applyPresetMutation = useMutation({
    mutationFn: (id: string) => api.applyPreset(id),
    onSuccess: async () => {
      try {
        const fresh = await api.getAdminConfig();
        queryClient.setQueryData(["admin-config"], fresh);
        setCfg(structuredClone(fresh));
        notifySuccess("预设已写入并应用");
      } catch {
        await queryClient.invalidateQueries({ queryKey: ["admin-config"] });
        notifyError("预设已应用到服务器，但刷新表单失败，请刷新页面后再编辑。");
      }
    },
    onError: (err) => notifyError(err instanceof Error ? err.message : "应用预设失败"),
  });

  const deletePresetMutation = useMutation({
    mutationFn: (id: string) => api.deletePreset(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-presets"] });
      notifySuccess("预设已删除");
    },
    onError: (err) => notifyError(err instanceof Error ? err.message : "删除失败"),
  });

  if (isLoading || !cfg) {
    return (
      <div className="py-12 text-center text-sm text-[var(--text-secondary)]">
        正在加载服务器配置...
      </div>
    );
  }

  const updateServer = <K extends keyof ServerFullConfig["server"]>(
    key: K,
    val: ServerFullConfig["server"][K]
  ) => {
    setCfg((prev) => (prev ? { ...prev, server: { ...prev.server, [key]: val } } : prev));
  };

  const updateSession = (
    kind: "practice" | "qualify" | "race",
    patch: Partial<ServerSessionBlock>
  ) => {
    setCfg((prev) =>
      prev
        ? {
            ...prev,
            sessions: { ...prev.sessions, [kind]: { ...prev.sessions[kind], ...patch } },
          }
        : prev
    );
  };

  const updateWeather = (idx: number, patch: Partial<ServerWeatherItem>) => {
    setCfg((prev) =>
      prev
        ? {
            ...prev,
            weather: prev.weather.map((w, i) => (i === idx ? { ...w, ...patch } : w)),
          }
        : prev
    );
  };

  const handleAutoGenerateEntryList = () => {
    if (cfg.server.cars.length === 0) {
      notifyError("请先勾选至少 1 款可用车型，再生成 Entry List。");
      return;
    }
    const validCarSet = new Set(cfg.server.cars.map((c) => c.trim()).filter(Boolean));
    const targetCount = Math.max(1, Math.min(64, Math.floor(cfg.server.maxClients) || 1));
    const keptCount = cfg.entryList
      .filter((slot) => validCarSet.has(slot.model))
      .slice(0, targetCount).length;
    const droppedCount = cfg.entryList.length - keptCount;
    if (
      droppedCount > 0 &&
      !window.confirm(
        `此操作将移除 ${droppedCount} 个超出最大人数或车型已取消的已有车位（含其绑定车手/BoP 配置），确定继续吗？`
      )
    ) {
      return;
    }
    const generated = generateEntryList(cfg.server.cars, cfg.server.maxClients, cfg.entryList);
    const addedCount = Math.max(0, generated.length - keptCount);
    setCfg((prev) => (prev ? { ...prev, entryList: generated } : prev));
    notifySuccess(
      `已生成 ${generated.length} 个车位（保留 ${keptCount} 个已有车位，补齐 ${addedCount} 个新车位），点击「保存」后生效。`
    );
  };

  const validateBeforeSave = (target: ServerFullConfig): boolean => {
    if (target.server.cars.length === 0) {
      notifyError("可用车型列表不能为空，请至少勾选 1 款车辆。");
      return false;
    }
    if (target.entryList.length === 0) {
      notifyError("Entry List 不能为空，请添加固定车位或自动生成。", true);
      return false;
    }
    const allowedSet = new Set(target.server.cars);
    const mismatched = Array.from(
      new Set(target.entryList.map((s) => s.model).filter((m) => !allowedSet.has(m)))
    );
    if (mismatched.length > 0) {
      notifyError(`Entry List 中存在未允许的车型: ${mismatched.join(", ")}。`, true);
      return false;
    }
    return true;
  };

  const handleSave = () => {
    if (!validateBeforeSave(cfg)) return;
    saveConfigMutation.mutate(cfg);
  };

  const selectedTrackGroup = trackGroups.find((g) => g.track === cfg.server.track) ?? null;
  const selectedLayouts = selectedTrackGroup?.layouts ?? [];
  const onlySingleDefaultLayout = selectedLayouts.length === 1 && !selectedLayouts[0].layout;
  const currentConfigTrackInLayouts = selectedLayouts.some(
    (l) => l.layout === cfg.server.configTrack
  );

  const selectedCarSet = new Set(cfg.server.cars);
  const toggleCar = (model: string) => {
    const next = selectedCarSet.has(model)
      ? cfg.server.cars.filter((c) => c !== model)
      : [...cfg.server.cars, model];
    updateServer("cars", next);
  };

  const activeTyreTokens = (cfg.server.legalTyres || "")
    .split(";")
    .map((s) => s.trim())
    .filter(Boolean);
  const activeStandardTyres = new Set(activeTyreTokens.filter((t) => STANDARD_TYRE_SET.has(t)));

  const syncLegalTyres = (stdSet: Set<string>, customStr: string) => {
    const customList = customStr
      .split(/[;,\s]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const orderedStd = STANDARD_TYRES.filter((t) => stdSet.has(t));
    const merged = Array.from(new Set([...orderedStd, ...customList]));
    updateServer("legalTyres", merged.join(";"));
  };

  const toggleTyreChip = (code: string) => {
    const next = new Set(activeStandardTyres);
    if (next.has(code)) next.delete(code);
    else next.add(code);
    syncLegalTyres(next, customTyreInput);
  };

  const handleAllowAllTyres = () => {
    setCustomTyreInput("");
    updateServer("legalTyres", "");
  };

  const matchedSunOption = SUN_TIME_OPTIONS.find((o) => o.angle === cfg.server.sunAngle);

  const showCapacityWarning =
    cfg.server.cars.length > 0 &&
    cfg.entryList.length > 0 &&
    cfg.server.maxClients > cfg.entryList.length;

  const previewTrack: ContentTrack | null = previewTrackId
    ? trackMap.get(previewTrackId) ?? {
        id: previewTrackId,
        track: previewTrackId.split("|")[0] || previewTrackId,
        layout: previewTrackId.split("|")[1] || "",
        name: "",
        lengthM: 0,
        hasMap: false,
        ready: true,
        hasPreview: false,
        hasOutline: false,
      }
    : null;

  const showTrackPreviewImg = Boolean(
    previewTrack && previewTrack.hasPreview !== false && !trackPreviewError
  );
  const showTrackOutlineImg = Boolean(
    previewTrack && previewTrack.hasOutline !== false && !trackOutlineError
  );
  const showTrackMapFallback = Boolean(
    !showTrackPreviewImg &&
      !showTrackOutlineImg &&
      previewTrack?.hasMap &&
      !trackMapFallbackError
  );

  const trackRunLabel =
    previewTrack?.run === "clockwise"
      ? "顺时针"
      : previewTrack?.run === "anticlockwise"
        ? "逆时针"
        : previewTrack?.run || "";
  const trackRegionOrRun = previewTrack?.country
    ? trackRunLabel
      ? `${previewTrack.country} · ${trackRunLabel}`
      : previewTrack.country
    : previewTrack?.city || trackRunLabel || "—";

  const previewCar: ContentCar | null = activePreviewModel
    ? carMap.get(activePreviewModel) ?? {
        model: activePreviewModel,
        name: "",
        brand: "",
        skins: [],
        hasDataAcd: true,
        hasPreview: false,
        hasBadge: false,
      }
    : null;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm text-[var(--text-secondary)] leading-relaxed">
          基于服务端扫描内容配置赛道、车型、轮胎与比赛规则，保存前会自动校验匹配性。
        </p>
        <Button
          variant="primary"
          disabled={saveConfigMutation.isPending || applyPresetMutation.isPending}
          onClick={handleSave}
        >
          <Save className="h-4 w-4" />
          {saveConfigMutation.isPending ? "保存中..." : "保存"}
        </Button>
      </div>

      {/* Feedback / Blocking Error Banner */}
      {feedback && (
        <div
          className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 rounded-md border px-4 py-3 text-sm font-medium leading-relaxed"
          style={{
            backgroundColor:
              feedback.type === "success" ? "var(--alert-ok-bg)" : "var(--alert-err-bg)",
            borderColor:
              feedback.type === "success" ? "var(--alert-ok-border)" : "var(--alert-err-border)",
            color:
              feedback.type === "success" ? "var(--alert-ok-text)" : "var(--alert-err-text)",
          }}
        >
          <div className="flex items-start gap-2 min-w-0">
            <AlertCircle className="size-4 shrink-0 mt-1" />
            <span className="break-words">{feedback.text}</span>
          </div>
          {feedback.canAutoFixEntryList && (
            <Button
              size="sm"
              variant="secondary"
              onClick={handleAutoGenerateEntryList}
              className="shrink-0"
            >
              <Sparkles className="h-3.5 w-3.5 text-[var(--sector-yellow)]" /> 生成 Entry List
            </Button>
          )}
        </div>
      )}

      {/* Non-blocking Capacity Warning Banner */}
      {showCapacityWarning && (
        <div
          className="flex flex-col sm:flex-row sm:items-center justify-between gap-2 rounded-md border px-4 py-3 text-sm leading-relaxed"
          style={{
            backgroundColor: "var(--alert-warn-bg)",
            borderColor: "var(--alert-warn-border)",
            color: "var(--alert-warn-text)",
          }}
        >
          <div className="flex items-start gap-2 min-w-0">
            <AlertTriangle className="size-4 shrink-0 mt-1" />
            <span>
              最大人数 <strong className="tabular-telemetry">{cfg.server.maxClients}</strong> 超过 Entry List 车位数{" "}
              <strong className="tabular-telemetry">{cfg.entryList.length}</strong>，实际最多{" "}
              <strong className="tabular-telemetry">{cfg.entryList.length}</strong> 人可进。
            </span>
          </div>
          <Button
            size="sm"
            variant="secondary"
            onClick={handleAutoGenerateEntryList}
            className="shrink-0"
          >
            <Sparkles className="h-3.5 w-3.5 text-[var(--sector-yellow)]" /> 生成 Entry List
          </Button>
        </div>
      )}

      {/* Presets Card */}
      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <BookmarkPlus className="size-4 text-[#e10600]" />
            <CardTitle>赛事预设</CardTitle>
            <CountPill count={presets.length} />
          </div>
          <div className="flex items-center gap-2 w-full sm:w-auto">
            <Input
              value={presetName}
              onChange={(e) => setPresetName(e.target.value)}
              placeholder="新预设名称..."
              className="h-8 sm:w-48"
            />
            <Button
              size="sm"
              variant="secondary"
              disabled={!presetName.trim() || createPresetMutation.isPending}
              onClick={() => {
                if (!validateBeforeSave(cfg)) return;
                createPresetMutation.mutate({ name: presetName.trim(), config: cfg });
              }}
            >
              <BookmarkPlus className="h-3.5 w-3.5" /> 存为预设
            </Button>
          </div>
        </CardHeader>
        <CardContent className="p-4 sm:p-5">
          {presets.length === 0 ? (
            <EmptyState
              icon={BookmarkPlus}
              title="暂无已保存预设"
              description="输入预设名称后可将当前赛事配置保存为预设。"
            />
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
              {presets.map((p) => (
                <div
                  key={p.id}
                  className="flex items-center justify-between gap-2 rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-3 py-2.5 text-sm"
                >
                  <div className="min-w-0">
                    <div className="font-semibold text-[var(--text-primary)] truncate">{p.name}</div>
                    <div className="text-xs text-[var(--text-muted)]">
                      更新于 {formatTimestamp(p.updatedAt)}
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={!managed || saveConfigMutation.isPending || applyPresetMutation.isPending}
                      title={!managed ? "只读观察模式下已锁定预设写入" : undefined}
                      onClick={() => {
                        if (
                          isDirty &&
                          !window.confirm(
                            "当前赛事配置有未保存修改，应用预设将覆盖当前表单并重启应用到服务器，确定继续吗？"
                          )
                        ) {
                          return;
                        }
                        applyPresetMutation.mutate(p.id);
                      }}
                    >
                      <Check className="h-3.5 w-3.5" /> 应用
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={deletePresetMutation.isPending}
                      onClick={() => deletePresetMutation.mutate(p.id)}
                    >
                      <Trash2 className="h-3.5 w-3.5 text-[var(--accent-text)]" />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* General Settings + Track/Cars Selectors */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Settings2 className="size-4 text-[#e10600]" />
            <CardTitle>基础与辅助设置</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
            <div className="sm:col-span-2">
              <label
                title="NAME"
                className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
              >
                服务器名称
              </label>
              <Input value={cfg.server.name} onChange={(e) => updateServer("name", e.target.value)} />
            </div>
            <div>
              <label
                title="PASSWORD"
                className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
              >
                进服密码
              </label>
              <Input
                value={cfg.server.password}
                onChange={(e) => updateServer("password", e.target.value)}
              />
            </div>
            <div>
              <label
                title="ADMIN_PASSWORD"
                className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
              >
                Admin 密码
              </label>
              <Input
                type="password"
                value={cfg.server.adminPassword}
                onChange={(e) => updateServer("adminPassword", e.target.value)}
              />
            </div>
          </div>

          {/* 2. Track & Layout Dual-Column Preview Panel */}
          <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-4">
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
              <div className="lg:col-span-7 flex flex-col justify-between gap-3">
                <div className="space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-semibold tracking-wide text-[var(--text-secondary)]">
                      赛道与布局
                    </span>
                    {selectedTrackGroup ? (
                      <Badge variant="outline" className="tabular-telemetry">
                        {formatTrackName(
                          trackMap.get(activeTrackId)?.name,
                          activeTrackId
                        )}
                      </Badge>
                    ) : cfg.server.track ? (
                      <Badge variant="yellow">未扫描到</Badge>
                    ) : null}
                  </div>

                  {/* Searchable Track Selector */}
                  <div className="relative" ref={trackDropdownRef}>
                    <label
                      title="TRACK"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      赛道
                    </label>
                    <button
                      type="button"
                      onClick={() => {
                        setTrackDropdownOpen((o) => {
                          if (o) setHoverTrackId(null);
                          return !o;
                        });
                      }}
                      className="flex h-9 w-full items-center justify-between gap-2 rounded-md border border-[var(--border-subtle)] bg-[var(--bg-base)] px-3 text-left text-sm text-[var(--text-primary)] hover:border-[var(--border-strong)] focus:border-[#e10600] focus:outline-none cursor-pointer"
                    >
                      <div className="flex items-center gap-2 min-w-0">
                        <span className="truncate font-medium">
                          {selectedTrackGroup
                            ? selectedTrackGroup.displayName
                            : prettyContentName(cfg.server.track)}
                        </span>
                        <span className="tabular-telemetry text-xs text-[var(--text-muted)] truncate">
                          {cfg.server.track}
                        </span>
                      </div>
                      <ChevronDown className="h-4 w-4 text-[var(--text-muted)] shrink-0" />
                    </button>

                    {trackDropdownOpen && (
                      <div
                        className="absolute left-0 right-0 z-30 mt-1 rounded-md border border-[var(--border-strong)] bg-[var(--bg-surface)] shadow-2xl"
                        onMouseLeave={() => setHoverTrackId(null)}
                      >
                        <div className="border-b border-[var(--border-subtle)] p-2">
                          <div className="relative">
                            <Search className="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
                            <Input
                              value={trackSearch}
                              onChange={(e) => setTrackSearch(e.target.value)}
                              placeholder="搜索赛道名或 ID..."
                              className="h-8 pl-8 text-sm"
                              autoFocus
                            />
                          </div>
                        </div>
                        <div className="max-h-60 overflow-y-auto p-1 space-y-0.5">
                          {filteredTrackGroups.length === 0 ? (
                            <div className="py-4 text-center text-sm text-[var(--text-muted)]">
                              无匹配赛道
                            </div>
                          ) : (
                            filteredTrackGroups.map((g) => {
                              const isSelected = g.track === cfg.server.track;
                              const firstReady =
                                g.layouts.find((l) => l.ready !== false) ?? g.layouts[0];
                              return (
                                <button
                                  key={g.track}
                                  type="button"
                                  disabled={g.allUnready}
                                  onMouseEnter={() =>
                                    setHoverTrackId(firstReady?.id ?? g.track)
                                  }
                                  onClick={() => {
                                    setCfg((prev) =>
                                      prev
                                        ? {
                                            ...prev,
                                            server: {
                                              ...prev.server,
                                              track: g.track,
                                              configTrack: firstReady?.layout ?? "",
                                            },
                                          }
                                        : prev
                                    );
                                    setHoverTrackId(null);
                                    setTrackDropdownOpen(false);
                                    setTrackSearch("");
                                  }}
                                  className={cn(
                                    "flex w-full items-center justify-between gap-2 rounded px-2.5 py-2 text-left text-sm transition-colors",
                                    g.allUnready
                                      ? "bg-[var(--bg-elevated)] cursor-not-allowed text-[var(--text-muted)]"
                                      : isSelected
                                        ? "bg-[#e10600]/15 text-[var(--text-primary)] cursor-pointer"
                                        : "text-[var(--text-primary)] hover:bg-[var(--bg-hover)] cursor-pointer"
                                  )}
                                >
                                  <div className="min-w-0">
                                    <div className="font-medium truncate">{g.displayName}</div>
                                    <div className="tabular-telemetry text-xs text-[var(--text-muted)] truncate">
                                      {g.track}
                                      {g.layouts.length > 1
                                        ? ` · ${g.layouts.length} 个布局`
                                        : ""}
                                    </div>
                                  </div>
                                  {g.allUnready ? (
                                    <Badge variant="red" className="shrink-0">
                                      缺少数据
                                    </Badge>
                                  ) : isSelected ? (
                                    <Check className="h-4 w-4 text-[#e10600] shrink-0" />
                                  ) : null}
                                </button>
                              );
                            })
                          )}
                        </div>
                      </div>
                    )}
                  </div>

                  {/* Linked Track Layout Selector + Quick Layout Pills */}
                  <div className="space-y-2">
                    <label
                      title="CONFIG_TRACK"
                      className="block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      赛道布局
                    </label>
                    {onlySingleDefaultLayout ||
                    (selectedLayouts.length === 0 && !cfg.server.configTrack) ? (
                      <Select disabled value="">
                        <option value="">默认</option>
                      </Select>
                    ) : (
                      <Select
                        value={cfg.server.configTrack}
                        onChange={(e) => updateServer("configTrack", e.target.value)}
                      >
                        {selectedLayouts.map((l) => {
                          const isDefault = l.layout === "";
                          const unready = l.ready === false;
                          const label = isDefault
                            ? "默认"
                            : `${getDisplayContentName(l.name, l.layout)} · ${l.layout}`;
                          return (
                            <option key={l.id} value={l.layout} disabled={unready}>
                              {unready ? `${label} · 缺少数据` : label}
                            </option>
                          );
                        })}
                        {!currentConfigTrackInLayouts && (
                          <option value={cfg.server.configTrack}>
                            {cfg.server.configTrack ? cfg.server.configTrack : "默认"}
                          </option>
                        )}
                      </Select>
                    )}

                    {selectedLayouts.length > 1 && (
                      <div
                        className="flex flex-wrap gap-1.5 pt-0.5"
                        onMouseLeave={() => setHoverTrackId(null)}
                      >
                        {selectedLayouts.map((l) => {
                          const isActive = l.layout === cfg.server.configTrack;
                          const unready = l.ready === false;
                          const pillLabel = l.layout
                            ? prettyContentName(l.layout)
                            : "默认";
                          return (
                            <button
                              key={l.id}
                              type="button"
                              disabled={unready}
                              onMouseEnter={() => setHoverTrackId(l.id)}
                              onClick={() => updateServer("configTrack", l.layout)}
                              className={cn(
                                "rounded-md border px-2.5 py-1 text-xs font-semibold transition-colors",
                                unready
                                  ? "border-[var(--border-subtle)] bg-[var(--bg-elevated)] text-[var(--text-muted)] cursor-not-allowed opacity-60"
                                  : isActive
                                    ? "border-[#e10600] bg-[#e10600] text-white cursor-pointer"
                                    : "border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] cursor-pointer"
                              )}
                            >
                              {pillLabel}
                            </button>
                          );
                        })}
                      </div>
                    )}
                  </div>
                </div>

                <div>
                  <label
                    title="MAX_CLIENTS"
                    className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                  >
                    最大人数
                  </label>
                  <Input
                    type="number"
                    min={1}
                    max={64}
                    value={cfg.server.maxClients}
                    onChange={(e) => updateServer("maxClients", Number(e.target.value))}
                  />
                </div>
              </div>

              {/* Right 16:9 Track & Layout Preview Card */}
              <div className="lg:col-span-5 flex flex-col justify-between rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5 gap-3">
                {previewTrack ? (
                  <>
                    <div className="space-y-3">
                      <div className="relative aspect-video w-full overflow-hidden rounded-md border border-[var(--border-subtle)] bg-[#12141a]">
                        {showTrackPreviewImg && (
                          <img
                            src={getTrackPreviewUrl(previewTrackId)}
                            alt={formatTrackName(previewTrack.name, previewTrack.id)}
                            onError={() => setTrackPreviewError(true)}
                            className={cn(
                              "h-full w-full object-cover",
                              showTrackOutlineImg && "brightness-[0.72]"
                            )}
                          />
                        )}
                        {showTrackOutlineImg && (
                          <img
                            src={getTrackOutlineUrl(previewTrackId)}
                            alt=""
                            onError={() => setTrackOutlineError(true)}
                            className="pointer-events-none absolute inset-0 h-full w-full object-contain p-4 drop-shadow-[0_2px_10px_rgba(0,0,0,0.9)]"
                          />
                        )}
                        {!showTrackPreviewImg &&
                          !showTrackOutlineImg &&
                          (showTrackMapFallback ? (
                            <img
                              src={`/api/tracks/${encodeURIComponent(previewTrackId)}/map.png`}
                              alt={formatTrackName(previewTrack.name, previewTrack.id)}
                              onError={() => setTrackMapFallbackError(true)}
                              className="h-full w-full object-contain p-3"
                            />
                          ) : (
                            <div className="flex h-full w-full flex-col items-center justify-center gap-2 text-[#9ca3af]">
                              <MapPin className="h-7 w-7 opacity-70" />
                              <span className="text-xs">暂无赛道预览</span>
                            </div>
                          ))}
                      </div>

                      <div className="space-y-1.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="text-base font-semibold text-[var(--text-primary)]">
                            {formatTrackName(previewTrack.name, previewTrack.id)}
                          </span>
                          {previewTrack.ready === false ? (
                            <Badge variant="red">缺少数据</Badge>
                          ) : previewTrack.layout ? (
                            <Badge variant="accent">
                              {prettyContentName(previewTrack.layout)}
                            </Badge>
                          ) : (
                            <Badge variant="outline">默认布局</Badge>
                          )}
                        </div>
                        <div className="tabular-telemetry text-xs text-[var(--text-muted)] break-all">
                          {previewTrack.id}
                        </div>
                      </div>
                    </div>

                    <div className="grid grid-cols-3 gap-2">
                      <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 py-1.5">
                        <div className="text-xs text-[var(--text-muted)]">长度</div>
                        <div className="tabular-telemetry text-xs font-semibold text-[var(--text-primary)] truncate">
                          {previewTrack.lengthM > 0
                            ? `${(previewTrack.lengthM / 1000).toFixed(2)} km`
                            : "—"}
                        </div>
                      </div>
                      <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 py-1.5">
                        <div className="text-xs text-[var(--text-muted)]">维修区车位</div>
                        <div className="tabular-telemetry text-xs font-semibold text-[var(--text-primary)] truncate">
                          {previewTrack.pitboxes ? String(previewTrack.pitboxes) : "—"}
                        </div>
                      </div>
                      <div
                        className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 py-1.5"
                        title={
                          [previewTrack.country, previewTrack.city, trackRunLabel]
                            .filter(Boolean)
                            .join(" · ") || undefined
                        }
                      >
                        <div className="text-xs text-[var(--text-muted)]">地区 / 方向</div>
                        <div className="text-xs font-semibold text-[var(--text-primary)] truncate">
                          {trackRegionOrRun}
                        </div>
                      </div>
                    </div>
                  </>
                ) : (
                  <EmptyState
                    icon={MapPin}
                    title="未选择赛道"
                    description="在左侧选择或悬停赛道即可预览航拍图与赛道轮廓。"
                  />
                )}
              </div>
            </div>
          </div>

          {/* 3. Multi-select Cars with Left Checklist + Right Preview Card */}
          <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-4 space-y-3">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
              <div className="flex items-center gap-2">
                <span
                  title="CARS"
                  className="text-xs font-semibold tracking-wide text-[var(--text-secondary)]"
                >
                  可用车型
                </span>
                <CountPill count={cfg.server.cars.length} />
                {cfg.server.cars.length === 0 && <Badge variant="red">必选至少 1 款</Badge>}
              </div>
              <Button
                size="sm"
                variant="secondary"
                onClick={handleAutoGenerateEntryList}
                disabled={cfg.server.cars.length === 0}
              >
                <Sparkles className="h-3.5 w-3.5 text-[var(--sector-yellow)]" />
                生成 Entry List
              </Button>
            </div>

            {/* Selected Car Chips */}
            {cfg.server.cars.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {cfg.server.cars.map((model) => {
                  const info = carMap.get(model);
                  const disp = getDisplayContentName(info?.name, model);
                  const isPreviewing = activePreviewModel === model;
                  return (
                    <span
                      key={model}
                      className={cn(
                        "inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs",
                        isPreviewing
                          ? "border-[#e10600] bg-[var(--bg-surface)] text-[var(--text-primary)]"
                          : "border-[var(--border-strong)] bg-[var(--bg-elevated)] text-[var(--text-primary)]"
                      )}
                    >
                      <button
                        type="button"
                        onClick={() => setPreviewModel(model)}
                        className="inline-flex items-center gap-1.5 cursor-pointer hover:underline"
                      >
                        <span className="font-medium">{disp}</span>
                        <span className="tabular-telemetry text-xs text-[var(--text-muted)]">
                          {model}
                        </span>
                      </button>
                      {info && info.hasDataAcd === false && <Badge variant="yellow">无校验</Badge>}
                      <button
                        type="button"
                        aria-label={`移除 ${disp}`}
                        onClick={() => toggleCar(model)}
                        className="rounded p-0.5 text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] cursor-pointer"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </span>
                  );
                })}
              </div>
            )}

            {/* Left Checklist + Right Car Preview Panel */}
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
              <div className="lg:col-span-7 flex flex-col gap-2">
                <div className="relative">
                  <Search className="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-[var(--text-muted)]" />
                  <Input
                    value={carSearch}
                    onChange={(e) => setCarSearch(e.target.value)}
                    placeholder="搜索车型名称、品牌或 model ID..."
                    className="h-8 pl-8 text-sm"
                  />
                </div>
                <div className="max-h-72 flex-1 overflow-y-auto rounded border border-[var(--border-subtle)] bg-[var(--bg-surface)] divide-y divide-[var(--border-subtle)]">
                  {filteredCars.length === 0 ? (
                    <EmptyState
                      icon={Car}
                      title="未找到匹配车辆"
                      description="尝试调整搜索关键词。"
                      className="py-8"
                    />
                  ) : (
                    filteredCars.map((car) => {
                      const checked = selectedCarSet.has(car.model);
                      const isPreview = activePreviewModel === car.model;
                      const disp = getDisplayContentName(car.name, car.model);
                      return (
                        <div
                          key={car.model}
                          onMouseEnter={() => setPreviewModel(car.model)}
                          className={cn(
                            "flex items-center justify-between gap-2 px-3 py-2.5 text-sm transition-colors hover:bg-[var(--bg-hover)]",
                            isPreview && "ring-1 ring-inset ring-[#e10600]/65 bg-[var(--bg-hover)]"
                          )}
                          style={checked ? { backgroundColor: "var(--row-selected-bg)" } : undefined}
                        >
                          <div className="flex items-center gap-2.5 min-w-0 flex-1">
                            <input
                              type="checkbox"
                              aria-label={`选择 ${disp}`}
                              checked={checked}
                              onFocus={() => setPreviewModel(car.model)}
                              onChange={() => {
                                setPreviewModel(car.model);
                                toggleCar(car.model);
                              }}
                              className="h-4 w-4 accent-[#e10600] rounded cursor-pointer shrink-0"
                            />
                            <button
                              type="button"
                              onClick={() => setPreviewModel(car.model)}
                              onFocus={() => setPreviewModel(car.model)}
                              className="min-w-0 flex-1 text-left cursor-pointer focus-visible:outline-none focus-visible:underline"
                            >
                              <span className="font-medium text-[var(--text-primary)]">{disp}</span>
                              <span className="ml-2 tabular-telemetry text-xs text-[var(--text-muted)] break-all">
                                {car.model}
                              </span>
                            </button>
                          </div>
                          {car.hasDataAcd === false && (
                            <Badge variant="yellow" className="shrink-0">
                              无校验
                            </Badge>
                          )}
                        </div>
                      );
                    })
                  )}
                </div>
              </div>

              {/* Right Car Preview Card */}
              <div className="lg:col-span-5 flex flex-col justify-between rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5 gap-3">
                {previewCar ? (
                  <>
                    <div className="space-y-3">
                      <div className="relative aspect-video w-full overflow-hidden rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)]">
                        {previewCar.hasPreview !== false && !previewImgError ? (
                          <img
                            src={getCarPreviewUrl(previewCar.model)}
                            alt={getDisplayContentName(previewCar.name, previewCar.model)}
                            onError={() => setPreviewImgError(true)}
                            className="h-full w-full object-cover"
                          />
                        ) : (
                          <CarSilhouetteFallback />
                        )}

                        {previewCar.hasBadge !== false && !badgeImgError && (
                          <img
                            src={getCarBadgeUrl(previewCar.model)}
                            alt=""
                            onError={() => setBadgeImgError(true)}
                            className="absolute left-2.5 top-2.5 h-8 w-8 rounded-full border border-white/25 bg-black/55 object-contain p-0.5 shadow"
                          />
                        )}
                      </div>

                      <div className="space-y-1.5">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="text-base font-semibold text-[var(--text-primary)]">
                            {getDisplayContentName(previewCar.name, previewCar.model)}
                          </span>
                          {previewCar.brand && <Badge variant="outline">{previewCar.brand}</Badge>}
                          {previewCar.class && <Badge variant="accent">{previewCar.class}</Badge>}
                        </div>
                        <div className="tabular-telemetry text-xs text-[var(--text-muted)] break-all">
                          {previewCar.model}
                        </div>
                      </div>

                      {previewCar.specs &&
                        (previewCar.specs.bhp ||
                          previewCar.specs.weight ||
                          previewCar.specs.topSpeed) && (
                          <div className="grid grid-cols-3 gap-2">
                            <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 py-1.5">
                              <div className="text-xs text-[var(--text-muted)]">马力</div>
                              <div className="tabular-telemetry text-xs font-semibold text-[var(--text-primary)] truncate">
                                {previewCar.specs.bhp || "—"}
                              </div>
                            </div>
                            <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 py-1.5">
                              <div className="text-xs text-[var(--text-muted)]">车重</div>
                              <div className="tabular-telemetry text-xs font-semibold text-[var(--text-primary)] truncate">
                                {previewCar.specs.weight || "—"}
                              </div>
                            </div>
                            <div className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] px-2.5 py-1.5">
                              <div className="text-xs text-[var(--text-muted)]">极速</div>
                              <div className="tabular-telemetry text-xs font-semibold text-[var(--text-primary)] truncate">
                                {previewCar.specs.topSpeed || "—"}
                              </div>
                            </div>
                          </div>
                        )}
                    </div>

                    <Button
                      size="sm"
                      variant={selectedCarSet.has(previewCar.model) ? "secondary" : "primary"}
                      onClick={() => toggleCar(previewCar.model)}
                      className="w-full"
                    >
                      {selectedCarSet.has(previewCar.model) ? (
                        <>
                          <Check className="h-3.5 w-3.5 text-[var(--sector-green)]" /> 已选（点击移除）
                        </>
                      ) : (
                        <>
                          <Plus className="h-3.5 w-3.5" /> 选择该车
                        </>
                      )}
                    </Button>
                  </>
                ) : (
                  <EmptyState
                    icon={Car}
                    title="未选中车型"
                    description="在左侧悬停或点击任意车辆即可查看预览图与参数。"
                  />
                )}
              </div>
            </div>
          </div>

          {/* 4. Legal Tyres Toggle Chips */}
          <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5 space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span
                  title="LEGAL_TYRES"
                  className="text-xs font-semibold tracking-wide text-[var(--text-secondary)]"
                >
                  允许轮胎
                </span>
                <span className="tabular-telemetry text-xs text-[var(--text-muted)]">
                  {cfg.server.legalTyres ? cfg.server.legalTyres : "全部允许"}
                </span>
              </div>
              <Button
                size="sm"
                variant={cfg.server.legalTyres === "" ? "primary" : "outline"}
                onClick={handleAllowAllTyres}
              >
                全部允许
              </Button>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {STANDARD_TYRES.map((code) => {
                const active = activeStandardTyres.has(code);
                return (
                  <button
                    key={code}
                    type="button"
                    onClick={() => toggleTyreChip(code)}
                    className={cn(
                      "rounded border px-2.5 py-1 tabular-telemetry text-xs font-semibold transition-colors cursor-pointer",
                      active
                        ? "border-[#e10600] bg-[#e10600] text-white"
                        : "border-[var(--border-strong)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)]"
                    )}
                  >
                    {code}
                  </button>
                );
              })}
            </div>
            <div className="flex flex-col sm:flex-row sm:items-center gap-2 pt-1">
              <span className="text-xs text-[var(--text-secondary)] shrink-0">自定义轮胎代码:</span>
              <Input
                value={customTyreInput}
                onChange={(e) => {
                  const val = e.target.value;
                  setCustomTyreInput(val);
                  syncLegalTyres(activeStandardTyres, val);
                }}
                placeholder="例如 V10;D，分号或逗号分隔"
                className="h-8 sm:max-w-xs"
              />
            </div>
          </div>

          {/* 5. Sun Angle, 6. Start Rule, Ports & Multipliers */}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
            <div>
              <label
                title="SUN_ANGLE"
                className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
              >
                比赛时间
              </label>
              <Select
                value={matchedSunOption ? String(cfg.server.sunAngle) : "__custom__"}
                onChange={(e) => {
                  if (e.target.value !== "__custom__") {
                    updateServer("sunAngle", Number(e.target.value));
                  }
                }}
              >
                {SUN_TIME_OPTIONS.map((opt) => (
                  <option key={opt.label} value={String(opt.angle)}>
                    {opt.label}
                  </option>
                ))}
                {!matchedSunOption && (
                  <option value="__custom__">自定义 {cfg.server.sunAngle}</option>
                )}
              </Select>
            </div>

            <div>
              <label
                title="START_RULE"
                className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
              >
                起步规则
              </label>
              <Select
                value={String(cfg.server.startRule)}
                onChange={(e) => updateServer("startRule", Number(e.target.value))}
              >
                <option value="0">0 = 锁车起步</option>
                <option value="1">1 = 传送回位</option>
                <option value="2">2 = 通过维修区罚时</option>
              </Select>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                出界轮数 / 时间倍率
              </label>
              <div className="grid grid-cols-2 gap-1.5">
                <Input
                  type="number"
                  value={cfg.server.allowedTyresOut}
                  onChange={(e) => updateServer("allowedTyresOut", Number(e.target.value))}
                />
                <Input
                  type="number"
                  value={cfg.server.timeOfDayMult}
                  onChange={(e) => updateServer("timeOfDayMult", Number(e.target.value))}
                />
              </div>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                油耗 / 胎耗 / 车损 %
              </label>
              <div className="grid grid-cols-3 gap-1.5">
                <Input
                  type="number"
                  value={cfg.server.fuelRate}
                  onChange={(e) => updateServer("fuelRate", Number(e.target.value))}
                />
                <Input
                  type="number"
                  value={cfg.server.tyreWearRate}
                  onChange={(e) => updateServer("tyreWearRate", Number(e.target.value))}
                />
                <Input
                  type="number"
                  value={cfg.server.damageMultiplier}
                  onChange={(e) => updateServer("damageMultiplier", Number(e.target.value))}
                />
              </div>
            </div>

            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                UDP / TCP / HTTP 端口
              </label>
              <div className="grid grid-cols-3 gap-1.5">
                <Input
                  type="number"
                  value={cfg.server.udpPort}
                  onChange={(e) => updateServer("udpPort", Number(e.target.value))}
                />
                <Input
                  type="number"
                  value={cfg.server.tcpPort}
                  onChange={(e) => updateServer("tcpPort", Number(e.target.value))}
                />
                <Input
                  type="number"
                  value={cfg.server.httpPort}
                  onChange={(e) => updateServer("httpPort", Number(e.target.value))}
                />
              </div>
            </div>
          </div>

          <div className="flex flex-wrap gap-4 pt-3 border-t border-[var(--border-subtle)]">
            <Switch
              label="允许 ABS"
              checked={cfg.server.absAllowed > 0}
              onCheckedChange={(v) => updateServer("absAllowed", v ? 1 : 0)}
            />
            <Switch
              label="允许 TC"
              checked={cfg.server.tcAllowed > 0}
              onCheckedChange={(v) => updateServer("tcAllowed", v ? 1 : 0)}
            />
            <Switch
              label="车身稳定"
              checked={cfg.server.stabilityAllowed > 0}
              onCheckedChange={(v) => updateServer("stabilityAllowed", v ? 1 : 0)}
            />
            <Switch
              label="自动离合"
              checked={cfg.server.autoclutchAllowed > 0}
              onCheckedChange={(v) => updateServer("autoclutchAllowed", v ? 1 : 0)}
            />
            <Switch
              label="暖胎毯"
              checked={cfg.server.tyreBlanketsAllowed > 0}
              onCheckedChange={(v) => updateServer("tyreBlanketsAllowed", v ? 1 : 0)}
            />
            <Switch
              label="强制虚拟后视镜"
              checked={cfg.server.forceVirtualMirror > 0}
              onCheckedChange={(v) => updateServer("forceVirtualMirror", v ? 1 : 0)}
            />
            <Switch
              label="Pickup 模式"
              checked={cfg.server.pickupModeEnabled > 0}
              onCheckedChange={(v) => updateServer("pickupModeEnabled", v ? 1 : 0)}
            />
            <Switch
              label="循环会话"
              checked={cfg.server.loopMode > 0}
              onCheckedChange={(v) => updateServer("loopMode", v ? 1 : 0)}
            />
          </div>
        </CardContent>
      </Card>

      {/* Sessions */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Timer className="size-4 text-[#e10600]" />
            <CardTitle>赛程环节</CardTitle>
          </div>
        </CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-3 gap-3">
          {(["practice", "qualify", "race"] as const).map((kind) => {
            const blk = cfg.sessions[kind];
            const label =
              kind === "practice" ? "Practice" : kind === "qualify" ? "Qualify" : "Race";
            return (
              <div
                key={kind}
                className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3.5 space-y-3"
              >
                <div className="flex items-center justify-between">
                  <span className="text-sm font-semibold text-[var(--text-primary)]">{label}</span>
                  <Switch
                    checked={blk.enabled}
                    onCheckedChange={(v) => updateSession(kind, { enabled: v })}
                  />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                    名称
                  </label>
                  <Input
                    value={blk.name}
                    onChange={(e) => updateSession(kind, { name: e.target.value })}
                  />
                </div>
                <div className="grid grid-cols-3 gap-2">
                  <div>
                    <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                      时长
                    </label>
                    <Input
                      type="number"
                      value={blk.time}
                      onChange={(e) => updateSession(kind, { time: Number(e.target.value) })}
                    />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                      圈数
                    </label>
                    <Input
                      type="number"
                      value={blk.laps}
                      onChange={(e) => updateSession(kind, { laps: Number(e.target.value) })}
                    />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                      等待秒
                    </label>
                    <Input
                      type="number"
                      value={blk.waitTime}
                      onChange={(e) => updateSession(kind, { waitTime: Number(e.target.value) })}
                    />
                  </div>
                </div>
              </div>
            );
          })}
        </CardContent>
      </Card>

      {/* Dynamic Track + Weather */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <Card className="lg:col-span-4">
          <CardHeader>
            <div className="flex items-center gap-2">
              <Gauge className="size-4 text-[#e10600]" />
              <CardTitle>动态赛道 (Grip)</CardTitle>
            </div>
          </CardHeader>
          <CardContent className="grid grid-cols-2 gap-3">
            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                初始抓地力 %
              </label>
              <Input
                type="number"
                value={cfg.dynamicTrack.sessionStart}
                onChange={(e) =>
                  setCfg({
                    ...cfg,
                    dynamicTrack: { ...cfg.dynamicTrack, sessionStart: Number(e.target.value) },
                  })
                }
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                随机波动 %
              </label>
              <Input
                type="number"
                value={cfg.dynamicTrack.randomness}
                onChange={(e) =>
                  setCfg({
                    ...cfg,
                    dynamicTrack: { ...cfg.dynamicTrack, randomness: Number(e.target.value) },
                  })
                }
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                会话继承 %
              </label>
              <Input
                type="number"
                value={cfg.dynamicTrack.sessionTransfer}
                onChange={(e) =>
                  setCfg({
                    ...cfg,
                    dynamicTrack: { ...cfg.dynamicTrack, sessionTransfer: Number(e.target.value) },
                  })
                }
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                每圈增益
              </label>
              <Input
                type="number"
                value={cfg.dynamicTrack.lapGain}
                onChange={(e) =>
                  setCfg({
                    ...cfg,
                    dynamicTrack: { ...cfg.dynamicTrack, lapGain: Number(e.target.value) },
                  })
                }
              />
            </div>
          </CardContent>
        </Card>

        <Card className="lg:col-span-8">
          <CardHeader>
            <div className="flex items-center gap-2">
              <CloudSun className="size-4 text-[#e10600]" />
              <CardTitle>天气与光照</CardTitle>
              <CountPill count={cfg.weather.length} />
            </div>
            <Button
              size="sm"
              variant="secondary"
              onClick={() =>
                setCfg({
                  ...cfg,
                  weather: [
                    ...cfg.weather,
                    {
                      graphics: "3_clear",
                      baseTemperatureAmbient: 22,
                      baseTemperatureRoad: 28,
                      variationAmbient: 1,
                      variationRoad: 1,
                      windBaseSpeedMin: 0,
                      windBaseSpeedMax: 5,
                      windBaseDirection: 0,
                      windVariationDirection: 15,
                    },
                  ],
                })
              }
            >
              <Plus className="h-3.5 w-3.5" /> 添加天气
            </Button>
          </CardHeader>
          <CardContent className="space-y-2.5">
            {cfg.weather.map((w, idx) => {
              const isCustom = customWeatherIdx[idx] ?? !STANDARD_WEATHER_IDS.has(w.graphics);
              return (
                <div
                  key={idx}
                  className="rounded border border-[var(--border-subtle)] bg-[var(--bg-subtle)] p-3 space-y-2.5"
                >
                  <div className="grid grid-cols-2 sm:grid-cols-5 gap-2.5 items-end">
                    <div className="col-span-2 sm:col-span-1">
                      <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                        天气预设
                      </label>
                      <Select
                        value={isCustom ? "__custom__" : w.graphics}
                        onChange={(e) => {
                          if (e.target.value === "__custom__") {
                            setCustomWeatherIdx((prev) => ({ ...prev, [idx]: true }));
                          } else {
                            setCustomWeatherIdx((prev) => ({ ...prev, [idx]: false }));
                            updateWeather(idx, { graphics: e.target.value });
                          }
                        }}
                      >
                        {WEATHER_PRESETS.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.id} · {p.label}
                          </option>
                        ))}
                        <option value="__custom__">自定义</option>
                      </Select>
                    </div>
                    <div>
                      <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                        环境温度
                      </label>
                      <Input
                        type="number"
                        value={w.baseTemperatureAmbient}
                        onChange={(e) =>
                          updateWeather(idx, { baseTemperatureAmbient: Number(e.target.value) })
                        }
                      />
                    </div>
                    <div>
                      <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                        赛道温度
                      </label>
                      <Input
                        type="number"
                        value={w.baseTemperatureRoad}
                        onChange={(e) =>
                          updateWeather(idx, { baseTemperatureRoad: Number(e.target.value) })
                        }
                      />
                    </div>
                    <div>
                      <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                        最大风速
                      </label>
                      <Input
                        type="number"
                        value={w.windBaseSpeedMax}
                        onChange={(e) =>
                          updateWeather(idx, { windBaseSpeedMax: Number(e.target.value) })
                        }
                      />
                    </div>
                    <div className="flex justify-end">
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={cfg.weather.length <= 1}
                        onClick={() =>
                          setCfg({ ...cfg, weather: cfg.weather.filter((_, i) => i !== idx) })
                        }
                      >
                        <Trash2 className="h-3.5 w-3.5 text-[var(--accent-text)]" /> 删除
                      </Button>
                    </div>
                  </div>
                  {isCustom && (
                    <div className="flex items-center gap-2">
                      <span className="text-xs text-[var(--text-secondary)] shrink-0">
                        自定义天气 ID:
                      </span>
                      <Input
                        value={w.graphics}
                        placeholder="例如 sol_01_clear"
                        onChange={(e) => updateWeather(idx, { graphics: e.target.value })}
                        className="h-8 sm:max-w-xs"
                      />
                    </div>
                  )}
                </div>
              );
            })}
          </CardContent>
        </Card>
      </div>

      {/* CSP Extras */}
      <Card>
        <CardHeader>
          <div className="flex items-center gap-2">
            <Cpu className="size-4 text-[#e10600]" />
            <CardTitle title="extraCfg">CSP 扩展设置</CardTitle>
          </div>
          <Badge variant="outline">Min CSP v{cfg.extraCfg.minimumCspVersion}</Badge>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <label
                title="minimumCspVersion"
                className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
              >
                最低 CSP 版本号
              </label>
              <Input
                type="number"
                value={cfg.extraCfg.minimumCspVersion}
                onChange={(e) =>
                  setCfg({
                    ...cfg,
                    extraCfg: { ...cfg.extraCfg, minimumCspVersion: Number(e.target.value) },
                  })
                }
              />
            </div>
            <div className="sm:col-span-2">
              <label
                title="serverDescription"
                className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
              >
                服务器简介
              </label>
              <Textarea
                rows={2}
                value={cfg.extraCfg.serverDescription}
                onChange={(e) =>
                  setCfg({
                    ...cfg,
                    extraCfg: { ...cfg.extraCfg, serverDescription: e.target.value },
                  })
                }
              />
            </div>
          </div>

          <div className="flex flex-wrap gap-4 pt-3 border-t border-[var(--border-subtle)]">
            {(
              [
                ["useSteamAuth", "Steam 验证"],
                ["enableWeatherFx", "WeatherFX 天气同步"],
                ["enableRealTime", "实时时间同步"],
                ["enableAi", "启用 AI 车流"],
                ["enableCarReset", "允许车辆复位"],
                ["enableGlobalDrs", "全局 DRS"],
                ["enableUnlimitedP2p", "无限 P2P"],
                ["forceLights", "强制开启车灯"],
              ] as const
            ).map(([k, label]) => (
              <Switch
                key={k}
                label={label}
                checked={cfg.extraCfg[k]}
                onCheckedChange={(v) =>
                  setCfg({ ...cfg, extraCfg: { ...cfg.extraCfg, [k]: v } })
                }
              />
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
