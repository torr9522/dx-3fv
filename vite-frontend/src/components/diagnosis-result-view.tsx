import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import {
  diagnoseForward,
  diagnoseIXRoute,
  type BusinessHealthType,
  type BusinessSubType,
  type IXRouteDiagnosisApiItem,
} from "@/api";
import type { ForwardDiagnosisResult } from "@/pages/forward/diagnosis";
import { Alert } from "@/shadcn-bridge/heroui/alert";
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
import {
  getDiagnosisStatusDisplay,
  getLatencyToneClass,
} from "@/utils/status-display";

export type DiagnosisDisplayStatus =
  | "PASS"
  | "FAIL"
  | "UNVERIFIED"
  | "NOT_PROBED"
  | "RUNNING";

export interface DiagnosisDisplayItem {
  id: string;
  section: string;
  path: string;
  target?: string;
  protocol?: string;
  status: DiagnosisDisplayStatus;
  latencyMs?: number;
  failureRate?: number;
  packetLoss?: number;
  successCount?: number;
  totalCount?: number;
  quality?: string;
  message?: string;
}

interface DiagnosisResultViewProps {
  businessType: string;
  items: DiagnosisDisplayItem[];
  loading?: boolean;
  measuredAt?: number;
  overallStatus?: string;
  estimatedLatencyMs?: number;
  faultLocation?: string;
  faultReason?: string;
  tcpNotApplicable?: boolean;
  notApplicableMessage?: string;
  ruleName: string;
  timedOut?: boolean;
}

const qualityBadge = (
  latency?: number,
  failureRate?: number,
  preset?: string,
) => {
  if (preset) {
    if (preset === "优秀") return { text: "优秀", color: "success" as const };
    if (preset === "良好") return { text: "良好", color: "primary" as const };
    if (preset === "一般") return { text: "一般", color: "warning" as const };
    if (preset === "较差") return { text: "较差", color: "warning" as const };
    if (preset === "失败") return { text: "失败", color: "danger" as const };
  }
  if (latency === undefined) return null;
  const rate = failureRate ?? 0;
  if (rate > 0) {
    return rate < 25 && latency < 150
      ? { text: "一般", color: "warning" as const }
      : { text: "较差", color: "warning" as const };
  }
  if (latency < 50) return { text: "优秀", color: "success" as const };
  if (latency < 100) return { text: "良好", color: "primary" as const };
  if (latency < 200) return { text: "一般", color: "warning" as const };
  return { text: "较差", color: "warning" as const };
};

