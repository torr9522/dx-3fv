import type { ReactNode } from "react";

import { ChevronDown, Pencil, Plus, RefreshCw, Trash2 } from "lucide-react";

import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import { Chip } from "@/shadcn-bridge/heroui/chip";

type StatusColor = "default" | "success" | "warning" | "danger" | "primary";

export function ForwardPageToolbar({
  title,
  description,
  icon,
  busy = false,
  onRefresh,
  onAddBusiness,
  onAddPath,
}: {
  title: string;
  description: string;
  icon?: ReactNode;
  busy?: boolean;
  onRefresh: () => void;
  onAddBusiness: () => void;
  onAddPath?: () => void;
}) {
  return (
    <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
      <div className="min-w-0">
        <h1 className="flex items-center gap-2 text-xl font-semibold">
          {icon}
          <span>{title}</span>
        </h1>
        <p className="mt-1 text-sm text-default-500">{description}</p>
      </div>
      <div className="grid grid-cols-[auto_1fr_1fr] gap-2 sm:flex">
        <Button
          isIconOnly
          aria-label="刷新"
          isLoading={busy}
          title="刷新"
          variant="flat"
          onPress={onRefresh}
        >
          <RefreshCw className="h-4 w-4" />
        </Button>
        <Button
          color="primary"
          startContent={<Plus className="h-4 w-4" />}
          onPress={onAddBusiness}
        >
          新增业务
        </Button>
        {onAddPath && (
          <Button
            color="primary"
            startContent={<Plus className="h-4 w-4" />}
            variant="flat"
            onPress={onAddPath}
          >
            新增路径
          </Button>
        )}
      </div>
    </div>
  );
}

export function ForwardGroupContainer({
  name,
  description,
  statusText,
  statusColor = "default",
  count,
  collapsed,
  children,
  dragHandle,
  onToggle,
  onAddBusiness,
  onSpeedtest,
  speedtestLabel,
  onEdit,
  onDelete,
}: {
  name: string;
  description: string;
  statusText: string;
  statusColor?: StatusColor;
  count: number;
  collapsed: boolean;
  children: ReactNode;
  dragHandle?: ReactNode;
  onToggle: () => void;
  onAddBusiness: () => void;
  onSpeedtest?: () => void;
  speedtestLabel?: string;
  onEdit?: () => void;
  onDelete?: () => void;
}) {
  return (
    <Card className="border border-divider bg-content1 shadow-sm">
      <CardHeader className="flex flex-col items-stretch gap-3 md:flex-row md:items-center md:justify-between">
        <div className="flex min-w-0 items-start gap-2">
          <Button
            isIconOnly
            aria-label={collapsed ? `展开分组 ${name}` : `折叠分组 ${name}`}
            className="h-8 w-8 min-w-8"
            size="sm"
            title={collapsed ? "展开分组" : "折叠分组"}
            variant="light"
            onPress={onToggle}
          >
            <ChevronDown
              className={`h-4 w-4 transition-transform ${collapsed ? "-rotate-90" : "rotate-0"}`}
            />
          </Button>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="break-words font-semibold">{name}</h2>
              <Chip color={statusColor} size="sm" variant="flat">
                {statusText}
              </Chip>
              <Chip size="sm" variant="bordered">
                {count} 条业务
              </Chip>
            </div>
            <p className="mt-1 break-words text-sm text-default-500">
              {description}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {dragHandle}
          {onEdit && (
            <Button
              isIconOnly
              aria-label={`重命名分组 ${name}`}
              title="重命名分组"
              variant="flat"
              onPress={onEdit}
            >
              <Pencil className="h-4 w-4" />
            </Button>
          )}
          {onDelete && (
            <Button
              isIconOnly
              aria-label={`删除分组 ${name}`}
              color="danger"
              title="删除分组"
              variant="flat"
              onPress={onDelete}
            >
              <Trash2 className="h-4 w-4" />
            </Button>
          )}
          {onSpeedtest && (
            <Button
              color="secondary"
              size="sm"
              variant="flat"
              onPress={onSpeedtest}
            >
              {speedtestLabel || "链路测速"}
            </Button>
          )}
          <Button
            color="primary"
            startContent={<Plus className="h-4 w-4" />}
            onPress={onAddBusiness}
          >
            新增业务
          </Button>
        </div>
      </CardHeader>
      {!collapsed && <CardBody className="pt-0">{children}</CardBody>}
    </Card>
  );
}

export function ForwardBusinessList({
  emptyText,
  children,
}: {
  emptyText: string;
  children?: ReactNode;
}) {
  if (!children) {
    return (
      <div className="border-t border-divider py-8 text-center text-sm text-default-500">
        {emptyText}
      </div>
    );
  }

  return (
    <div className="divide-y divide-divider border-t border-divider">
      {children}
    </div>
  );
}

export function ForwardBusinessRow({
  identity,
  route,
  traffic,
  actions,
}: {
  identity: ReactNode;
  route: ReactNode;
  traffic: ReactNode;
  actions: ReactNode;
}) {
  return (
    <div className="grid gap-3 py-4 pl-4 sm:pl-14 md:grid-cols-2 xl:grid-cols-[minmax(255px,1.2fr)_minmax(275px,1.5fr)_minmax(175px,1fr)_auto] xl:items-center">
      <div className="min-w-0 text-left">{identity}</div>
      <div className="min-w-0">{route}</div>
      <div className="min-w-0">{traffic}</div>
      <div className="flex flex-wrap items-center gap-2 xl:justify-end">{actions}</div>
    </div>
  );
}
