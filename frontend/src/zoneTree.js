import { zoneKey } from "./utils.js";

/**
 * 按厂商 API 返回的原始结果构建账号-域名树。
 * 不做跨厂商去重：同一域名可以同时出现在多个云厂商账号下，
 * 每个条目独立保留并各自关联自己的权威 NS 检测结果。
 */
export function buildZoneTree(accounts, zones, nsCache) {
  const accountList = accounts || [];
  const accountsById = new Map();
  const groupsMap = new Map();
  for (const acc of accountList) {
    accountsById.set(acc.id, acc);
    groupsMap.set(acc.id, []);
  }

  const rows = [];
  const byDomain = {};

  for (const zone of zones || []) {
    const name = String(zone.name || "").trim();
    if (!name) continue;
    const accountId = zone.account_id;
    if (!groupsMap.has(accountId)) continue;

    const info = nsCache[zoneKey(zone)] || null;
    const status = info?.status || "pending";
    const detected = info?.detected_provider || "";
    const row = {
      domainKey: zoneKey(zone),
      zone,
      info,
      accountId,
      account: accountsById.get(accountId),
      provider: zone.provider,
      status,
      detectedProvider: detected,
    };
    rows.push(row);
    byDomain[row.domainKey] = row;
    groupsMap.get(accountId).push(row);
  }

  const groups = accountList.map((account) => ({ account, rows: groupsMap.get(account.id) || [] }));
  return { rows, byDomain, groups };
}
