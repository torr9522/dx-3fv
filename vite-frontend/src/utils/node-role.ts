export const NO_ENTRY_NODES_HINT =
  "暂无可用的前置入口节点，请先在节点管理中设置节点角色。";
export const NO_IX_NODES_HINT =
  "暂无可用的 IX 中转节点，请先在节点管理中设置节点角色。";

export function filterEntryNodes<T extends { role?: string }>(nodes: T[]): T[] {
  return nodes.filter(
    (node) => (node.role || "").trim().toLowerCase() === "entry",
  );
}

export function filterIXNodes<T extends { role?: string }>(nodes: T[]): T[] {
  return nodes.filter(
    (node) => (node.role || "").trim().toLowerCase() === "ix",
  );
}
