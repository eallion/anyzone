const backend = () => window.go && window.go.main && window.go.main.App;

function call(name, ...args) {
  const app = backend();
  if (!app || typeof app[name] !== "function") {
    return Promise.reject(new Error("Wails 后端尚未就绪，请确认应用已通过 wails build 启动"));
  }
  return app[name](...args);
}

export function errText(err) {
  if (typeof err === "string") return err;
  if (err && err.message) return err.message;
  return String(err);
}

export async function waitForBackend() {
  for (let i = 0; i < 60; i++) {
    const app = backend();
    if (app && typeof app.GetSettings === "function") return app;
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error("未检测到 Wails 运行时，无法连接本地后端");
}

export const api = {
  isPinConfigured: () => call("IsPinConfigured"),
  setupPin: (pin) => call("SetupPin", pin),
  verifyPin: (pin) => call("VerifyPin", pin),
  lock: () => call("Lock"),
  resetApp: () => call("ResetApp"),
  exportConfig: () => call("ExportConfig"),
  importConfig: () => call("ImportConfig"),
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
