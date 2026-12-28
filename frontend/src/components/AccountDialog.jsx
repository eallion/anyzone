import React, { useEffect, useMemo, useState } from "react";
import {
  Banner,
  Button,
  Input,
  LayerDialog,
  Loader,
  Radio,
  Select,
  SensitiveInput,
} from "@cloudflare/kumo";
import { api, errText } from "../api.js";
import { notify } from "../toast.js";

const emptyCred = () => ({
  token: "",
  ak: "",
  sk: "",
  region: "",
  btAccountId: "",
  dpMode: "token",
  dpId: "",
  dpToken: "",
  dpAk: "",
  dpSk: "",
  pbKey: "",
  pbSecret: "",
  srvUrl: "",
  srvKey: "",
});

function credFromDetail(kind, creds = {}) {
  const c = emptyCred();
  if (kind === "token") {
    c.token = creds.api_token || creds.token || "";
  } else if (kind === "aksk") {
    c.ak = creds.access_key_id || creds.api_key || "";
    c.sk = creds.access_key_secret || creds.api_secret || "";
    c.region = creds.region || "";
  } else if (kind === "dnspod") {
    if (creds.access_key_id || creds.api_key) {
      c.dpMode = "secret";
      c.dpAk = creds.access_key_id || creds.api_key || "";
      c.dpSk = creds.access_key_secret || creds.api_secret || "";
    } else {
      c.dpMode = "token";
      c.dpId = creds.token_id || "";
      c.dpToken = creds.token || "";
    }
  } else if (kind === "baota") {
    c.btAccountId = creds.account_id || "";
    c.ak = creds.access_key_id || "";
    c.sk = creds.access_key_secret || "";
  } else if (kind === "porkbun") {
    c.pbKey = creds.api_key || creds.access_key_id || "";
    c.pbSecret = creds.secret_api_key || creds.api_secret || "";
  } else {
    c.srvUrl = creds.server_url || "";
    c.srvKey = creds.api_token || creds.api_key || "";
  }
  return c;
}

function collectCreds(meta, c) {
  const kind = meta.cred_kind;
  if (kind === "token") {
    if (!c.token.trim()) throw new Error("请输入 API Token");
    return JSON.stringify({ api_token: c.token.trim() });
  }
  if (kind === "aksk") {
    if (!c.ak.trim() || !c.sk.trim()) throw new Error("请输入 Key 与 Secret");
    const obj = { access_key_id: c.ak.trim(), access_key_secret: c.sk.trim() };
    if (c.region.trim()) obj.region = c.region.trim();
    return JSON.stringify(obj);
  }
  if (kind === "dnspod") {
    if (c.dpMode === "secret") {
      if (!c.dpAk.trim() || !c.dpSk.trim()) throw new Error("请输入 SecretId 和 SecretKey");
      return JSON.stringify({ access_key_id: c.dpAk.trim(), access_key_secret: c.dpSk.trim() });
    }
    if (!c.dpId.trim() || !c.dpToken.trim()) throw new Error("请输入 DNSPod Token ID 和 Token");
    return JSON.stringify({ token_id: c.dpId.trim(), token: c.dpToken.trim() });
  }
  if (kind === "baota") {
    if (!c.btAccountId.trim() || !c.ak.trim() || !c.sk.trim()) throw new Error("请输入 Account ID、Access Key 和 Secret Key");
    return JSON.stringify({
      account_id: c.btAccountId.trim(),
      access_key_id: c.ak.trim(),
      access_key_secret: c.sk.trim(),
    });
  }
  if (kind === "porkbun") {
    if (!c.pbKey.trim() || !c.pbSecret.trim()) throw new Error("请输入 Porkbun API Key 和 Secret API Key");
    return JSON.stringify({ api_key: c.pbKey.trim(), secret_api_key: c.pbSecret.trim() });
  }
  if (!c.srvUrl.trim() || !c.srvKey.trim()) throw new Error("请输入服务器地址和 API Key");
  return JSON.stringify({ server_url: c.srvUrl.trim(), api_token: c.srvKey.trim() });
}

