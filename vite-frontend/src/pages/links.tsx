import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { Gauge, Network } from "lucide-react";

import TunnelPage from "@/pages/tunnel";
import { SpeedtestCenter } from "@/components/speedtest/SpeedtestCenter";

export default function LinksPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const initialTab = searchParams.get("tab") === "speedtest" ? "speedtest" : "tunnels";
  const [activeTab, setActiveTab] = useState<"tunnels" | "speedtest">(initialTab);

  useEffect(() => {
    const q = searchParams.get("tab");
    if (q === "speedtest") setActiveTab("speedtest");
    else if (q === "tunnels") setActiveTab("tunnels");
  }, [searchParams]);

  const srcParam = Number(searchParams.get("src") || 0) || undefined;
  const dstParam = Number(searchParams.get("dst") || 0) || undefined;

  const switchTab = (next: "tunnels" | "speedtest") => {
    setActiveTab(next);
    const p = new URLSearchParams(searchParams);
    p.set("tab", next);
    setSearchParams(p, { replace: true });
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-divider pb-3">
        <div className="flex items-center gap-2">
          <button
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-sm font-medium transition ${
              activeTab === "tunnels"
                ? "bg-primary text-primary-foreground shadow-sm"
                : "bg-default-100 text-default-600 hover:bg-default-200 dark:bg-default-100/50"
            }`}
            type="button"
            onClick={() => switchTab("tunnels")}
          >
            <Network className="h-4 w-4" />
            隧道管理
          </button>
          <button
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-sm font-medium transition ${
              activeTab === "speedtest"
                ? "bg-primary text-primary-foreground shadow-sm"
                : "bg-default-100 text-default-600 hover:bg-default-200 dark:bg-default-100/50"
            }`}
            type="button"
            onClick={() => switchTab("speedtest")}
          >
            <Gauge className="h-4 w-4" />
            测速中心
          </button>
        </div>
        <span className="text-xs text-default-500">
          {activeTab === "tunnels"
            ? "管理广州前置到 IX 固定端口的非 TLS 真实隧道，支持测速与延迟探测"
            : "自有受管主机间原生单连接 TCP 双向不限速测速（支持前置 / IX / 已接入落地主机）"}
        </span>
      </div>

      {activeTab === "tunnels" ? (
        <TunnelPage />
      ) : (
        <SpeedtestCenter initialSourceNodeId={srcParam} initialTargetNodeId={dstParam} />
      )}
    </div>
  );
}
