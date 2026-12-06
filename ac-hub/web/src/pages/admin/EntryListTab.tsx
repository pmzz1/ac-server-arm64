import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertCircle, ListOrdered, Plus, RotateCcw, Save, Sparkles, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import type { ServerEntrySlot, ServerFullConfig } from "@/api/types";
import { cn } from "@/lib/cn";
import { generateEntryList, getDisplayContentName } from "@/lib/contentFormat";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input, Select } from "@/components/ui/FormControls";

export function EntryListTab() {
  const queryClient = useQueryClient();
  const { data: remoteCfg, isLoading } = useQuery({
    queryKey: ["admin-config"],
    queryFn: api.getAdminConfig,
  });
  const { data: content } = useQuery({
    queryKey: ["admin-content"],
    queryFn: api.getContent,
  });

  const [cfg, setCfg] = useState<ServerFullConfig | null>(null);
  const [customSkinRows, setCustomSkinRows] = useState<Record<number, boolean>>({});
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (remoteCfg) {
      setCfg(structuredClone(remoteCfg));
      setCustomSkinRows({});
    }
  }, [remoteCfg]);

  const carInfoMap = useMemo(() => {
    const map = new Map<string, { name: string; skins: string[] }>();
    for (const c of content?.cars ?? []) {
      map.set(c.model, { name: c.name, skins: c.skins || [] });
    }
    return map;
  }, [content?.cars]);

  const saveMutation = useMutation({
    mutationFn: (payload: ServerFullConfig) => api.saveAdminConfig(payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-config"] });
      setMsg({ ok: true, text: "Entry List 已保存" });
    },
    onError: (err) => setMsg({ ok: false, text: err instanceof Error ? err.message : "保存失败" }),
  });

  if (isLoading || !cfg) {
    return (
      <div className="py-12 text-center text-sm text-[var(--text-secondary)]">
        正在加载 Entry List...
      </div>
    );
  }

  const allowedCars = cfg.server.cars || [];
  const allowedCarSet = new Set(allowedCars);

  const updateSlot = (idx: number, patch: Partial<ServerEntrySlot>) => {
    setCfg({
      ...cfg,
      entryList: cfg.entryList.map((s, i) => (i === idx ? { ...s, ...patch } : s)),
    });
  };

  const addSlot = () => {
    const nextId = cfg.entryList.reduce((max, s) => Math.max(max, s.carId), -1) + 1;
    setCfg({
      ...cfg,
      entryList: [
        ...cfg.entryList,
        {
          carId: nextId,
          model: allowedCars[0] || "",
          skin: "random_skin",
          driverName: "",
          team: "",
          guid: "",
          ballast: 0,
          restrictor: 0,
          spectatorMode: 0,
          fixedSetup: "",
        },
      ],
    });
  };

  const handleAutoGenerate = () => {
    if (allowedCars.length === 0) {
      setMsg({ ok: false, text: "请先在「赛事配置」选择至少 1 款可用车型后再生成。" });
      return;
    }
    const validCarSet = new Set(allowedCars.map((c) => c.trim()).filter(Boolean));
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
    const generated = generateEntryList(allowedCars, cfg.server.maxClients, cfg.entryList);
    const addedCount = Math.max(0, generated.length - keptCount);
    setCfg({ ...cfg, entryList: generated });
    setCustomSkinRows({});
    setMsg({
      ok: true,
      text: `已生成 ${generated.length} 个车位（保留 ${keptCount} 个已有车位，补齐 ${addedCount} 个新车位），点击「保存」生效。`,
    });
  };

  const handleResetSlots = () => {
    if (allowedCars.length === 0) {
      setMsg({ ok: false, text: "请先在「赛事配置」选择至少 1 款可用车型后再重置。" });
      return;
    }
    if (
      cfg.entryList.length > 0 &&
      !window.confirm(
        `重置将清空当前 ${cfg.entryList.length} 个已有车位（含涂装、车手、GUID、BoP 与观战设置）并按可用车型全量重排，确定继续吗？`
      )
    ) {
      return;
    }
    const generated = generateEntryList(allowedCars, cfg.server.maxClients, []);
    setCfg({ ...cfg, entryList: generated });
    setCustomSkinRows({});
    setMsg({
      ok: true,
      text: `已全量重排为 ${generated.length} 个默认车位，点击「保存」生效。`,
    });
  };

  const handleSave = () => {
    if (cfg.entryList.length === 0) {
      setMsg({ ok: false, text: "Entry List 不能为空，请新增车位或自动生成。" });
      return;
    }
    const invalidSlots = cfg.entryList.filter((s) => !allowedCarSet.has(s.model));
    if (invalidSlots.length > 0) {
      setMsg({
        ok: false,
        text: `存在不在允许车型中的车辆 (${Array.from(new Set(invalidSlots.map((s) => s.model))).join(", ")})，请调整或重新生成。`,
      });
      return;
    }
    saveMutation.mutate(cfg);
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-sm text-[var(--text-secondary)] leading-relaxed">
          为固定车位分配车型、涂装、绑定车手及 BoP 配重限流。
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            onClick={handleAutoGenerate}
            disabled={allowedCars.length === 0}
          >
            <Sparkles className="h-3.5 w-3.5 text-[var(--sector-yellow)]" />
            生成 Entry List
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={handleResetSlots}
            disabled={allowedCars.length === 0}
          >
            <RotateCcw className="h-3.5 w-3.5" />
            重置车位
          </Button>
          <Button size="sm" variant="secondary" onClick={addSlot}>
            <Plus className="h-3.5 w-3.5" /> 新增车位
          </Button>
          <Button
            size="sm"
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={handleSave}
          >
            <Save className="h-3.5 w-3.5" /> 保存
          </Button>
        </div>
      </div>

      {msg && (
        <div
          className="flex items-start gap-2 rounded-md border px-4 py-2.5 text-sm font-medium leading-relaxed"
          style={{
            backgroundColor: msg.ok ? "var(--alert-ok-bg)" : "var(--alert-err-bg)",
            borderColor: msg.ok ? "var(--alert-ok-border)" : "var(--alert-err-border)",
            color: msg.ok ? "var(--alert-ok-text)" : "var(--alert-err-text)",
          }}
        >
          {!msg.ok && <AlertCircle className="size-4 shrink-0 mt-1" />}
          <span className="break-words">{msg.text}</span>
        </div>
      )}

      <Card>
        <CardHeader className="flex-wrap">
          <div className="flex items-center gap-2">
            <ListOrdered className="size-4 text-[#e10600]" />
            <CardTitle>Entry List</CardTitle>
            <CountPill count={cfg.entryList.length} />
          </div>
          <span className="tabular-telemetry text-xs font-semibold tracking-wide text-[var(--text-secondary)]">
            最大人数: {cfg.server.maxClients}
          </span>
        </CardHeader>
        <CardContent className="p-4 sm:p-5 space-y-3">
          {cfg.entryList.length === 0 ? (
            <EmptyState
              icon={ListOrdered}
              title="暂无固定车位"
              description="点击「新增车位」或「生成 Entry List」即可快速创建车位。"
            />
          ) : (
            cfg.entryList.map((slot, idx) => {
              const isModelAllowed = allowedCarSet.has(slot.model);
              const carMeta = carInfoMap.get(slot.model);
              const scannedSkins = carMeta?.skins ?? [];
              const isStandardSkin =
                slot.skin === "" || slot.skin === "random_skin" || scannedSkins.includes(slot.skin);
              const isCustomSkin = customSkinRows[idx] ?? !isStandardSkin;

              return (
                <div
                  key={idx}
                  className={cn(
                    "rounded-md border bg-[var(--bg-subtle)] p-3.5 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-3 items-end",
                    isModelAllowed ? "border-[var(--border-subtle)]" : "border-[var(--alert-err-border)]"
                  )}
                  style={!isModelAllowed ? { backgroundColor: "var(--row-invalid-bg)" } : undefined}
                >
                  <div>
                    <label className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]">
                      车位号
                    </label>
                    <Input
                      type="number"
                      value={slot.carId}
                      onChange={(e) => updateSlot(idx, { carId: Number(e.target.value) })}
                    />
                  </div>

                  {/* Model Dropdown */}
                  <div className="sm:col-span-2">
                    <div className="mb-1.5 flex items-center justify-between gap-2">
                      <label
                        title="MODEL"
                        className="text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                      >
                        车型
                      </label>
                      {!isModelAllowed && <Badge variant="red">不在允许车型中</Badge>}
                    </div>
                    <Select
                      value={slot.model}
                      onChange={(e) => {
                        const nextModel = e.target.value;
                        setCustomSkinRows((prev) => ({ ...prev, [idx]: false }));
                        updateSlot(idx, { model: nextModel });
                      }}
                      className={cn(!isModelAllowed && "border-red-500 text-[var(--accent-text)]")}
                    >
                      {!isModelAllowed && (
                        <option value={slot.model}>
                          {slot.model || "空"} · 不在允许车型中
                        </option>
                      )}
                      {allowedCars.map((modelId) => {
                        const info = carInfoMap.get(modelId);
                        return (
                          <option key={modelId} value={modelId}>
                            {getDisplayContentName(info?.name, modelId)} · {modelId}
                          </option>
                        );
                      })}
                    </Select>
                  </div>

                  {/* Skin Dropdown + Custom Input */}
                  <div className="sm:col-span-2 lg:col-span-1">
                    <label
                      title="SKIN"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      涂装
                    </label>
                    <Select
                      value={isCustomSkin ? "__custom__" : slot.skin}
                      onChange={(e) => {
                        if (e.target.value === "__custom__") {
                          setCustomSkinRows((prev) => ({ ...prev, [idx]: true }));
                        } else {
                          setCustomSkinRows((prev) => ({ ...prev, [idx]: false }));
                          updateSlot(idx, { skin: e.target.value });
                        }
                      }}
                    >
                      <option value="random_skin">随机涂装</option>
                      <option value="">默认涂装</option>
                      {scannedSkins.map((sk) => (
                        <option key={sk} value={sk}>
                          {sk}
                        </option>
                      ))}
                      <option value="__custom__">自定义</option>
                    </Select>
                    {isCustomSkin && (
                      <Input
                        value={slot.skin}
                        placeholder="输入涂装文件夹名"
                        onChange={(e) => updateSlot(idx, { skin: e.target.value })}
                        className="mt-1.5 h-8"
                      />
                    )}
                  </div>

                  <div className="grid grid-cols-2 gap-2">
                    <div>
                      <label
                        title="BALLAST (kg)"
                        className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                      >
                        配重 kg
                      </label>
                      <Input
                        type="number"
                        value={slot.ballast}
                        onChange={(e) => updateSlot(idx, { ballast: Number(e.target.value) })}
                      />
                    </div>
                    <div>
                      <label
                        title="RESTRICTOR (%)"
                        className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                      >
                        限流 %
                      </label>
                      <Input
                        type="number"
                        value={slot.restrictor}
                        onChange={(e) => updateSlot(idx, { restrictor: Number(e.target.value) })}
                      />
                    </div>
                  </div>

                  <div>
                    <label
                      title="DRIVERNAME"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      绑定车手
                    </label>
                    <Input
                      value={slot.driverName}
                      onChange={(e) => updateSlot(idx, { driverName: e.target.value })}
                    />
                  </div>
                  <div>
                    <label
                      title="TEAM"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      车队
                    </label>
                    <Input
                      value={slot.team}
                      onChange={(e) => updateSlot(idx, { team: e.target.value })}
                    />
                  </div>
                  <div className="sm:col-span-2">
                    <label
                      title="GUID"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      Steam GUID
                    </label>
                    <Input
                      value={slot.guid}
                      placeholder="90000008000000001"
                      onChange={(e) => updateSlot(idx, { guid: e.target.value })}
                    />
                  </div>
                  <div>
                    <label
                      title="FIXED_SETUP"
                      className="mb-1.5 block text-xs font-semibold tracking-wide text-[var(--text-muted)]"
                    >
                      固定调校
                    </label>
                    <Input
                      value={slot.fixedSetup}
                      onChange={(e) => updateSlot(idx, { fixedSetup: e.target.value })}
                    />
                  </div>
                  <div className="flex justify-end">
                    <Button
                      size="sm"
                      variant="danger"
                      onClick={() =>
                        setCfg({
                          ...cfg,
                          entryList: cfg.entryList.filter((_, i) => i !== idx),
                        })
                      }
                    >
                      <Trash2 className="h-3.5 w-3.5" /> 移除
                    </Button>
                  </div>
                </div>
              );
            })
          )}
        </CardContent>
      </Card>
    </div>
  );
}
