import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertCircle, Plus, Save, Sparkles, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import type { ServerEntrySlot, ServerFullConfig } from "@/api/types";
import { cn } from "@/lib/cn";
import { generateEntryList, getDisplayContentName } from "@/lib/contentFormat";
import { Badge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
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
    return <div className="py-12 text-center text-sm text-zinc-400">正在加载 Entry List...</div>;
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
      setMsg({ ok: false, text: "请先在「赛事配置」中选择至少 1 款可用车型后再自动生成。" });
      return;
    }
    const generated = generateEntryList(allowedCars, cfg.server.maxClients);
    setCfg({ ...cfg, entryList: generated });
    setCustomSkinRows({});
    setMsg({
      ok: true,
      text: `已按可用车型与最大人数 (${cfg.server.maxClients}) 生成 ${generated.length} 个车位，点击「保存 Entry List」生效。`,
    });
  };

  const handleSave = () => {
    if (cfg.entryList.length === 0) {
      setMsg({ ok: false, text: "Entry List 不能为空，请新增车位或一键自动生成。" });
      return;
    }
    const invalidSlots = cfg.entryList.filter((s) => !allowedCarSet.has(s.model));
    if (invalidSlots.length > 0) {
      setMsg({
        ok: false,
        text: `存在不在允许车型列表中的车辆 (${Array.from(new Set(invalidSlots.map((s) => s.model))).join(", ")})，请调整或一键自动生成。`,
      });
      return;
    }
    saveMutation.mutate(cfg);
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-xs sm:text-sm text-zinc-400">
          基于当前配置可用车型 ({allowedCars.length} 款) 编辑 `entry_list.ini` 固定车位与 BoP。
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            onClick={handleAutoGenerate}
            disabled={allowedCars.length === 0}
          >
            <Sparkles className="h-3.5 w-3.5 text-[#eab308]" />
            按车辆和人数自动生成 Entry List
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
            <Save className="h-3.5 w-3.5" /> 保存 Entry List
          </Button>
        </div>
      </div>

      {msg && (
        <div
          className={cn(
            "flex items-start gap-2 rounded-md border px-3.5 py-2 text-xs font-medium",
            msg.ok
              ? "border-[#22c55e]/40 bg-[#22c55e]/10 text-[#4ade80]"
              : "border-red-500/50 bg-red-950/60 text-red-200"
          )}
        >
          {!msg.ok && <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />}
          <span className="break-words">{msg.text}</span>
        </div>
      )}

      <Card>
        <CardHeader className="py-2.5 flex-wrap">
          <CardTitle>固定车位列表 ({cfg.entryList.length})</CardTitle>
          <span className="tabular-telemetry text-xs text-zinc-400">
            最大人数 MAX_CLIENTS: {cfg.server.maxClients}
          </span>
        </CardHeader>
        <CardContent className="p-3 space-y-3">
          {cfg.entryList.length === 0 ? (
            <div className="py-8 text-center text-xs text-zinc-500">暂无固定车位</div>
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
                    "rounded-md border bg-[#0a0a0b] p-3 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5 text-xs items-end",
                    isModelAllowed ? "border-[#26262b]" : "border-red-500/60 bg-red-950/15"
                  )}
                >
                  <div>
                    <label className="mb-1 block text-zinc-400">Car ID</label>
                    <Input
                      type="number"
                      value={slot.carId}
                      onChange={(e) => updateSlot(idx, { carId: Number(e.target.value) })}
                    />
                  </div>

                  {/* Model Dropdown from allowed cars */}
                  <div className="sm:col-span-2">
                    <div className="mb-1 flex items-center justify-between gap-2">
                      <label className="text-zinc-400">车型 (MODEL)</label>
                      {!isModelAllowed && <Badge variant="red">不在允许车型中</Badge>}
                    </div>
                    <Select
                      value={slot.model}
                      onChange={(e) => {
                        const nextModel = e.target.value;
                        setCustomSkinRows((prev) => ({ ...prev, [idx]: false }));
                        updateSlot(idx, { model: nextModel });
                      }}
                      className={cn(!isModelAllowed && "border-red-500 text-red-300")}
                    >
                      {!isModelAllowed && (
                        <option value={slot.model}>
                          {slot.model || "(空)"} [不在允许车型中]
                        </option>
                      )}
                      {allowedCars.map((modelId) => {
                        const info = carInfoMap.get(modelId);
                        return (
                          <option key={modelId} value={modelId}>
                            {getDisplayContentName(info?.name, modelId)} ({modelId})
                          </option>
                        );
                      })}
                    </Select>
                  </div>

                  {/* Skin Dropdown + Custom Input */}
                  <div className="sm:col-span-2 lg:col-span-1">
                    <label className="mb-1 block text-zinc-400">涂装 (SKIN)</label>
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
                      <option value="random_skin">random_skin · 随机涂装</option>
                      <option value="">默认涂装 (留空)</option>
                      {scannedSkins.map((sk) => (
                        <option key={sk} value={sk}>
                          {sk}
                        </option>
                      ))}
                      <option value="__custom__">自定义涂装...</option>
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

                  <div className="grid grid-cols-2 gap-1.5">
                    <div>
                      <label className="mb-1 block text-zinc-400">配重 (kg)</label>
                      <Input
                        type="number"
                        value={slot.ballast}
                        onChange={(e) => updateSlot(idx, { ballast: Number(e.target.value) })}
                      />
                    </div>
                    <div>
                      <label className="mb-1 block text-zinc-400">限流 (%)</label>
                      <Input
                        type="number"
                        value={slot.restrictor}
                        onChange={(e) => updateSlot(idx, { restrictor: Number(e.target.value) })}
                      />
                    </div>
                  </div>

                  <div>
                    <label className="mb-1 block text-zinc-400">绑定车手</label>
                    <Input
                      value={slot.driverName}
                      onChange={(e) => updateSlot(idx, { driverName: e.target.value })}
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-zinc-400">车队 (TEAM)</label>
                    <Input
                      value={slot.team}
                      onChange={(e) => updateSlot(idx, { team: e.target.value })}
                    />
                  </div>
                  <div className="sm:col-span-2">
                    <label className="mb-1 block text-zinc-400">Steam GUID</label>
                    <Input
                      value={slot.guid}
                      placeholder="90000008000000001"
                      onChange={(e) => updateSlot(idx, { guid: e.target.value })}
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-zinc-400">Fixed Setup</label>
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
