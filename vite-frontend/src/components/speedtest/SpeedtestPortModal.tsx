import { useEffect, useState } from "react";
import toast from "react-hot-toast";

import { Button } from "@/shadcn-bridge/heroui/button";
import { Input } from "@/shadcn-bridge/heroui/input";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { setNodeSpeedtestPort } from "@/api";

export interface SpeedtestPortTarget {
  id: number;
  name: string;
  role?: string;
  port?: string;
  speedtestPort?: number;
}

interface Props {
  isOpen: boolean;
  node: SpeedtestPortTarget | null;
  onClose: () => void;
  onUpdated: () => void;
}

export function SpeedtestPortModal({ isOpen, node, onClose, onUpdated }: Props) {
  const [portInput, setPortInput] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (isOpen && node) {
      setPortInput(node.speedtestPort && node.speedtestPort > 0 ? String(node.speedtestPort) : "");
    }
  }, [isOpen, node]);

  const handleAction = async (mode: "auto" | "manual" | "clear") => {
    if (!node) return;
    let portVal = 0;
    if (mode === "manual") {
      portVal = Number(portInput.trim());
      if (!Number.isInteger(portVal) || portVal < 1024 || portVal > 65535) {
        toast.error("请输入 1024-65535 之间的有效端口号");
        return;
      }
    }
    setSubmitting(true);
    try {
      const res = await setNodeSpeedtestPort({
        nodeId: node.id,
        mode,
        port: mode === "manual" ? portVal : undefined,
      });
      if (res.code === 0) {
        const assigned = Number(res.data?.speedtestPort ?? 0);
        if (mode === "clear") {
          toast.success(`已释放「${node.name}」的测速专用端口`);
        } else {
          toast.success(`已配置「${node.name}」测速专用端口：${assigned}`);
        }
        onUpdated();
        onClose();
      } else {
        toast.error(res.msg || "测速专用端口配置失败");
      }
    } catch {
      toast.error("网络异常，配置失败");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal backdrop="blur" isOpen={isOpen} size="md" onOpenChange={(open) => !open && onClose()}>
      <ModalContent>
        <ModalHeader className="flex flex-col gap-1">
          <span>测速专用端口配置</span>
          {node && (
            <span className="text-xs font-normal text-default-500">
              主机：{node.name}（允许范围：{node.port || "未设置"}）
            </span>
          )}
        </ModalHeader>
        <ModalBody className="space-y-3">
          <div className="rounded-lg border border-divider bg-default-50 dark:bg-default-100/40 p-3 text-xs text-default-600 space-y-1">
            <div>• 每台主机最多配置 1 个测速专用端口，平时<strong>不监听</strong>，仅在手动测速时按需开启、测完立即关闭。</div>
            <div>• 已配置的测速专用端口会纳入统一端口保护，自动避让正常转发业务与 SSH 管理端口。</div>
          </div>
          <div className="flex items-center justify-between text-sm">
            <span className="text-default-500">当前测速专用端口</span>
            <span className="font-mono font-semibold text-foreground">
              {node?.speedtestPort && node.speedtestPort > 0 ? node.speedtestPort : "未配置"}
            </span>
          </div>
          <Input
            label="手动指定测速专用端口"
            placeholder="例如：38054（留空可直接点击自动分配）"
            size="sm"
            type="number"
            value={portInput}
            variant="bordered"
            onChange={(e) => setPortInput(e.target.value)}
          />
        </ModalBody>
        <ModalFooter className="flex flex-wrap justify-between gap-2">
          <Button
            color="danger"
            isDisabled={!node?.speedtestPort || submitting}
            size="sm"
            variant="flat"
            onPress={() => handleAction("clear")}
          >
            释放配置
          </Button>
          <div className="flex items-center gap-2">
            <Button
              color="secondary"
              isLoading={submitting}
              size="sm"
              variant="flat"
              onPress={() => handleAction("auto")}
            >
              自动分配
            </Button>
            <Button
              color="primary"
              isLoading={submitting}
              size="sm"
              onPress={() => handleAction("manual")}
            >
              保存手动端口
            </Button>
          </div>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
