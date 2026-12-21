import React, { useEffect, useMemo, useState } from "react";
import { Banner, Button, Input, LayerDialog, Select } from "@cloudflare/kumo";
import LineTreeSelect from "./LineTreeSelect.jsx";
import { findLine, normalizeLineTree } from "../lineTree.js";

const PROXIED_ITEMS = {
  keep: "保持不变",
  true: "开启代理",
  false: "关闭代理",
};

export default function BatchEditDialog({
  open,
  zone,
  meta,
  lines,
  records,
  onOpenChange,
  onSubmit,
}) {
  const [form, setForm] = useState({
    content: "",
    ttl: "",
    priority: "",
    comment: "",
    line: "",
    proxied: "keep",
  });
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  const lineTree = useMemo(() => normalizeLineTree(lines), [lines]);
  const supportsLines = !!meta?.supports_lines && lineTree.length > 0;
  const supportsProxied = !!meta?.supports_proxied;

  useEffect(() => {
    if (!open) return;
    setError("");
    setSaving(false);
    setForm({ content: "", ttl: "", priority: "", comment: "", line: "", proxied: "keep" });
  }, [open]);

  const set = (key, value) => setForm((prev) => ({ ...prev, [key]: value }));

  async function handleSubmit(e) {
    e.preventDefault();
    if (!zone || !records.length) return;
    setError("");

    const content = form.content.trim();
    const comment = form.comment.trim();
    const ttlRaw = form.ttl.trim();
    const priorityRaw = form.priority.trim();
    const lineValue = supportsLines ? form.line : "";
    const proxiedValue = supportsProxied ? form.proxied : "keep";

    let ttl = null;
    if (ttlRaw !== "") {
      const n = Number(ttlRaw);
      if (!Number.isInteger(n) || n < 1) {
        setError("TTL 必须为大于 0 的整数");
        return;
      }
      ttl = n;
    }
    let priority = null;
    if (priorityRaw !== "") {
      const n = Number(priorityRaw);
      if (!Number.isInteger(n) || n < 0 || n > 65535) {
        setError("优先级必须为 0~65535 的整数");
        return;
      }
      priority = n;
    }

    const hasChange =
      !!content ||
      ttl !== null ||
      priority !== null ||
      !!comment ||
      !!lineValue ||
      (supportsProxied && proxiedValue !== "keep");
    if (!hasChange) {
      setError("至少填写一个需要修改的字段");
      return;
    }

    const lineNode = lineValue ? findLine(lineTree, lineValue) : null;
    const lineLabel = lineNode ? lineNode.full_name || lineNode.name : lineValue;

    const updates = records.map((rec) => {
      const next = { ...rec };
      if (content) next.content = content;
      if (ttl !== null) next.ttl = ttl;
      if (comment) next.comment = comment;
      const type = String(rec.type || "").toUpperCase();
      if (priority !== null && (type === "MX" || type === "SRV")) {
        next.priority = priority;
      }
      if (lineValue) {
        next.line = lineValue;
        next.line_name = lineLabel;
      }
      if (supportsProxied && proxiedValue !== "keep" && ["A", "AAAA", "CNAME"].includes(type)) {
        next.proxied = proxiedValue === "true";
      }
      return next;
    });

    setSaving(true);
    try {
      const ok = await onSubmit(updates);
      if (ok) onOpenChange(false);
    } finally {
      setSaving(false);
    }
  }

  return (
    <LayerDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next && saving) return;
        onOpenChange(next);
      }}
      dismissDisabled={saving}
    >
      <LayerDialog.Content size="lg">
        <LayerDialog.Title>
          <span className="dialog-title">批量修改解析记录</span>
        </LayerDialog.Title>
        <LayerDialog.Description>
          <span className="dialog-desc">
            {zone ? `域名：${zone.name}${meta?.name ? ` · ${meta.name}` : ""}` : ""}
          </span>
        </LayerDialog.Description>
        <LayerDialog.Body>
          <form id="batch-edit-form" className="form-stack" onSubmit={handleSubmit}>
            {error && <Banner variant="error" title="无法批量修改" description={error} />}
            <p className="dialog-note">
              已选择当前筛选结果中的 {records.length} 条记录；留空的字段保持不变。代理状态与优先级仅作用于适用记录类型。
            </p>
            <div className="form-grid-2">
              <Input
                label="记录值"
                value={form.content}
                onChange={(e) => set("content", e.target.value)}
                placeholder="留空保持不变"
                autoComplete="off"
                spellCheck={false}
              />
              <Input
                label="TTL（秒，1 表示自动）"
                type="number"
                min={1}
                value={form.ttl}
                onChange={(e) => set("ttl", e.target.value)}
                placeholder="留空保持不变"
              />
            </div>
            <div className="form-grid-2">
              <Input
                label="优先级（MX / SRV）"
                type="number"
                min={0}
                max={65535}
                value={form.priority}
                onChange={(e) => set("priority", e.target.value)}
                placeholder="留空保持不变"
              />
              <Input
                label="备注说明"
                value={form.comment}
                onChange={(e) => set("comment", e.target.value)}
                placeholder="留空保持不变"
              />
            </div>
            {(supportsLines || supportsProxied) && (
              <div className="form-grid-2">
                {supportsLines && (
                  <LineTreeSelect
                    label="解析线路"
                    className="w-full"
                    lines={lineTree}
                    value={form.line}
                    onChange={(v) => set("line", v)}
                    emptyOptionLabel="保持不变"
                    placeholder="保持不变"
                  />
                )}
                {supportsProxied && (
                  <Select
                    label="代理状态"
                    value={form.proxied}
                    onValueChange={(v) => v && set("proxied", v)}
                    items={PROXIED_ITEMS}
                    className="w-full"
                  />
                )}
              </div>
            )}
          </form>
        </LayerDialog.Body>
        <LayerDialog.Actions dismissLabel="取消">
          <LayerDialog.Action form="batch-edit-form" type="submit" loading={saving}>
            批量修改
          </LayerDialog.Action>
        </LayerDialog.Actions>
      </LayerDialog.Content>
    </LayerDialog.Root>
  );
}
