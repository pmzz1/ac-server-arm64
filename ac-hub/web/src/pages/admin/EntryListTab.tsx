import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Save, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import type { ServerEntrySlot, ServerFullConfig } from "@/api/types";
import { Button } from "@/components/ui/Button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/Card";
import { Input } from "@/components/ui/FormControls";

export function EntryListTab() {
  const queryClient = useQueryClient();
  const { data: remoteCfg, isLoading } = useQuery({
    queryKey: ["admin-config"],
    queryFn: api.getAdminConfig,
  });

  const [cfg, setCfg] = useState<ServerFullConfig | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    if (remoteCfg) setCfg(structuredClone(remoteCfg));
  }, [remoteCfg]);

  const saveMutation = useMutation({
    mutationFn: () => {
      if (!cfg) throw new Error("配置未加载");
      return api.saveAdminConfig(cfg);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["admin-config"] });
      setMsg({ ok: true, text: "Entry List 已保存" });
    },
    onError: (err) => setMsg({ ok: false, text: err instanceof Error ? err.message : "保存失败" }),
  });

  if (isLoading || !cfg) {
    return <div className="py-12 text-center text-sm text-zinc-400">正在加载 Entry List...</div>;
  }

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
          model: cfg.server.cars[0] || "ks_ferrari_f2004",
          skin: "",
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

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs sm:text-sm text-zinc-400">
          编辑 `entry_list.ini` 固定车位、分配车型/涂装、Steam GUID 绑定以及 BoP 配重/进气限流。
        </p>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="secondary" onClick={addSlot}>
            <Plus className="h-3.5 w-3.5" /> 新增车位
          </Button>
          <Button
            size="sm"
            variant="primary"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            <Save className="h-3.5 w-3.5" /> 保存 Entry List
          </Button>
        </div>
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

      <Card>
        <CardHeader className="py-2.5">
          <CardTitle>固定车位列表 ({cfg.entryList.length})</CardTitle>
        </CardHeader>
        <CardContent className="p-3 space-y-3">
          {cfg.entryList.length === 0 ? (
            <div className="py-8 text-center text-xs text-zinc-500">暂无固定车位</div>
          ) : (
            cfg.entryList.map((slot, idx) => (
              <div
                key={idx}
                className="rounded-md border border-[#26262b] bg-[#0a0a0b] p-3 grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-6 gap-2.5 text-xs items-end"
              >
                <div>
                  <label className="mb-1 block text-zinc-400">Car ID</label>
                  <Input
                    type="number"
                    value={slot.carId}
                    onChange={(e) => updateSlot(idx, { carId: Number(e.target.value) })}
                  />
                </div>
                <div className="col-span-2 sm:col-span-2 lg:col-span-2">
                  <label className="mb-1 block text-zinc-400">车型 (MODEL)</label>
                  <Input
                    value={slot.model}
                    onChange={(e) => updateSlot(idx, { model: e.target.value })}
                  />
                </div>
                <div>
                  <label className="mb-1 block text-zinc-400">涂装 (SKIN)</label>
                  <Input
                    value={slot.skin}
                    onChange={(e) => updateSlot(idx, { skin: e.target.value })}
                  />
                </div>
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
                <div className="col-span-2">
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
            ))
          )}
        </CardContent>
      </Card>
    </div>
  );
}
