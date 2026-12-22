import { useCallback, useEffect, useState } from "react";
import { RefreshCw, ChevronDown, ChevronRight } from "lucide-react";

import { getNodeLogs } from "@/api";
import type { NodeEventLogApiItem } from "@/api/types";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";

interface NodeLogModalProps {
  isOpen: boolean;
  nodeId: number | null;
  nodeName: string;
  onClose: () => void;
}

function formatLogTime(ts: number): string {
  if (!ts) return "-";
  const d = new Date(ts);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export function NodeLogModal({
  isOpen,
  nodeId,
  nodeName,
  onClose,
}: NodeLogModalProps) {
  const [items, setItems] = useState<NodeEventLogApiItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [expandedIds, setExpandedIds] = useState<Record<number, boolean>>({});
  const pageSize = 20;

  const loadLogs = useCallback(
    async (targetPage: number) => {
      if (!nodeId) return;
      setLoading(true);
      setError(null);
      try {
        const res = await getNodeLogs(nodeId, targetPage, pageSize);
        if (res.code === 0 && res.data) {
          setItems(res.data.items || []);
          setTotal(res.data.total || 0);
          setPage(targetPage);
        } else {
          setError(res.msg || "加载节点日志失败");
        }
      } catch {
        setError("加载节点日志失败，请稍后重试");
      } finally {
        setLoading(false);
      }
    },
    [nodeId],
  );

  useEffect(() => {
    if (isOpen && nodeId) {
      setExpandedIds({});
      void loadLogs(1);
    }
  }, [isOpen, nodeId, loadLogs]);

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  const toggleDetail = (id: number) => {
    setExpandedIds((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  return (
    <Modal
      isOpen={isOpen}
      placement="center"
      scrollBehavior="inside"
      size="2xl"
      onClose={onClose}
    >
      <ModalContent>
        <ModalHeader className="flex items-center justify-between gap-2 pr-10">
          <div className="min-w-0">
            <div className="text-base font-semibold truncate">
              节点日志 · {nodeName || `#${nodeId ?? ""}`}
            </div>
            <div className="text-xs font-normal text-default-500 mt-0.5">
              仅记录最近 7 天内与排障相关的连接、同步与异常事件（同类连续异常自动合并）
            </div>
          </div>
          <Button
            isIconOnly
            aria-label="刷新日志"
            isDisabled={loading}
            size="sm"
            variant="flat"
            onPress={() => void loadLogs(page)}
          >
            <RefreshCw className={`w-4 h-4 ${loading ? "animate-spin" : ""}`} />
          </Button>
        </ModalHeader>

        <ModalBody className="py-3">
          {loading && items.length === 0 ? (
            <div className="flex items-center justify-center py-10 gap-2 text-sm text-default-500">
              <Spinner size="sm" />
              <span>正在加载节点日志...</span>
            </div>
          ) : error ? (
            <div className="rounded-lg bg-danger-50 p-4 text-sm text-danger flex items-center justify-between gap-3">
              <span>{error}</span>
              <Button size="sm" variant="flat" onPress={() => void loadLogs(page)}>
                重试
              </Button>
            </div>
          ) : items.length === 0 ? (
            <div className="rounded-lg border border-divider/60 p-8 text-center text-sm text-default-500">
              最近 7 天内暂无该节点的异常或连接变动记录。
            </div>
          ) : (
            <div className="space-y-2.5">
              {items.map((item) => {
                const isError = item.level === "error";
                const isWarn = item.level === "warn";
                const isExpanded = !!expandedIds[item.id];
                return (
                  <div
                    key={item.id}
                    className="rounded-xl border border-divider/70 bg-default-50/50 dark:bg-default-100/10 p-3 space-y-1.5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Chip
                          color={
                            isError
                              ? item.recovered
                                ? "default"
                                : "danger"
                              : isWarn
                                ? "warning"
                                : "success"
                          }
                          size="sm"
                          variant="flat"
                        >
                          {item.title}
                        </Chip>
                        {isError && item.recovered === 1 && (
                          <Chip color="success" size="sm" variant="flat">
                            已恢复
                          </Chip>
                        )}
                        {item.occurrences > 1 && (
                          <Chip color="default" size="sm" variant="flat">
                            合并 {item.occurrences} 次
                          </Chip>
                        )}
                      </div>
                      <span className="text-xs font-mono text-default-500">
                        {formatLogTime(item.lastTime)}
                      </span>
                    </div>

                    <div className="text-sm text-foreground break-words">
                      {item.message}
                    </div>

                    {item.technicalDetail ? (
                      <div className="pt-0.5">
                        <button
                          className="inline-flex items-center gap-1 text-xs text-default-500 hover:text-foreground"
                          type="button"
                          onClick={() => toggleDetail(item.id)}
                        >
                          {isExpanded ? (
                            <ChevronDown className="w-3.5 h-3.5" />
                          ) : (
                            <ChevronRight className="w-3.5 h-3.5" />
                          )}
                          <span>脱敏技术详情</span>
                        </button>
                        {isExpanded && (
                          <div className="mt-1.5 rounded-md bg-default-100 dark:bg-zinc-900/80 px-2.5 py-2 text-xs font-mono text-default-600 break-all">
                            {item.technicalDetail}
                          </div>
                        )}
                      </div>
                    ) : null}
                  </div>
                );
              })}
            </div>
          )}
        </ModalBody>

        <ModalFooter className="flex items-center justify-between gap-2">
          <div className="text-xs text-default-500">
            共 {total} 条记录 · 第 {page}/{totalPages} 页
          </div>
          <div className="flex items-center gap-2">
            {totalPages > 1 && (
              <>
                <Button
                  isDisabled={page <= 1 || loading}
                  size="sm"
                  variant="flat"
                  onPress={() => void loadLogs(page - 1)}
                >
                  上一页
                </Button>
                <Button
                  isDisabled={page >= totalPages || loading}
                  size="sm"
                  variant="flat"
                  onPress={() => void loadLogs(page + 1)}
                >
                  下一页
                </Button>
              </>
            )}
            <Button size="sm" variant="flat" onPress={onClose}>
              关闭
            </Button>
          </div>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