export default function AccountDialog({ open, mode, account, metas, metaByKey, onOpenChange, onSaved }) {
  const [form, setForm] = useState({ name: "", provider: "", proxy: "", cred: emptyCred() });
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [error, setError] = useState("");
  const editing = mode === "edit" && !!account;

  const providerItems = useMemo(() => Object.fromEntries(metas.map((m) => [m.key, m.name])), [metas]);
  const meta = metaByKey[form.provider];

  useEffect(() => {
    if (!open) return;
    let alive = true;
    setError("");
    setLoading(false);
    setSaving(false);
    setTesting(false);
    if (!editing) {
      const defaultProvider = metaByKey.cloudflare ? "cloudflare" : (metas[0]?.key || "");
      setForm({ name: "", provider: defaultProvider, proxy: "", cred: emptyCred() });
      return () => {
        alive = false;
      };
    }
    setLoading(true);
    api
      .getAccountDetail(account.id)
      .then((detail) => {
        if (!alive) return;
        const m = metaByKey[detail.provider] || {};
        setForm({
          name: detail.name || "",
          provider: detail.provider,
          proxy: detail.custom_proxy || "",
          cred: credFromDetail(m.cred_kind, detail.credentials || {}),
        });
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
  }, [open, editing, account?.id]);

  const updateCred = (key, value) => setForm((prev) => ({ ...prev, cred: { ...prev.cred, [key]: value } }));

  async function handleTest() {
    if (!meta) return;
    setError("");
    let creds;
    try {
      creds = collectCreds(meta, form.cred);
    } catch (e) {
      setError(errText(e));
      return;
    }
    setTesting(true);
    try {
      await api.testAccount(meta.key, creds);
      notify("连接测试成功，凭据有效", "success");
    } catch (e) {
      notify("连通性测试失败", "error", errText(e));
    } finally {
      setTesting(false);
    }
  }

  async function handleSave(e) {
    e.preventDefault();
    if (!meta) return;
    setError("");
    const name = form.name.trim();
    if (!name) {
      setError("请输入账号备注名称");
      return;
    }
    let creds;
    try {
      creds = collectCreds(meta, form.cred);
    } catch (err) {
      setError(errText(err));
      return;
    }
    setSaving(true);
    try {
      if (editing) await api.updateAccount(account.id, name, form.provider, creds, form.proxy.trim());
      else await api.addAccount(name, form.provider, creds, form.proxy.trim());
      notify(editing ? "账号配置已更新" : "账号已添加并加密保存", "success");
      await onSaved();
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
        if (!next && (saving || testing)) return;
        onOpenChange(next);
      }}
      dismissDisabled={saving || testing}
    >
      <LayerDialog.Content size="lg">
        <LayerDialog.Title>
          <span className="dialog-title">{editing ? `修改账号配置 - ${account?.name || ""}` : "添加云厂商账号"}</span>
        </LayerDialog.Title>
        <LayerDialog.Description>
          <span className="dialog-desc">
            {editing ? "更新账号名称、凭据或专属代理配置。" : "选择 DNS 云平台并填写访问凭据，凭据将使用 PIN 派生密钥加密保存。"}
          </span>
        </LayerDialog.Description>
        <LayerDialog.Body>
          {loading ? (
            <div className="flex items-center gap-2 py-8 text-sm text-kumo-subtle">
              <Loader size="sm" />
              正在读取账号详情...
            </div>
          ) : (
            <form id="account-form" className="form-stack" onSubmit={handleSave}>
              {error && <Banner variant="error" title="无法保存" description={error} />}
              <Input
                label="账号备注名称"
                value={form.name}
                onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
                placeholder="例如：个人 Cloudflare / 公司阿里云"
                required
                autoFocus
              />
              <Select
                label="DNS 云平台"
                value={form.provider}
                onValueChange={(v) => {
                  if (!v) return;
                  setForm((prev) => ({ ...prev, provider: v, cred: emptyCred() }));
                  setError("");
                }}
                items={providerItems}
                className="w-full"
                description={meta?.help || undefined}
              />

              {meta && (
                <div className="cred-box">
                  {meta.cred_kind === "token" && (
                    <SensitiveInput
                      label="API Token / Personal Access Token"
                      value={form.cred.token}
                      onValueChange={(v) => updateCred("token", v)}
                      placeholder="输入访问令牌"
                      required
                    />
                  )}
                  {meta.cred_kind === "aksk" && (
                    <>
                      <SensitiveInput
                        label={meta.ak_label || "API Key"}
                        value={form.cred.ak}
                        onValueChange={(v) => updateCred("ak", v)}
                        required
                      />
                      <SensitiveInput
                        label={meta.sk_label || "API Secret"}
                        value={form.cred.sk}
                        onValueChange={(v) => updateCred("sk", v)}
                        required
                      />
                      {meta.needs_region && (
                        <Input
                          label="服务地域 Region（可选）"
                          value={form.cred.region}
                          onChange={(e) => updateCred("region", e.target.value)}
                          placeholder="例如 cn-south-1 / cn-north-4 / cn-hangzhou"
                        />
                      )}
                    </>
                  )}
                  {meta.cred_kind === "dnspod" && (
                    <>
                      <Radio.Group
                        legend="认证方式"
                        orientation="horizontal"
                        value={form.cred.dpMode}
                        onValueChange={(v) => updateCred("dpMode", v)}
                      >
                        <Radio.Item label="DNSPod Token" value="token" />
                        <Radio.Item label="腾讯云 API 密钥" value="secret" />
                      </Radio.Group>
                      {form.cred.dpMode === "token" ? (
                        <>
                          <SensitiveInput
                            label="DNSPod Token ID"
                            value={form.cred.dpId}
                            onValueChange={(v) => updateCred("dpId", v)}
                            required
                          />
                          <SensitiveInput
                            label="DNSPod Token 密钥"
                            value={form.cred.dpToken}
                            onValueChange={(v) => updateCred("dpToken", v)}
                            required
                          />
                        </>
                      ) : (
                        <>
                          <SensitiveInput
                            label="SecretId"
                            value={form.cred.dpAk}
                            onValueChange={(v) => updateCred("dpAk", v)}
                            required
                          />
                          <SensitiveInput
                            label="SecretKey"
                            value={form.cred.dpSk}
                            onValueChange={(v) => updateCred("dpSk", v)}
                            required
                          />
                        </>
                      )}
                    </>
                  )}
                  {meta.cred_kind === "baota" && (
                    <>
                      <Input
                        label="Account ID"
                        value={form.cred.btAccountId}
                        onChange={(e) => updateCred("btAccountId", e.target.value)}
                        placeholder="acct_..."
                        required
                      />
                      <SensitiveInput
                        label="Access Key"
                        value={form.cred.ak}
                        onValueChange={(v) => updateCred("ak", v)}
                        placeholder="ak_..."
                        required
                      />
                      <SensitiveInput
                        label="Secret Key"
                        value={form.cred.sk}
                        onValueChange={(v) => updateCred("sk", v)}
                        placeholder="sk_..."
                        required
                      />
                    </>
                  )}
                  {meta.cred_kind === "porkbun" && (
                    <>
                      <SensitiveInput
                        label="Porkbun API Key"
                        value={form.cred.pbKey}
                        onValueChange={(v) => updateCred("pbKey", v)}
                        placeholder="pk1_..."
                        required
                      />
                      <SensitiveInput
                        label="Porkbun Secret API Key"
                        value={form.cred.pbSecret}
                        onValueChange={(v) => updateCred("pbSecret", v)}
                        placeholder="sk1_..."
                        required
                      />
                    </>
                  )}
                  {meta.cred_kind === "server" && (
                    <>
                      <Input
                        label="服务器 API 地址"
                        value={form.cred.srvUrl}
                        onChange={(e) => updateCred("srvUrl", e.target.value)}
                        placeholder="例如 http://192.168.1.100:8081"
                        required
                      />
                      <SensitiveInput
                        label="X-API-Key"
                        value={form.cred.srvKey}
                        onValueChange={(v) => updateCred("srvKey", v)}
                        required
                      />
                    </>
                  )}
                </div>
              )}

              <Input
                label="专属代理（可选）"
                value={form.proxy}
                onChange={(e) => setForm((prev) => ({ ...prev, proxy: e.target.value }))}
                placeholder="留空则继承全局代理设置"
              />

              <div>
                <Button type="button" variant="secondary" size="sm" loading={testing} onClick={handleTest}>
                  测试连通性
                </Button>
              </div>
            </form>
          )}
        </LayerDialog.Body>
        <LayerDialog.Actions dismissLabel="取消">
          <LayerDialog.Action form="account-form" type="submit" loading={saving} disabled={loading}>
            {editing ? "保存修改" : "保存账号"}
          </LayerDialog.Action>
        </LayerDialog.Actions>
      </LayerDialog.Content>
    </LayerDialog.Root>
  );
}
