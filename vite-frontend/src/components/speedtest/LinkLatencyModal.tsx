import { RefreshCw, CheckCircle2, XCircle, Activity } from "lucide-react";

import { Button } from "@/shadcn-bridge/heroui/button";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";

export interface LinkLatencyItem {
  description?: string;
  fromLabel?: string;
  toLabel?: string;
  nodeName?: string;
  targetIp?: string;
  targetPort?: number;
  averageTime?: number;
  packetLoss?: number;
  success?: boolean;
  message?: string;
  successCount?: number;
  totalCount?: number;
}

interface Props {
  isOpen: boolean;
  tunnelName: string;
  loading: boolean;
  results: LinkLatencyItem[];
  latencyNote?: string;
  error?: string;
  onClose: () => void;
  onRetest: () => void;
}

export function LinkLatencyModal({
  isOpen,
  tunnelName,
  loading,
  results,
  latencyNote,
  error,
  onClose,
  onRetest,
}: Props) {
  return (
    <Modal backdrop="blur" isOpen={isOpen} size="lg" onOpenChange={(open) => !open && onClose()}>
      <ModalContent>
        <ModalHeader className="flex items-center gap-2">
          <Activity className="h-5 w-5 text-primary" />
          <div className="flex flex-col">
            <span>链路延迟测试</span>
            <span className="text-xs font-normal text-default-500">{tunnelName}</span>
          </div>
        </ModalHeader>
        <ModalBody className="space-y-3">
          {loading ? (
            <div className="flex flex-col items-center justify-center py-8 gap-3 text-sm text-default-500">
              <RefreshCw className="h-6 w-6 animate-spin text-primary" />
              <span>正在执行广州入口到 IX 中转 TCP 建连延迟探测...</span>
            </div>
          ) : error ? (
            <div className="rounded-lg border border-danger-200 bg-danger-50/70 dark:bg-danger-950/30 p-3 text-sm text-danger">
              {error}
            </div>
          ) : results.length === 0 ? (
            <div className="text-center py-6 text-sm text-default-500">暂无测试结果</div>
          ) : (
            <div className="space-y-2.5">
              {results.map((item, idx) => {
                const ok = Boolean(item.success);
                const startLabel = item.fromLabel || item.nodeName || "起点";
                const endLabel = item.toLabel || item.targetIp || "终点";
                return (
                  <div
                    key={idx}
                    className="rounded-xl border border-divider bg-content1 p-3.5 flex flex-col gap-2"
                  >
                    <div className="flex items-center justify-between gap-2 flex-wrap">
                      <div className="flex items-center gap-2 text-sm font-medium text-foreground">
                        {ok ? (
                          <CheckCircle2 className="h-4 w-4 text-success shrink-0" />
                        ) : (
                          <XCircle className="h-4 w-4 text-danger shrink-0" />
                        )}
                        <span>{startLabel}</span>
                        <span className="text-default-400">→</span>
                        <span>{endLabel}</span>
                      </div>
                      <div className="flex items-center gap-2">
                        {ok ? (
                          <Chip color="success" size="sm" variant="flat">
                            {Number(item.averageTime ?? 0).toFixed(1)} ms
                          </Chip>
                        ) : (
                          <Chip color="danger" size="sm" variant="flat">
                            连接失败
                          </Chip>
                        )}
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-default-500 font-mono">
                      <span>
                        目标：{item.targetIp || "-"}:{item.targetPort || "-"}
                      </span>
                      <span>
                        成功：{item.successCount ?? (ok ? 5 : 0)}/{item.totalCount ?? 5} · 失败率：
                        {Number(item.packetLoss ?? 0).toFixed(0)}%
                      </span>
                    </div>
                    {!ok && item.message && (
                      <div className="text-xs text-danger bg-danger-50/60 dark:bg-danger-950/20 rounded px-2 py-1">
                        失败原因：{item.message}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}

          <div className="rounded-lg border border-divider bg-default-50 dark:bg-default-100/40 px-3 py-2 text-xs text-default-600">
            {latencyNote || "当前结果为TCP连接耗时，不包含代理协议认证及海外落地响应时间。"}
          </div>
        </ModalBody>
        <ModalFooter>
          <Button size="sm" variant="light" onPress={onClose}>
            关闭
          </Button>
          <Button
            color="primary"
            isDisabled={loading}
            size="sm"
            startContent={<RefreshCw className="h-3.5 w-3.5" />}
            onPress={onRetest}
          >
            重新测试
          </Button>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
