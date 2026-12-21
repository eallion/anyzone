import React, { useEffect, useMemo, useState } from "react";
import {
  Banner,
  Checkbox,
  Input,
  LayerDialog,
  Select,
} from "@cloudflare/kumo";
import { api, errText } from "../api.js";
import { notify } from "../toast.js";
import LineTreeSelect from "./LineTreeSelect.jsx";
import { firstLineId, normalizeLineTree } from "../lineTree.js";

const TYPE_ORDER = ["A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "HTTPS", "SVCB", "ALIAS", "PTR", "TLSA", "SSHFP", "SPF", "LOC", "NAPTR", "DS"];

export default function RecordDialog({ open, mode, record, zone, meta, lines, records, onOpenChange, onSaved }) {
  const editing = mode === "edit" && !!record;
  const [form, setForm] = useState({
    type: "A",
    name: "",
    content: "",
    ttl: "600",
    priority: "10",
    comment: "",
    line: "",
    proxied: false,
  });
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  const typeOptions = useMemo(() => {
    const set = new Set(meta?.record_types || []);
    for (const r of records || []) {
      if (r.type) set.add(String(r.type).toUpperCase());
    }
    if (editing && record?.type) set.add(String(record.type).toUpperCase());
    return [...set].sort((a, b) => {
      const ia = TYPE_ORDER.indexOf(a);
      const ib = TYPE_ORDER.indexOf(b);
      return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib) || a.localeCompare(b);
    });
  }, [meta, records, editing, record]);

  const lineTree = useMemo(() => {
    const base = normalizeLineTree(lines);
    if (!editing || !record) return base;
    const selected = record.line || record.line_name || "";
    if (!selected) return base;
    const exists = (function has(nodes) {
      for (const node of nodes) {
        if (node.id === selected || node.full_name === selected || node.name === selected) return true;
        if (has(node.children || [])) return true;
      }
      return false;
    })(base);
    if (exists) return base;
    return [...base, { id: selected, key: selected, name: record.line_name || selected, full_name: record.line_name || selected, children: [] }];
  }, [lines, editing, record]);

  useEffect(() => {
    if (!open) return;
    setError("");
    setSaving(false);
    if (editing && record) {
      setForm({
        type: String(record.type || "A").toUpperCase(),
        name: record.name || "",
        content: record.content || "",
        ttl: String(record.ttl || 600),
        priority: String(record.priority || 10),
        comment: record.comment || "",
        line: record.line || record.line_name || "",
        proxied: !!record.proxied,
      });
    } else {
      const preferred = meta?.record_types?.includes("A") ? "A" : (typeOptions[0] || "A");
      setForm({
        type: preferred,
        name: "",
        content: "",
        ttl: "600",
        priority: "10",
        comment: "",
        line: firstLineId(lineTree) || "",
        proxied: false,
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, editing, record?.id]);

  const typeItems = Object.fromEntries(typeOptions.map((t) => [t, t]));
  const showPriority = form.type === "MX" || form.type === "SRV";
  const showProxied = !!meta?.supports_proxied && ["A", "AAAA", "CNAME"].includes(form.type);
  const showLine = !!meta?.supports_lines && lineTree.length > 0;

  async function handleSubmit(e) {
    e.preventDefault();
    if (!zone) return;
    setError("");
    const name = form.name.trim();
    const content = form.content.trim();
    const ttl = parseInt(form.ttl, 10);
    const priority = parseInt(form.priority, 10) || 0;
    if (!name || !content) {
      setError("主机记录和记录值不能为空");
      return;
    }
    if (!Number.isFinite(ttl) || ttl < 1) {
      setError("TTL 必须为大于 0 的整数");
      return;
    }
    const payload = {
      id: editing ? record.id : "",
      type: form.type,
      name,
      content,
      ttl,
      priority: showPriority ? Math.max(0, priority) : 0,
      comment: form.comment.trim(),
      line: showLine ? form.line : "",
    };
    if (showProxied) payload.proxied = form.proxied;
    setSaving(true);
    try {
      if (editing) await api.updateRecord(zone.account_id, zone.id, zone.name, payload);
      else await api.createRecord(zone.account_id, zone.id, zone.name, payload);
      notify(editing ? "记录修改成功" : "记录新增成功", "success");
      onSaved();
      onOpenChange(false);
    } catch (err) {
      setError(errText(err));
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
          <span className="dialog-title">{editing ? "编辑解析记录" : "新增解析记录"}</span>
        </LayerDialog.Title>
        <LayerDialog.Description>
          <span className="dialog-desc">
            {zone ? `域名：${zone.name}${meta?.name ? ` · ${meta.name}` : ""}` : ""}
          </span>
        </LayerDialog.Description>
        <LayerDialog.Body>
          <form id="record-form" className="form-stack" onSubmit={handleSubmit}>
            {error && <Banner variant="error" title="无法保存记录" description={error} />}
            <div className="form-grid-2">
              <Select
                label="记录类型"
                value={form.type}
                onValueChange={(v) => v && setForm((prev) => ({ ...prev, type: v }))}
                items={typeItems}
                className="w-full"
              />
              <Input
                label="主机记录"
                value={form.name}
                onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                placeholder="@ 或 www"
                required
                autoFocus
              />
            </div>
            <Input
              label="记录值"
              value={form.content}
              onChange={(e) => setForm((prev) => ({ ...prev, content: e.target.value }))}
              placeholder="例如 1.2.3.4 或 target.example.com"
              required
            />
            <div className={showLine && showPriority ? "form-grid-3" : "form-grid-2"}>
              {showLine && (
                <LineTreeSelect
                  label="解析线路"
                  className="w-full"
                  lines={lineTree}
                  value={form.line || firstLineId(lineTree) || ""}
                  onChange={(v) => setForm((prev) => ({ ...prev, line: v || "" }))}
                  placeholder="搜索或选择线路"
                />
              )}
              <Input
                label="TTL（秒，1 表示自动）"
                type="number"
                min={1}
                value={form.ttl}
                onChange={(e) => setForm((prev) => ({ ...prev, ttl: e.target.value }))}
                required
              />
              {showPriority && (
                <Input
                  label="优先级"
                  type="number"
                  min={0}
                  max={65535}
                  value={form.priority}
                  onChange={(e) => setForm((prev) => ({ ...prev, priority: e.target.value }))}
                />
              )}
            </div>
            {showProxied && (
              <Checkbox
                label="开启 Cloudflare 代理加速（CDN Proxy）"
                checked={form.proxied}
                onCheckedChange={(checked) => setForm((prev) => ({ ...prev, proxied: checked }))}
              />
            )}
            <Input
              label="备注说明"
              value={form.comment}
              onChange={(e) => setForm((prev) => ({ ...prev, comment: e.target.value }))}
              placeholder="可选"
            />
          </form>
        </LayerDialog.Body>
        <LayerDialog.Actions dismissLabel="取消">
          <LayerDialog.Action form="record-form" type="submit" loading={saving}>
            {editing ? "保存修改" : "保存记录"}
          </LayerDialog.Action>
        </LayerDialog.Actions>
      </LayerDialog.Content>
    </LayerDialog.Root>
  );
}
