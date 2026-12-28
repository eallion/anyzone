import React, { useEffect, useMemo, useState } from "react";
import {
  Badge,
  Banner,
  Checkbox,
  LayerDialog,
  Loader,
  Select,
} from "@cloudflare/kumo";
import { api, errText } from "../api.js";
import { notify } from "../toast.js";
import { providerLabel, recordKey } from "../utils.js";

const CONFLICT_ITEMS = {
  append: "追加同主机记录（推荐）",
  skip_existing: "跳过目标已有同名同类型记录",
};

const ACTION_META = {
  create: ["可迁移", "success"],
  duplicate: ["已存在，跳过", "secondary"],
  skip: ["跳过", "secondary"],
  conflict: ["冲突", "warning"],
  unsupported: ["不支持", "error"],
  created: ["已创建", "success"],
  failed: ["失败", "error"],
};

function targetKeyOf(zone) {
  return `${zone.account_id}::${zone.id}::${zone.name}`;
}

function actionInfo(action) {
  const [label, variant] = ACTION_META[action] || [action || "未知", "secondary"];
  return { label, variant };
}

export default function MigrateRecordsDialog({
  open,
  zone,
  metaByKey,
  targets,
  initialRecordIds,
  onOpenChange,
  onMigrated,
}) {
  const [targetKey, setTargetKey] = useState("");
  const [strategy, setStrategy] = useState("append");
  const [plan, setPlan] = useState(null);
  const [selectedIds, setSelectedIds] = useState(() => new Set());
  const [result, setResult] = useState(null);
  const [loading, setLoading] = useState(false);
  const [executing, setExecuting] = useState(false);
  const [error, setError] = useState("");

  const targetItems = useMemo(() => {
    const out = {};
    for (const z of targets || []) {
      const provider = providerLabel(z.provider, metaByKey) || z.provider;
      const account = z.account_name || z.account_id;
      out[targetKeyOf(z)] = `${provider} · ${account} · ${z.name}`;
    }
    return out;
  }, [targets, metaByKey]);

  const target = useMemo(
    () => (targets || []).find((z) => targetKeyOf(z) === targetKey) || null,
    [targets, targetKey]
  );

  useEffect(() => {
    if (!open) return;
    const first = targets && targets.length ? targets[0] : null;
    setTargetKey(first ? targetKeyOf(first) : "");
    setStrategy("append");
    setPlan(null);
    setResult(null);
    setError("");
    setSelectedIds(new Set());
    setLoading(false);
    setExecuting(false);
  }, [open]);

  useEffect(() => {
    if (!open || !zone || !target) return undefined;
    let alive = true;
    setLoading(true);
    setError("");
    setPlan(null);
    setResult(null);
    setSelectedIds(new Set());
    api
      .previewRecordMigration({
        source_account_id: zone.account_id,
        source_zone_id: zone.id,
        source_zone_name: zone.name,
        target_account_id: target.account_id,
        target_zone_id: target.id,
        target_zone_name: target.name,
        conflict_strategy: strategy,
      })
      .then((nextPlan) => {
        if (!alive) return;
        setPlan(nextPlan);
        const creatable = (nextPlan.items || []).filter((item) => item.can_migrate);
        const preset = initialRecordIds && initialRecordIds.length ? new Set(initialRecordIds) : null;
        const nextSelected = new Set(
          creatable
            .filter((item) => !preset || preset.has(item.source_record?.id))
            .map((item) => item.source_record?.id)
            .filter(Boolean)
        );
        setSelectedIds(nextSelected);
        setLoading(false);
      })
      .catch((e) => {
        if (!alive) return;
        setError(errText(e));
        setLoading(false);
      });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, zone?.account_id, zone?.id, targetKey, strategy]);

  const creatableItems = useMemo(
    () => (plan?.items || []).filter((item) => item.can_migrate),
    [plan]
  );
  const selectedCount = selectedIds.size;
  const allSelected = creatableItems.length > 0 && creatableItems.every((item) => selectedIds.has(item.source_record?.id));
  const someSelected = !allSelected && creatableItems.some((item) => selectedIds.has(item.source_record?.id));

  const toggleOne = (id, checked) => {
    if (!id) return;
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  };

  const toggleAll = (checked) => {
    setSelectedIds(new Set(checked ? creatableItems.map((item) => item.source_record?.id).filter(Boolean) : []));
  };

  async function handleExecute(e) {
    e.preventDefault();
    if (!zone || !target || executing) return;
    const ids = [...selectedIds];
    if (!ids.length) {
      setError("请至少选择一条可迁移记录");
      return;
    }
    setExecuting(true);
    setError("");
    try {
      const res = await api.executeRecordMigration({
        source_account_id: zone.account_id,
        source_zone_id: zone.id,
        source_zone_name: zone.name,
        target_account_id: target.account_id,
        target_zone_id: target.id,
        target_zone_name: target.name,
        selected_ids: ids,
        conflict_strategy: strategy,
      });
      setResult(res);
      if (res.failed === 0) {
        notify(`已迁移 ${res.created} 条解析记录`, "success");
      } else {
        notify(`已迁移 ${res.created} 条，${res.failed} 条失败`, "error");
      }
      onMigrated?.(res);
    } catch (err) {
      setError(errText(err));
      notify("迁移解析记录失败", "error", errText(err));
    } finally {
      setExecuting(false);
    }
  }

  const targetIsCNAME = String(target?.access_type || "").toUpperCase() === "CNAME";

  return (
    <LayerDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next && (executing || loading)) return;
        onOpenChange(next);
      }}
      dismissDisabled={executing || loading}
    >
      <LayerDialog.Content size="xl">
        <LayerDialog.Title>
          <span className="dialog-title">迁移解析记录</span>
        </LayerDialog.Title>
        <LayerDialog.Description>
          <span className="dialog-desc">
            {zone
              ? `源：${providerLabel(zone.provider, metaByKey)} · ${zone.account_name || zone.account_id} · ${zone.name}`
              : ""}
          </span>
        </LayerDialog.Description>
        <LayerDialog.Body>
          <form id="migrate-form" className="form-stack" onSubmit={handleExecute}>
            {error && <Banner variant="error" title="无法迁移解析记录" description={error} />}
            <p className="dialog-note">
              只把选中的解析记录复制到目标域名，不修改 NS，也不删除源记录。请先在域名注册商面板完成 NS 切换。
            </p>
            {!(targets || []).length ? (
              <Banner
                variant="info"
                title="没有可用的目标域名"
                description="请先在目标厂商添加同一域名，并在账号中刷新域名列表后再试。"
              />
            ) : (
              <>
                <div className="form-grid-2">
                  <Select
                    label="目标厂商与域名"
                    value={targetKey}
                    onValueChange={(v) => v && setTargetKey(v)}
                    items={targetItems}
                    className="w-full"
                    disabled={loading || executing}
                  />
                  <Select
                    label="目标已有同名同类型记录时"
                    value={strategy}
                    onValueChange={(v) => v && setStrategy(v)}
                    items={CONFLICT_ITEMS}
                    className="w-full"
                    disabled={loading || executing}
                  />
                </div>
                {targetIsCNAME && (
                  <p className="dialog-note">
                    目标域名为 CNAME 接入，权威 NS 在其他厂商；迁移只写入该平台记录，不会修改 NS。
                  </p>
                )}
                {loading && (
                  <div className="migrate-loading">
                    <Loader size="sm" />
                    <span>正在生成迁移预览...</span>
                  </div>
                )}
                {plan && !result && (
                  <div className="migrate-section">
                    <div className="migrate-toolbar">
                      <Checkbox
                        aria-label="全选可迁移记录"
                        checked={allSelected}
                        indeterminate={someSelected}
                        disabled={creatableItems.length === 0 || executing}
                        onCheckedChange={(checked) => toggleAll(!!checked)}
                      />
                      <span>
                        已选 {selectedCount} / 可迁移 {creatableItems.length} 条（共 {plan.summary?.total || 0} 条）
                      </span>
                    </div>
                    <div className="migrate-list">
                      <div className="migrate-head">
                        <span />
                        <span>类型</span>
                        <span>主机记录</span>
                        <span>记录值</span>
                        <span>状态与说明</span>
                      </div>
                      <div className="migrate-rows">
                        {(plan.items || []).map((item, idx) => {
                          const rec = item.source_record || {};
                          const id = rec.id || recordKey(rec);
                          const status = actionInfo(item.action);
                          const checked = selectedIds.has(rec.id);
                          return (
                            <div className={`migrate-row ${item.can_migrate ? "" : "disabled"}`} key={`${id}-${idx}`}>
                              <Checkbox
                                aria-label={`选择 ${rec.name || ""} ${rec.type || ""} 记录`}
                                checked={checked}
                                disabled={!item.can_migrate || executing}
                                onCheckedChange={(next) => toggleOne(rec.id, !!next)}
                              />
                              <span className="migrate-cell">
                                <Badge variant="secondary" className="font-mono text-[10px]">{rec.type || ""}</Badge>
                              </span>
                              <span className="migrate-cell mono" title={rec.name}>{rec.name || "@"}</span>
                              <span className="migrate-cell mono" title={rec.content}>{rec.content || ""}</span>
                              <span className="migrate-status">
                                <Badge variant={status.variant}>{status.label}</Badge>
                                {item.reason && <span className="migrate-status-text">{item.reason}</span>}
                              </span>
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  </div>
                )}
                {result && (
                  <div className="migrate-section">
                    <div className="migrate-summary">
                      <Badge variant="success">已创建 {result.created}</Badge>
                      <Badge variant="secondary">跳过 {result.skipped}</Badge>
                      {result.failed > 0 && <Badge variant="error">失败 {result.failed}</Badge>}
                    </div>
                    <div className="migrate-list">
                      <div className="migrate-head">
                        <span />
                        <span>类型</span>
                        <span>主机记录</span>
                        <span>记录值</span>
                        <span>迁移结果</span>
                      </div>
                      <div className="migrate-rows">
                        {(result.items || []).map((item, idx) => {
                          const status = actionInfo(item.action);
                          return (
                            <div className={`migrate-row ${item.success ? "" : "disabled"}`} key={`${item.source_record_id}-${idx}`}>
                              <span />
                              <span className="migrate-cell">
                                <Badge variant="secondary" className="font-mono text-[10px]">{item.type || ""}</Badge>
                              </span>
                              <span className="migrate-cell mono" title={item.name}>{item.name || "@"}</span>
                              <span className="migrate-cell mono" title={item.content}>{item.content || ""}</span>
                              <span className="migrate-status">
                                <Badge variant={status.variant}>{status.label}</Badge>
                                {item.message && <span className="migrate-status-text">{item.message}</span>}
                              </span>
                            </div>
                          );
                        })}
                      </div>
                    </div>
                  </div>
                )}
              </>
            )}
          </form>
        </LayerDialog.Body>
        <LayerDialog.Actions dismissLabel={result ? "关闭" : "取消"}>
          {result ? (
            <LayerDialog.Action onClick={() => onOpenChange(false)}>完成</LayerDialog.Action>
          ) : (
            <LayerDialog.Action
              form="migrate-form"
              type="submit"
              loading={executing}
              disabled={!target || loading || !plan || selectedCount === 0}
            >
              开始迁移
            </LayerDialog.Action>
          )}
        </LayerDialog.Actions>
      </LayerDialog.Content>
    </LayerDialog.Root>
  );
}
