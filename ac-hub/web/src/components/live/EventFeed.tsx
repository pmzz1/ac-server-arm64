import { useState } from "react";
import { MessageSquare, Radio } from "lucide-react";
import type { ChatMessage, LiveEvent } from "@/api/types";
import { formatTimeOnly } from "@/lib/format";
import { Badge } from "@/components/ui/Badge";
import { Card, CardContent, CardHeader, CardTitle, CountPill } from "@/components/ui/Card";
import { Tabs } from "@/components/ui/DataDisplay";
import { EmptyState } from "@/components/ui/EmptyState";

interface EventFeedProps {
  chat: ChatMessage[];
  events: LiveEvent[];
}

export function EventFeed({ chat, events }: EventFeedProps) {
  const [tab, setTab] = useState<"all" | "events" | "chat">("all");

  const eventVariant = (type: string) => {
    if (type === "lap") return "green" as const;
    if (type === "collision") return "red" as const;
    if (type === "connect") return "purple" as const;
    if (type === "disconnect") return "yellow" as const;
    return "default" as const;
  };

  const eventLabel = (type: string) => {
    if (type === "lap") return "完圈";
    if (type === "collision") return "碰撞";
    if (type === "connect") return "上线";
    if (type === "disconnect") return "离线";
    return type;
  };

  const totalCount = chat.length + events.length;

  return (
    <Card className="flex flex-col h-full">
      <CardHeader className="py-3 flex-wrap">
        <div className="flex items-center gap-2">
          <Radio className="size-4 text-[#e10600]" />
          <CardTitle>Feed</CardTitle>
          <CountPill count={totalCount} />
        </div>
        <Tabs
          value={tab}
          onChange={setTab}
          items={[
            { value: "all", label: "All" },
            { value: "events", label: "Events" },
            { value: "chat", label: "Chat" },
          ]}
        />
      </CardHeader>
      <CardContent className="p-4 sm:p-5 space-y-2.5 max-h-[360px] overflow-y-auto">
        {(tab === "all" || tab === "chat") &&
          chat.map((msg, i) => (
            <div
              key={`chat-${msg.time}-${i}`}
              className="flex items-start gap-2 rounded-md border border-[#222228] bg-[#0e0e12] px-3 py-2.5 text-sm"
            >
              <MessageSquare className="size-4 text-sky-400 shrink-0 mt-0.5" />
              <div className="min-w-0 flex-1">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-zinc-100 truncate">{msg.driverName}</span>
                  <span className="tabular-telemetry text-xs text-zinc-400 shrink-0">
                    {formatTimeOnly(msg.time)}
                  </span>
                </div>
                <p className="mt-1 text-zinc-300 leading-relaxed break-words">{msg.message}</p>
              </div>
            </div>
          ))}

        {(tab === "all" || tab === "events") &&
          events.map((evt, i) => (
            <div
              key={`evt-${evt.time}-${i}`}
              className="flex items-start justify-between gap-2 rounded-md border border-[#202026] bg-[#0c0c0f] px-3 py-2.5 text-sm"
            >
              <div className="flex items-start gap-2 min-w-0">
                <Badge variant={eventVariant(evt.type)} className="shrink-0 mt-0.5">
                  {eventLabel(evt.type)}
                </Badge>
                <span className="text-zinc-200 leading-relaxed break-words">{evt.text}</span>
              </div>
              <span className="tabular-telemetry text-xs text-zinc-400 shrink-0 mt-0.5">
                {formatTimeOnly(evt.time)}
              </span>
            </div>
          ))}

        {chat.length === 0 && events.length === 0 && (
          <EmptyState
            icon={Radio}
            title="暂无赛道动态"
            description="车手聊天、刷圈与碰撞事件会实时汇总到这里。"
          />
        )}
      </CardContent>
    </Card>
  );
}
