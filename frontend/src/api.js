let sessionExpiredHandler = null;
const SESSION_EXPIRY_EXEMPT = new Set(["VerifyPin", "SetupPin", "Lock"]);

export function setSessionExpiredHandler(fn) {
  sessionExpiredHandler = typeof fn === "function" ? fn : null;
}

function notifySessionExpired(name) {
  if (SESSION_EXPIRY_EXEMPT.has(name)) return;
  if (typeof sessionExpiredHandler !== "function") return;
  try {
    sessionExpiredHandler();
  } catch (e) {
    // 会话失效回调不能掩盖原始请求错误
  }
}

async function responseError(res, name) {
  if (res.status === 401) notifySessionExpired(name);
  let payload = null;
  try {
    payload = await res.json();
  } catch (e) {
    // 非 JSON 错误响应使用状态码兜底
  }
  const message = payload && typeof payload.error === "string" && payload.error ? payload.error : `请求失败 (${res.status})`;
  return new Error(message);
}

async function httpCall(name, args) {
  const res = await fetch(`/api/rpc/${encodeURIComponent(name)}`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-AnyZone-Request": "1",
    },
    credentials: "same-origin",
    body: JSON.stringify({ args }),
  });
  if (!res.ok) throw await responseError(res, name);
  let payload = null;
  try {
    payload = await res.json();
  } catch (e) {
    throw new Error("服务端响应格式错误");
  }
  if (!payload || typeof payload !== "object") {
    throw new Error("服务端响应格式错误");
  }
  return payload.result;
}

function call(name, ...args) {
  return httpCall(name, args);
}

export function errText(err) {
  if (typeof err === "string") return err;
  if (err && err.message) return err.message;
  return String(err);
}

async function httpExportConfig() {
  const res = await fetch("/api/config/export", {
    method: "POST",
    headers: { "X-AnyZone-Request": "1" },
    credentials: "same-origin",
  });
  if (!res.ok) throw await responseError(res, "ExportConfig");
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const filename = "anyzone-backup.json";
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.style.display = "none";
  document.body.appendChild(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 0);
  return filename;
}

function httpImportConfig() {
  return new Promise((resolve, reject) => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = ".json,application/json";
    input.style.position = "fixed";
    input.style.left = "-9999px";
    input.style.top = "0";
    input.style.opacity = "0";
    input.style.pointerEvents = "none";

    let settled = false;

    const cleanup = () => {
      input.removeEventListener("change", onChange);
      input.removeEventListener("cancel", onCancel);
      input.remove();
    };

    const finish = (ok, value) => {
      if (settled) return;
      settled = true;
      cleanup();
      if (ok) resolve(value);
      else reject(value);
    };

    const upload = async (file) => {
      try {
        const form = new FormData();
        form.append("file", file);
        const res = await fetch("/api/config/import", {
          method: "POST",
          headers: { "X-AnyZone-Request": "1" },
          credentials: "same-origin",
          body: form,
        });
        if (!res.ok) throw await responseError(res, "ImportConfig");
        let payload = null;
        try {
          payload = await res.json();
        } catch (e) {
          // 服务端始终返回 JSON，解析失败按空文件名处理
        }
        const filename = payload && typeof payload.filename === "string" ? payload.filename : "";
        finish(true, filename);
      } catch (err) {
        finish(false, err);
      }
    };

    function onChange() {
      const file = input.files && input.files[0];
      if (!file) {
        finish(true, "");
        return;
      }
      upload(file);
    }

    function onCancel() {
      finish(true, "");
    }

    input.addEventListener("change", onChange);
    input.addEventListener("cancel", onCancel);
    document.body.appendChild(input);
    try {
      input.click();
    } catch (err) {
      finish(false, err);
    }
  });
}

export const api = {
  isPinConfigured: () => call("IsPinConfigured"),
  setupPin: (pin) => call("SetupPin", pin),
  verifyPin: (pin) => call("VerifyPin", pin),
  lock: () => call("Lock"),
  resetApp: () => call("ResetApp"),
  exportConfig: () => httpExportConfig(),
  importConfig: () => httpImportConfig(),
  getSettings: () => call("GetSettings"),
  saveSettings: (s) => call("SaveSettings", s),
  listAccounts: async () => (await call("ListAccounts")) || [],
  getAccountDetail: (id) => call("GetAccountDetail", id),
  addAccount: (name, provider, creds, proxy) => call("AddAccount", name, provider, creds, proxy),
  updateAccount: (id, name, provider, creds, proxy) => call("UpdateAccount", id, name, provider, creds, proxy),
  deleteAccount: (id) => call("DeleteAccount", id),
  testAccount: (provider, creds) => call("TestAccountConnection", provider, creds),
  testAccountByID: (id) => call("TestAccountByID", id),
  listZones: async (id) => (await call("ListZones", id)) || [],
  listAllZones: async () => (await call("ListAllZones")) || [],
  checkZonesNSBatch: async (items) => (await call("CheckZonesNSBatch", items)) || [],
  toggleHideZone: (accountId, zoneName, hide) => call("ToggleHideZone", accountId, zoneName, hide),
  restoreAllHiddenZones: () => call("RestoreAllHiddenZones"),
  listRecords: async (accountId, zoneId, zoneName) => (await call("ListRecords", accountId, zoneId, zoneName)) || [],
  createRecord: (accountId, zoneId, zoneName, record) => call("CreateRecord", accountId, zoneId, zoneName, record),
  updateRecord: (accountId, zoneId, zoneName, record) => call("UpdateRecord", accountId, zoneId, zoneName, record),
  deleteRecord: (accountId, zoneId, zoneName, recordId) => call("DeleteRecord", accountId, zoneId, zoneName, recordId),
  batchUpdateRecords: async (accountId, zoneId, zoneName, records) =>
    (await call("BatchUpdateRecords", accountId, zoneId, zoneName, records)) || [],
  batchDeleteRecords: async (accountId, zoneId, zoneName, recordIds) =>
    (await call("BatchDeleteRecords", accountId, zoneId, zoneName, recordIds)) || [],
  previewRecordMigration: (req) => call("PreviewRecordMigration", req),
  executeRecordMigration: (req) => call("ExecuteRecordMigration", req),
  getZoneLines: async (accountId, zoneId, zoneName) => (await call("GetZoneLines", accountId, zoneId, zoneName)) || [],
  getProviderMetas: async () => (await call("GetProviderMetas")) || [],
  getAppVersion: () => call("GetAppVersion"),
  changePin: (oldPin, newPin) => call("ChangePin", oldPin, newPin),
};
