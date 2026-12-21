import React, { useEffect, useState } from "react";
import {
  Banner,
  Button,
  Input,
  LayerDialog,
  Select,
  Switch,
} from "@cloudflare/kumo";
import { errText } from "../api.js";

const THEME_ITEMS = { auto: "跟随系统", dark: "暗黑模式", light: "浅色模式" };
const PAGE_SIZE_ITEMS = { "0": "全部显示", "10": "10 个", "20": "20 个", "50": "50 个", "100": "100 个", "200": "200 个" };
const ROUTING_ITEMS = { smart: "智能分流（国内直连）", all: "全局代理" };
const AUTOLOCK_ITEMS = { "0": "从不自动锁定", "5": "5 分钟", "15": "15 分钟", "30": "30 分钟", "60": "1 小时" };

export default function SettingsDialog({
  open,
  settings,
  onOpenChange,
  onSave,
  onRestoreHidden,
  onChangePin,
  onExportConfig,
  onImportConfig,
}) {
  const [form, setForm] = useState(null);
  const [saving, setSaving] = useState(false);
  const [restoring, setRestoring] = useState(false);
  const [configBusy, setConfigBusy] = useState(false);
  const [error, setError] = useState("");
  const [showPin, setShowPin] = useState(false);
  const [oldPin, setOldPin] = useState("");
  const [newPin, setNewPin] = useState("");
  const [pinBusy, setPinBusy] = useState(false);
  const [pinError, setPinError] = useState("");

  useEffect(() => {
    if (!open) return;
    setError("");
    setSaving(false);
    setRestoring(false);
    setConfigBusy(false);
    setShowPin(false);
    setOldPin("");
    setNewPin("");
    setPinError("");
    setForm({
      theme: settings.theme || "auto",
      zone_page_size: String(settings.zone_page_size ?? 10),
      aggregate_all_default: settings.aggregate_all_default !== false,
      proxy_enabled: !!settings.proxy_enabled,
      proxy_url: settings.proxy_url || "",
      proxy_routing: settings.proxy_routing || "smart",
      auto_lock_minutes: String(settings.auto_lock_minutes ?? 15),
    });
  }, [open, settings]);

  const set = (key, value) => setForm((prev) => ({ ...prev, [key]: value }));

  async function handleSave(e) {
    e.preventDefault();
    if (!form) return;
    setError("");
    const updated = {
      ...settings,
      theme: form.theme,
      zone_page_size: parseInt(form.zone_page_size, 10) || 0,
      aggregate_all_default: form.aggregate_all_default,
      proxy_enabled: form.proxy_enabled,
      proxy_url: form.proxy_url.trim(),
      proxy_routing: form.proxy_routing,
      auto_lock_minutes: parseInt(form.auto_lock_minutes, 10) || 0,
    };
    setSaving(true);
    try {
      const ok = await onSave(updated);
      if (ok) onOpenChange(false);
    } finally {
      setSaving(false);
    }
  }

  async function handleRestore() {
    setRestoring(true);
    try {
      await onRestoreHidden();
    } finally {
      setRestoring(false);
    }
  }

  async function handleChangePin() {
    setPinError("");
    if (!oldPin.trim() || !newPin.trim()) {
      setPinError("原 PIN 码和新 PIN 码均不能为空");
      return;
    }
    setPinBusy(true);
    try {
      const ok = await onChangePin(oldPin.trim(), newPin.trim());
      if (ok) {
        setOldPin("");
        setNewPin("");
        setShowPin(false);
      }
    } catch (e) {
      setPinError(errText(e));
    } finally {
      setPinBusy(false);
    }
  }

  return (
    <LayerDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next && (saving || restoring || pinBusy || configBusy)) return;
        onOpenChange(next);
      }}
      dismissDisabled={saving || restoring || pinBusy || !!configBusy}
    >
      <LayerDialog.Content size="lg">
        <LayerDialog.Title>
          <span className="dialog-title">系统设置</span>
        </LayerDialog.Title>
        <LayerDialog.Description>
          <span className="dialog-desc">配置界面外观、域名展示、网络代理与安全锁定策略。</span>
        </LayerDialog.Description>
        <LayerDialog.Body>
          {form && (
            <form id="settings-form" className="form-stack settings-dialog" onSubmit={handleSave}>
              {error && <Banner variant="error" title="设置保存失败" description={error} />}
              <div className="settings-grid">
                <fieldset className="settings-section">
                  <legend>外观</legend>
                  <div className="settings-section-body">
                    <Select
                      label="界面主题"
                      value={form.theme}
                      onValueChange={(v) => v && set("theme", v)}
                      items={THEME_ITEMS}
                      className="w-full"
                    />
                  </div>
                </fieldset>

                <fieldset className="settings-section">
                  <legend>安全与锁定</legend>
                  <div className="settings-section-body">
                    <Select
                      label="闲置自动锁定"
                      value={form.auto_lock_minutes}
                      onValueChange={(v) => v !== null && set("auto_lock_minutes", v)}
                      items={AUTOLOCK_ITEMS}
                      className="w-full"
                    />
                    <div className="settings-inline">
                      <div className="settings-inline-text">
                        <span className="settings-inline-title">安全 PIN 码</span>
                        <span className="settings-inline-desc">修改后使用新密钥重新加密全部账号凭据</span>
                      </div>
                      <Button
                        type="button"
                        variant="secondary"
                        onClick={() => {
                          setShowPin((v) => !v);
                          setPinError("");
                        }}
                      >
                        {showPin ? "取消" : "修改 PIN"}
                      </Button>
                    </div>
                    {showPin && (
                      <div className="settings-subcard">
                        {pinError && <div role="alert" className="text-xs text-kumo-danger">{pinError}</div>}
                        <Input
                          className="w-full"
                          label="原 PIN 码"
                          type="password"
                          maxLength={16}
                          autoComplete="current-password"
                          value={oldPin}
                          onChange={(e) => setOldPin(e.target.value)}
                        />
                        <Input
                          className="w-full"
                          label="新 PIN 码（4~16 位）"
                          type="password"
                          maxLength={16}
                          autoComplete="new-password"
                          value={newPin}
                          onChange={(e) => setNewPin(e.target.value)}
                        />
                        <div className="settings-subcard-actions">
                          <Button
                            type="button"
                            variant="ghost"
                            disabled={pinBusy}
                            onClick={() => {
                              setShowPin(false);
                              setOldPin("");
                              setNewPin("");
                              setPinError("");
                            }}
                          >
                            取消
                          </Button>
                          <Button type="button" variant="primary" loading={pinBusy} onClick={handleChangePin}>
                            确认修改
                          </Button>
                        </div>
                      </div>
                    )}
                  </div>
                </fieldset>

                <fieldset className="settings-section">
                  <legend>域名展示</legend>
                  <div className="settings-section-body">
                    <Select
                      label="域名列表每页数量"
                      value={form.zone_page_size}
                      onValueChange={(v) => v !== null && set("zone_page_size", v)}
                      items={PAGE_SIZE_ITEMS}
                      className="w-full"
                    />
                    <Switch
                      label="启动时默认聚合所有云厂商"
                      checked={form.aggregate_all_default}
                      onCheckedChange={(v) => set("aggregate_all_default", v)}
                    />
                    <div>
                      <Button type="button" variant="secondary" loading={restoring} onClick={handleRestore}>
                        恢复全部已隐藏域名
                      </Button>
                    </div>
                  </div>
                </fieldset>

                <fieldset className="settings-section">
                  <legend>配置备份</legend>
                  <div className="settings-section-body">
                    <div className="settings-inline">
                      <div className="settings-inline-text">
                        <span className="settings-inline-title">导入与导出配置</span>
                        <span className="settings-inline-desc">导出设置与账号加密凭据；导入后需用对应 PIN 解锁</span>
                      </div>
                    </div>
                    <div className="settings-backup-actions">
                      <Button
                        type="button"
                        variant="secondary"
                        loading={configBusy === "export"}
                        disabled={!!configBusy}
                        onClick={async () => {
                          setConfigBusy("export");
                          try {
                            await onExportConfig?.();
                          } finally {
                            setConfigBusy(false);
                          }
                        }}
                      >
                        导出配置
                      </Button>
                      <Button
                        type="button"
                        variant="secondary"
                        loading={configBusy === "import"}
                        disabled={!!configBusy}
                        onClick={() => {
                          onImportConfig?.();
                        }}
                      >
                        导入配置
                      </Button>
                    </div>
                  </div>
                </fieldset>

                <fieldset className="settings-section">
                  <legend>网络代理</legend>
                  <div className="settings-section-body">
                    <Switch
                      label="启用 API 代理加速"
                      checked={form.proxy_enabled}
                      onCheckedChange={(v) => set("proxy_enabled", v)}
                    />
                    <Input
                      className="w-full"
                      label="代理地址"
                      value={form.proxy_url}
                      onChange={(e) => set("proxy_url", e.target.value)}
                      placeholder="socks5://127.0.0.1:7890 或 http://127.0.0.1:7890"
                    />
                    <Select
                      label="代理路由"
                      value={form.proxy_routing}
                      onValueChange={(v) => v && set("proxy_routing", v)}
                      items={ROUTING_ITEMS}
                      className="w-full"
                    />
                  </div>
                </fieldset>
              </div>
            </form>
          )}
        </LayerDialog.Body>
        <LayerDialog.Actions dismissLabel="取消">
          <LayerDialog.Action form="settings-form" type="submit" loading={saving} disabled={!form}>
            保存设置
          </LayerDialog.Action>
        </LayerDialog.Actions>
      </LayerDialog.Content>
    </LayerDialog.Root>
  );
}