export function DiagnosisResultView({
  businessType,
  items,
  loading = false,
  measuredAt,
  overallStatus,
  estimatedLatencyMs,
  faultLocation,
  faultReason,
  tcpNotApplicable = false,
  notApplicableMessage,
  ruleName,
  timedOut = false,
}: DiagnosisResultViewProps) {
  const groups = useMemo(() => {
    const result = new Map<string, DiagnosisDisplayItem[]>();
    for (const item of items) {
      const section = item.section || "链路测试";
      const group = result.get(section) || [];
      group.push(item);
      result.set(section, group);
    }
    return Array.from(result.entries());
  }, [items]);

  const success = items.filter((item) => item.status === "PASS").length;
  const failed = items.filter((item) => item.status === "FAIL").length;
  const computedEstimatedLatency = useMemo(() => {
    if (estimatedLatencyMs !== undefined && estimatedLatencyMs > 0) {
      return estimatedLatencyMs;
    }
    if (failed > 0 || items.length === 0 || success !== items.length) {
      return 0;
    }
    return items.reduce((acc, item) => acc + (item.latencyMs || 0), 0);
  }, [estimatedLatencyMs, failed, items, success]);

  const effectiveOverall =
    overallStatus ||
    (tcpNotApplicable
      ? "TCP_NOT_APPLICABLE"
      : loading
        ? "RUNNING"
        : failed > 0
          ? "FAIL"
          : success > 0
            ? "PASS"
            : undefined);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Chip color="primary" size="sm" variant="flat">
          {businessType}
        </Chip>
        <span className="min-w-0 flex-1 truncate text-sm font-semibold text-foreground">
          {ruleName}
        </span>
        {effectiveOverall &&
          (() => {
            const display = getDiagnosisStatusDisplay(effectiveOverall);
            return (
              <Chip color={display.color} size="sm" variant="flat">
                {display.text}
              </Chip>
            );
          })()}
        {measuredAt ? (
          <span className="text-xs text-default-500">
            {new Date(measuredAt).toLocaleString()}
          </span>
        ) : null}
      </div>

      {loading && (
        <div className="flex items-center gap-2 rounded-lg border border-primary/20 bg-primary/5 px-3 py-2.5 text-sm text-primary">
          <Spinner size="sm" />
          <span>正在执行分段 TCP 建连探测（每段 5 次采样）...</span>
        </div>
      )}

      {timedOut && (
        <Alert
          color="warning"
          description="部分链路分段未在时限内返回，以下展示已完成的分段结果。"
          title="探测超时"
          variant="flat"
        />
      )}

      {tcpNotApplicable ? (
        <Alert
          color="default"
          description={
            notApplicableMessage || "当前业务为纯 UDP 协议，TCP 链路探测不适用。"
          }
          title="TCP 链路探测不适用"
          variant="flat"
        />
      ) : (
        <>
          <div className="grid grid-cols-3 gap-2 sm:gap-3">
            <div className="rounded-lg border border-divider bg-default-50 p-3 text-center">
              <div className="text-xl font-semibold text-foreground">
                {items.length}
              </div>
              <div className="mt-0.5 text-xs text-default-500">总测试段数</div>
            </div>
            <div className="rounded-lg border border-success-200 bg-success-50 p-3 text-center dark:bg-success-900/20">
              <div className="text-xl font-semibold text-success-600">
                {success}
              </div>
              <div className="mt-0.5 text-xs text-success-600">成功</div>
            </div>
            <div className="rounded-lg border border-danger-200 bg-danger-50 p-3 text-center dark:bg-danger-900/20">
              <div className="text-xl font-semibold text-danger-600">
                {failed}
              </div>
              <div className="mt-0.5 text-xs text-danger-600">失败</div>
            </div>
          </div>

          {!loading && failed === 0 && computedEstimatedLatency > 0 && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-success-200 bg-success-50/70 px-3.5 py-2.5 text-sm dark:border-success-800/40 dark:bg-success-900/15">
              <span className="font-medium text-foreground">预计全链路延迟</span>
              <div className="flex items-center gap-2">
                <span
                  className={`font-semibold ${getLatencyToneClass(computedEstimatedLatency)}`}
                >
                  约 {computedEstimatedLatency.toFixed(1)} ms
                </span>
                <span className="text-xs text-default-500">
                  （各真实网络分段估算之和）
                </span>
              </div>
            </div>
          )}

          {!loading && failed > 0 && (
            <Alert
              color="danger"
              description={faultReason || "对应链路分段 TCP 建连失败"}
              title={
                faultLocation
                  ? `故障定位：${faultLocation}`
                  : "链路探测发现故障分段"
              }
              variant="flat"
            />
          )}

          {!loading && items.length === 0 ? (
            <div className="py-10 text-center text-sm text-default-500">
              暂无探测结果
            </div>
          ) : (
            <div className="space-y-3">
              {groups.map(([section, sectionItems]) => (
                <section
                  key={section}
                  className="overflow-hidden rounded-lg border border-divider"
                >
                  <div className="flex items-center justify-between border-b border-divider bg-default-50 px-3.5 py-2">
                    <h3 className="text-sm font-semibold text-foreground">
                      {section}
                    </h3>
                    <span className="text-xs text-default-500">
                      TCP 建连探测
                    </span>
                  </div>
                  <div className="divide-y divide-divider">
                    {sectionItems.map((item) => {
                      const rate = item.failureRate ?? item.packetLoss;
                      const grade =
                        item.status === "PASS"
                          ? qualityBadge(item.latencyMs, rate, item.quality)
                          : null;
                      return (
                        <div
                          key={item.id}
                          className="grid gap-2.5 px-3.5 py-3 md:grid-cols-[minmax(0,1fr)_auto] md:items-center"
                        >
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-2">
                              <Chip
                                color={getDiagnosisStatusDisplay(item.status).color}
                                size="sm"
                                variant="flat"
                              >
                                {getDiagnosisStatusDisplay(item.status).text}
                              </Chip>
                              <span className="break-words text-sm font-medium text-foreground">
                                {item.path}
                              </span>
                            </div>
                            <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-default-500">
                              {item.target ? (
                                <span className="font-mono break-all">
                                  目标 {item.target}
                                </span>
                              ) : null}
                              {item.totalCount ? (
                                <span>
                                  采样 {item.successCount ?? (item.status === "PASS" ? item.totalCount : 0)}/{item.totalCount}
                                </span>
                              ) : null}
                              {item.status === "FAIL" && item.message ? (
                                <span className="break-words text-danger">
                                  {item.message}
                                </span>
                              ) : null}
                            </div>
                          </div>
                          <div className="flex flex-wrap items-center gap-3 text-xs md:justify-end">
                            <div className="flex items-center gap-1">
                              <span className="text-default-400">延迟</span>
                              <span
                                className={
                                  item.status === "PASS" &&
                                  item.latencyMs !== undefined &&
                                  item.latencyMs > 0
                                    ? `font-semibold ${getLatencyToneClass(item.latencyMs)}`
                                    : "text-default-400"
                                }
                              >
                                {item.status === "PASS" &&
                                item.latencyMs !== undefined &&
                                item.latencyMs > 0
                                  ? `${item.latencyMs.toFixed(1)} ms`
                                  : "-"}
                              </span>
                            </div>
                            <div className="flex items-center gap-1">
                              <span className="text-default-400">失败率</span>
                              <span
                                className={
                                  item.status === "FAIL"
                                    ? "font-medium text-danger"
                                    : "text-default-600"
                                }
                              >
                                {rate !== undefined
                                  ? `${rate.toFixed(1)}%`
                                  : item.status === "FAIL"
                                    ? "100.0%"
                                    : "-"}
                              </span>
                            </div>
                            {grade ? (
                              <Chip
                                color={grade.color}
                                size="sm"
                                variant="flat"
                              >
                                {grade.text}
                              </Chip>
                            ) : null}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </section>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}

export interface BusinessDiagnosisTarget {
  businessType: BusinessHealthType;
  subType: BusinessSubType;
  businessId: number;
  businessName: string;
}

const subTypeDisplayName: Record<BusinessSubType, string> = {
  single: "单端口转发",
  tunnel: "隧道转发",
  multiport: "多端口转发",
};

interface BusinessDiagnosisModalProps {
  target: BusinessDiagnosisTarget | null;
  onClose: () => void;
}

export function BusinessDiagnosisModal({
  target,
  onClose,
}: BusinessDiagnosisModalProps) {
  const [loading, setLoading] = useState(false);
  const [errorText, setErrorText] = useState("");
  const [measuredAt, setMeasuredAt] = useState<number | undefined>(undefined);
  const [overallStatus, setOverallStatus] = useState<string | undefined>(undefined);
  const [estimatedLatencyMs, setEstimatedLatencyMs] = useState<number | undefined>(undefined);
  const [faultLocation, setFaultLocation] = useState<string | undefined>(undefined);
  const [faultReason, setFaultReason] = useState<string | undefined>(undefined);
  const [tcpNotApplicable, setTcpNotApplicable] = useState(false);
  const [notApplicableMessage, setNotApplicableMessage] = useState<string | undefined>(undefined);
  const [items, setItems] = useState<DiagnosisDisplayItem[]>([]);
  const genRef = useRef(0);

  const runProbe = useCallback(async (probeTarget: BusinessDiagnosisTarget) => {
    const gen = ++genRef.current;
    setLoading(true);
    setErrorText("");
    setItems([]);
    setOverallStatus("RUNNING");
    setEstimatedLatencyMs(undefined);
    setFaultLocation(undefined);
    setFaultReason(undefined);
    setTcpNotApplicable(false);
    setNotApplicableMessage(undefined);

    try {
      if (probeTarget.businessType === "ix_route") {
        const res = await diagnoseIXRoute(probeTarget.businessId);
        if (gen !== genRef.current) return;
        setLoading(false);
        if (res.code !== 0 || !res.data) {
          setOverallStatus("FAIL");
          setErrorText(res.msg || "链路探测失败");
          return;
        }
        const d = res.data as IXRouteDiagnosisApiItem;
        setMeasuredAt(d.completedTime || Date.now());
        setOverallStatus(d.overallStatus);
        setEstimatedLatencyMs(d.estimatedLatencyMs);
        setFaultLocation(d.faultLocation);
        setFaultReason(d.faultReason);
        setTcpNotApplicable(Boolean(d.tcpNotApplicable));
        setNotApplicableMessage(d.message);
        setItems(
          (d.legs || []).map((leg, idx) => ({
            id: `${leg.leg}-${idx}`,
            section:
              leg.section || (leg.leg === "gz_to_ix" ? "隧道链路" : "目标连接"),
            path: `${leg.from} → ${leg.to}`,
            target: leg.target,
            protocol: leg.protocol,
            status: leg.status,
            latencyMs: leg.status === "PASS" ? leg.latencyMs : undefined,
            failureRate: leg.failureRate ?? leg.loss,
            successCount: leg.successCount,
            totalCount: leg.totalCount,
            quality: leg.quality,
            message: leg.error,
          })),
        );
      } else {
        const res = await diagnoseForward(probeTarget.businessId);
        if (gen !== genRef.current) return;
        setLoading(false);
        if (res.code !== 0 || !res.data) {
          setOverallStatus("FAIL");
          setErrorText(res.msg || "链路探测失败");
          return;
        }
        const d = res.data as ForwardDiagnosisResult;
        setMeasuredAt(d.timestamp || Date.now());
        setOverallStatus(d.overallStatus);
        setEstimatedLatencyMs(d.estimatedLatencyMs);
        setFaultLocation(d.faultLocation);
        setFaultReason(d.faultReason);
        setTcpNotApplicable(Boolean(d.tcpNotApplicable));
        setNotApplicableMessage(d.message);
        setItems(
          (d.results || []).map((entry, idx) => {
            const st = entry.status || (entry.success ? "PASS" : "FAIL");
            const path =
              entry.fromLabel && entry.toLabel
                ? `${entry.fromLabel} → ${entry.toLabel}`
                : entry.description;
            const targetStr =
              entry.target ||
              (entry.targetIp && entry.targetPort
                ? `${entry.targetIp}:${entry.targetPort}`
                : entry.targetIp);
            return {
              id: `${entry.nodeId}-${entry.targetIp}-${entry.targetPort || 0}-${idx}`,
              section:
                entry.section ||
                (entry.toChainType && entry.toChainType > 0
                  ? "隧道链路"
                  : "目标连接"),
              path,
              target: targetStr,
              protocol: entry.protocol || "tcp",
              status: st,
              latencyMs: st === "PASS" ? entry.averageTime : undefined,
              failureRate: entry.failureRate ?? entry.packetLoss,
              successCount: entry.successCount,
              totalCount: entry.totalCount,
              quality: entry.quality,
              message: entry.message,
            };
          }),
        );
      }
    } catch {
      if (gen !== genRef.current) return;
      setLoading(false);
      setOverallStatus("FAIL");
      setErrorText("探测请求异常，请稍后重试");
    }
  }, []);

  useEffect(() => {
    if (target) {
      void runProbe(target);
    } else {
      genRef.current += 1;
    }
  }, [target, runProbe]);

  return (
    <Modal
      isOpen={Boolean(target)}
      placement="center"
      scrollBehavior="inside"
      size="2xl"
      onOpenChange={(open) => {
        if (!open) {
          genRef.current += 1;
          onClose();
        }
      }}
    >
      <ModalContent>
        <ModalHeader>链路探测结果</ModalHeader>
        <ModalBody>
          {errorText ? (
            <Alert
              color="danger"
              description={errorText}
              title="探测失败"
              variant="flat"
            />
          ) : null}
          {target ? (
            <DiagnosisResultView
              businessType={subTypeDisplayName[target.subType]}
              estimatedLatencyMs={estimatedLatencyMs}
              faultLocation={faultLocation}
              faultReason={faultReason}
              items={items}
              loading={loading}
              measuredAt={measuredAt}
              notApplicableMessage={notApplicableMessage}
              overallStatus={overallStatus}
              ruleName={target.businessName}
              tcpNotApplicable={tcpNotApplicable}
            />
          ) : null}
        </ModalBody>
        <ModalFooter>
          <Button variant="light" onPress={onClose}>
            关闭
          </Button>
          {target ? (
            <Button
              color="primary"
              isLoading={loading}
              onPress={() => void runProbe(target)}
            >
              重新诊断
            </Button>
          ) : null}
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
