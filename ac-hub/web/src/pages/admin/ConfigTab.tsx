import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookmarkPlus, Check, Plus, Save, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import type { ServerFullConfig, ServerSessionBlock, ServerWeatherItem } from "@/api/types";
import { formatTimestamp } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { Input, Switch, Textarea } from "@/components/ui/FormControls";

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

  const [cfg, setCfg] = useState<ServerFullConfig | null>(null);
  const [carsText, setCarsText] = useState("");
  const [presetName, setPresetName] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (remoteCfg) {
      setCfg(structuredClone(remoteCfg));
      setCarsText((remoteCfg.server.cars || []).join(", "));
    }
  }, [remoteCfg]);

  const notify = (ok: boolean, text: string) => {
    setMsg({ ok, text });
    window.setTimeout(() => setMsg(null), 4500);
  };

  const buildPayload = (): ServerFullConfig | null => {
    if (!cfg) return null;
    return {
      ...cfg,
      server: {
        ...cfg.server,
        cars: carsText
          .split(/[,;\n]/)
          .map((s) => s.trim())
          .filter(Boolean),
      },
    };
  };

  const saveConfigMutation = useMutation({
    mutationFn: () => {
      const payload = buildPayload();
      if (!payload) throw new Error("配置尚未加载");
      return api.saveAdminConfig(payload);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-config"] });
      notify(true, "配置已保存");
    },
    onError: (err) => notify(false, err instanceof Error ? err.message : "保存失败"),
  });

  const createPresetMutation = useMutation({
    mutationFn: () => {
      const payload = buildPayload();
      if (!payload || !presetName.trim()) throw new Error("请填写预设名称");
      return api.createPreset(presetName.trim(), payload);
    },
    onSuccess: () => {
      setPresetName("");
      queryClient.invalidateQueries({ queryKey: ["admin-presets"] });
      notify(true, "已保存为新预设");
    },
    onError: (err) => notify(false, err instanceof Error ? err.message : "创建预设失败"),
  });

  const applyPresetMutation = useMutation({
    mutationFn: (id: string) => api.applyPreset(id),
    onSuccess: () => notify(true, "预设已写入 cfg/ 并应用"),
    onError: (err) => notify(false, err instanceof Error ? err.message : "应用预设失败"),
  });

  const deletePresetMutation = useMutation({
    mutationFn: (id: string) => api.deletePreset(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-presets"] });
      notify(true, "预设已删除");
    },
    onError: (err) => notify(false, err instanceof Error ? err.message : "删除失败"),
  });

  if (isLoading || !cfg) {
    return <div className="py-12 text-center text-sm text-zinc-400">正在加载服务器配置...</div>;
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

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs sm:text-sm text-zinc-400">
          结构化编辑 `server_cfg.ini` 与 `extra_cfg.yml` 字段，并支持预设保存。
        </p>
        <Button
          variant="primary"
          disabled={saveConfigMutation.isPending}
          onClick={() => saveConfigMutation.mutate()}
        >
          <Save className="h-4 w-4" />
          {saveConfigMutation.isPending ? "保存中..." : "保存当前配置"}
        </Button>
      </div>

      {msg && (
        <div
          className={`rounded-md border px-3.5 py-2 text-xs font-medium ${
            msg.ok
              ? "border-[#22c55e]/40 bg-[#22c55e]/10 text-[#4ade80]"
              : "border-red-500/40 bg-red-950/50 text-red-300"
          }`}
        >
          {msg.text}
        </div>
      )}

      {/* Presets Card */}
      <Card>
        <CardHeader className="py-2.5 flex-wrap">
          <CardTitle>赛事预设 (Presets)</CardTitle>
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
              onClick={() => createPresetMutation.mutate()}
            >
              <BookmarkPlus className="h-3.5 w-3.5" /> 存为预设
            </Button>
          </div>
        </CardHeader>
        <CardContent className="p-3">
          {presets.length === 0 ? (
            <div className="text-xs text-zinc-500">暂无已保存预设</div>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
              {presets.map((p) => (
                <div
                  key={p.id}
                  className="flex items-center justify-between gap-2 rounded border border-[#26262b] bg-[#0a0a0b] px-3 py-2 text-xs"
                >
                  <div className="min-w-0">
                    <div className="font-semibold text-zinc-100 truncate">{p.name}</div>
                    <div className="text-[11px] text-zinc-500">更新于 {formatTimestamp(p.updatedAt)}</div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={!managed || applyPresetMutation.isPending}
                      title={!managed ? "Phase A 只读观察模式下不允许重写并重启受控服务 (409)" : undefined}
                      onClick={() => applyPresetMutation.mutate(p.id)}
                    >
                      <Check className="h-3.5 w-3.5" /> 应用
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={deletePresetMutation.isPending}
                      onClick={() => deletePresetMutation.mutate(p.id)}
                    >
                      <Trash2 className="h-3.5 w-3.5 text-red-400" />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Server Basics */}
      <Card>
        <CardHeader className="py-2.5">
          <CardTitle>服务器基本设置与驾驶辅助</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 text-xs">
          <div className="sm:col-span-2">
            <label className="mb-1 block text-zinc-400">服务器名称</label>
            <Input value={cfg.server.name} onChange={(e) => updateServer("name", e.target.value)} />
          </div>
          <div>
            <label className="mb-1 block text-zinc-400">进服密码</label>
            <Input
              value={cfg.server.password}
              onChange={(e) => updateServer("password", e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-zinc-400">游戏内 Admin 密码</label>
            <Input
              type="password"
              value={cfg.server.adminPassword}
              onChange={(e) => updateServer("adminPassword", e.target.value)}
            />
          </div>

          <div>
            <label className="mb-1 block text-zinc-400">赛道 (TRACK)</label>
            <Input value={cfg.server.track} onChange={(e) => updateServer("track", e.target.value)} />
          </div>
          <div>
            <label className="mb-1 block text-zinc-400">赛道布局 (CONFIG_TRACK)</label>
            <Input
              value={cfg.server.configTrack}
              onChange={(e) => updateServer("configTrack", e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-zinc-400">最大人数 (MAX_CLIENTS)</label>
            <Input
              type="number"
              value={cfg.server.maxClients}
              onChange={(e) => updateServer("maxClients", Number(e.target.value))}
            />
          </div>
          <div>
            <label className="mb-1 block text-zinc-400">允许轮胎 (LEGAL_TYRES)</label>
            <Input
              value={cfg.server.legalTyres}
              onChange={(e) => updateServer("legalTyres", e.target.value)}
            />
          </div>

          <div className="sm:col-span-2 lg:col-span-4">
            <label className="mb-1 block text-zinc-400">可用车型列表（逗号分隔）</label>
            <Input value={carsText} onChange={(e) => setCarsText(e.target.value)} />
          </div>

          <div>
            <label className="mb-1 block text-zinc-400">UDP / TCP / HTTP 端口</label>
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

          <div>
            <label className="mb-1 block text-zinc-400">油耗% / 胎耗% / 车损%</label>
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
            <label className="mb-1 block text-zinc-400">出界判定轮数 / 太阳角度</label>
            <div className="grid grid-cols-2 gap-1.5">
              <Input
                type="number"
                value={cfg.server.allowedTyresOut}
                onChange={(e) => updateServer("allowedTyresOut", Number(e.target.value))}
              />
              <Input
                type="number"
                value={cfg.server.sunAngle}
                onChange={(e) => updateServer("sunAngle", Number(e.target.value))}
              />
            </div>
          </div>

          <div>
            <label className="mb-1 block text-zinc-400">时间倍率 / 起步规则</label>
            <div className="grid grid-cols-2 gap-1.5">
              <Input
                type="number"
                value={cfg.server.timeOfDayMult}
                onChange={(e) => updateServer("timeOfDayMult", Number(e.target.value))}
              />
              <Input
                type="number"
                value={cfg.server.startRule}
                onChange={(e) => updateServer("startRule", Number(e.target.value))}
              />
            </div>
          </div>

          <div className="sm:col-span-2 lg:col-span-4 flex flex-wrap gap-4 pt-2 border-t border-[#222228]">
            <Switch
              label="ABS 允许 (1)"
              checked={cfg.server.absAllowed > 0}
              onCheckedChange={(v) => updateServer("absAllowed", v ? 1 : 0)}
            />
            <Switch
              label="TC 允许 (1)"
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
        <CardHeader className="py-2.5">
          <CardTitle>练习 / 排位 / 正赛会话设置</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 md:grid-cols-3 gap-3 text-xs">
          {(["practice", "qualify", "race"] as const).map((kind) => {
            const blk = cfg.sessions[kind];
            const label = kind === "practice" ? "练习赛 Practice" : kind === "qualify" ? "排位赛 Qualify" : "正赛 Race";
            return (
              <div key={kind} className="rounded-md border border-[#26262b] bg-[#0a0a0b] p-3 space-y-2.5">
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-white">{label}</span>
                  <Switch
                    checked={blk.enabled}
                    onCheckedChange={(v) => updateSession(kind, { enabled: v })}
                  />
                </div>
                <div>
                  <label className="mb-1 block text-zinc-400">显示名称</label>
                  <Input
                    value={blk.name}
                    onChange={(e) => updateSession(kind, { name: e.target.value })}
                  />
                </div>
                <div className="grid grid-cols-3 gap-1.5">
                  <div>
                    <label className="mb-1 block text-zinc-400">时长(分)</label>
                    <Input
                      type="number"
                      value={blk.time}
                      onChange={(e) => updateSession(kind, { time: Number(e.target.value) })}
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-zinc-400">圈数</label>
                    <Input
                      type="number"
                      value={blk.laps}
                      onChange={(e) => updateSession(kind, { laps: Number(e.target.value) })}
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-zinc-400">等待(秒)</label>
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
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <Card className="lg:col-span-4">
          <CardHeader className="py-2.5">
            <CardTitle>动态赛道抓地力</CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-2 gap-3 text-xs">
            <div>
              <label className="mb-1 block text-zinc-400">初始 Grip (%)</label>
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
              <label className="mb-1 block text-zinc-400">随机波动 (%)</label>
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
              <label className="mb-1 block text-zinc-400">会话继承 (%)</label>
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
              <label className="mb-1 block text-zinc-400">每圈增益圈数</label>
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
          <CardHeader className="py-2.5">
            <CardTitle>天气组配置 ({cfg.weather.length})</CardTitle>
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
          <CardContent className="space-y-2 text-xs">
            {cfg.weather.map((w, idx) => (
              <div
                key={idx}
                className="grid grid-cols-2 sm:grid-cols-5 gap-2 rounded border border-[#26262b] bg-[#0a0a0b] p-2.5 items-end"
              >
                <div className="col-span-2 sm:col-span-1">
                  <label className="mb-1 block text-zinc-400">预设代码</label>
                  <Input
                    value={w.graphics}
                    onChange={(e) => updateWeather(idx, { graphics: e.target.value })}
                  />
                </div>
                <div>
                  <label className="mb-1 block text-zinc-400">环境温度</label>
                  <Input
                    type="number"
                    value={w.baseTemperatureAmbient}
                    onChange={(e) =>
                      updateWeather(idx, { baseTemperatureAmbient: Number(e.target.value) })
                    }
                  />
                </div>
                <div>
                  <label className="mb-1 block text-zinc-400">赛道温度</label>
                  <Input
                    type="number"
                    value={w.baseTemperatureRoad}
                    onChange={(e) =>
                      updateWeather(idx, { baseTemperatureRoad: Number(e.target.value) })
                    }
                  />
                </div>
                <div>
                  <label className="mb-1 block text-zinc-400">风速 Max</label>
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
                    <Trash2 className="h-3.5 w-3.5 text-red-400" /> 删除
                  </Button>
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>

      {/* CSP extra_cfg */}
      <Card>
        <CardHeader className="py-2.5">
          <CardTitle>AssettoServer CSP 扩展配置 (extraCfg)</CardTitle>
          <Badge variant="outline">Min CSP v{cfg.extraCfg.minimumCspVersion}</Badge>
        </CardHeader>
        <CardContent className="space-y-4 text-xs">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <label className="mb-1 block text-zinc-400">最低 CSP 版本号</label>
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
              <label className="mb-1 block text-zinc-400">服务器简介 (serverDescription)</label>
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

          <div className="flex flex-wrap gap-4 pt-2 border-t border-[#222228]">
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
