/* AnyZone frontend controller */
'use strict';

const $ = (id) => document.getElementById(id);
const esc = (v) => String(v ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const errText = (e) => (typeof e === 'string' ? e : (e && e.message) || String(e));

const App = () => window.go && window.go.main && window.go.main.App;
const api = {
  isPinConfigured: () => App().IsPinConfigured(),
  setupPin: (pin) => App().SetupPin(pin),
  verifyPin: (pin) => App().VerifyPin(pin),
  lock: () => App().Lock(),
  resetApp: () => App().ResetApp(),
  getSettings: () => App().GetSettings(),
  saveSettings: (s) => App().SaveSettings(s),
  listAccounts: async () => (await App().ListAccounts()) || [],
  getAccountDetail: (id) => App().GetAccountDetail(id),
  addAccount: (n, p, c, x) => App().AddAccount(n, p, c, x),
  updateAccount: (id, n, p, c, x) => App().UpdateAccount(id, n, p, c, x),
  deleteAccount: (id) => App().DeleteAccount(id),
  testAccount: (p, c) => App().TestAccountConnection(p, c),
  testAccountByID: (id) => App().TestAccountByID(id),
  listZones: async (id) => (await App().ListZones(id)) || [],
  listAllZones: async () => (await App().ListAllZones()) || [],
  checkZonesNSBatch: async (items) => (await App().CheckZonesNSBatch(items)) || [],
  toggleHideZone: (a, z, h) => App().ToggleHideZone(a, z, h),
  restoreAllHiddenZones: () => App().RestoreAllHiddenZones(),
  listRecords: async (a, z, n) => (await App().ListRecords(a, z, n)) || [],
  createRecord: (a, z, n, r) => App().CreateRecord(a, z, n, r),
  updateRecord: (a, z, n, r) => App().UpdateRecord(a, z, n, r),
  deleteRecord: (a, z, n, r) => App().DeleteRecord(a, z, n, r),
  getZoneLines: async (a, z, n) => (await App().GetZoneLines(a, z, n)) || [],
  getProviderMetas: async () => (await App().GetProviderMetas()) || [],
  getAppVersion: () => App().GetAppVersion(),
};

const ACCOUNT_SORTS = [
  ['default', '默认'], ['name-asc', 'A-Z'], ['name-desc', 'Z-A'], ['provider', '厂商'],
];
const ZONE_SORTS = [
  ['name-asc', 'A-Z'], ['name-desc', 'Z-A'], ['status', '状态'], ['provider', '厂商'], ['default', '默认'],
];
const TYPE_ORDER = ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS', 'SRV', 'CAA', 'HTTPS', 'SVCB', 'ALIAS', 'PTR', 'TLSA', 'SSHFP', 'SPF', 'LOC', 'NAPTR', 'DS'];

const S = {
  unlocked: false,
  pinMode: 'unlock',
  settings: {},
  metas: [],
  metaByKey: {},
  accounts: [],
  allMode: true,
  selectedAccount: null,
  accountSort: localStorage.getItem('anyzone_account_sort') || 'default',
  zones: [],
  displayZones: [],
  selectedZone: null,
  zoneFilter: 'all',
  zoneSort: localStorage.getItem('anyzone_zone_sort') || 'name-asc',
  expandZones: false,
  nsCache: {},
  nsRunning: false,
  records: [],
  filteredRecords: [],
  lines: [],
  typeFilter: '',
  query: '',
  zonesReq: 0,
  recordsReq: 0,
  ctxAccount: null,
  lastActivity: Date.now(),
};

function toast(message, type = 'info') {
  const box = $('toast-container');
  const el = document.createElement('div');
  el.className = `toast ${type}`;
  el.textContent = message;
  box.appendChild(el);
  setTimeout(() => el.remove(), type === 'error' ? 6000 : 3200);
}

async function withBusy(btn, fn) {
  if (btn) {
    btn.disabled = true;
    btn.classList.add('is-busy');
  }
  try {
    return await fn();
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.classList.remove('is-busy');
    }
  }
}

function confirmDialog(title, message, okText = '确认', danger = true) {
  return new Promise((resolve) => {
    const dlg = $('dlg-confirm');
    $('confirm-title').textContent = title;
    $('confirm-message').textContent = message;
    const ok = $('confirm-ok');
    const cancel = $('confirm-cancel');
    ok.textContent = okText;
    ok.className = `btn ${danger ? 'btn-danger' : 'btn-primary'}`;
    const done = (v) => {
      ok.onclick = cancel.onclick = null;
      dlg.onclose = null;
      if (dlg.open) dlg.close();
      resolve(v);
    };
    ok.onclick = () => done(true);
    cancel.onclick = () => done(false);
    dlg.onclose = () => done(false);
    dlg.showModal();
  });
}

function openDialog(id) {
  const d = $(id);
  if (!d.open) d.showModal();
}

/* ---------------- theme / proxy ---------------- */

function applyTheme(theme) {
  const t = theme || 'auto';
  const dark = t === 'dark' || (t === 'auto' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  document.documentElement.style.colorScheme = dark ? 'dark' : 'light';
  try {
    localStorage.setItem('anyzone_theme', t);
  } catch (e) {}
}

function updateProxyBadge() {
  const on = S.settings.proxy_enabled && S.settings.proxy_url;
  const el = $('proxy-indicator');
  el.classList.toggle('active', !!on);
  $('proxy-indicator-text').textContent = on
    ? `代理中 (${S.settings.proxy_routing === 'all' ? '全局' : '智能'})`
    : '直连模式';
}

/* ---------------- PIN / lock ---------------- */

async function initSecurity() {
  const configured = await api.isPinConfigured();
  S.pinMode = configured ? 'unlock' : 'setup';
  $('pin-title').textContent = configured ? '安全验证' : '初始化安全 PIN 码';
  $('pin-subtitle').textContent = configured ? '请输入安全 PIN 码解锁' : '请设置 4~16 位安全 PIN 码';
  $('btn-submit-pin').textContent = configured ? '解锁' : '确认并初始化';
  $('pin-reset-row').hidden = !configured;
  $('pin-error').textContent = '';
  $('pin-input').value = '';
  $('pin-overlay').classList.add('active');
  setTimeout(() => $('pin-input').focus(), 60);
}

async function handlePinSubmit(e) {
  e.preventDefault();
  const pin = $('pin-input').value.trim();
  if (pin.length < 4) {
    $('pin-error').textContent = 'PIN 码长度至少为 4 位';
    return;
  }
  const btn = $('btn-submit-pin');
  $('pin-error').textContent = '';
  await withBusy(btn, async () => {
    try {
      if (S.pinMode === 'setup') await api.setupPin(pin);
      else await api.verifyPin(pin);
      S.unlocked = true;
      S.lastActivity = Date.now();
      $('pin-overlay').classList.remove('active');
      await loadApp();
    } catch (err) {
      $('pin-error').textContent = errText(err);
      $('pin-input').value = '';
      $('pin-input').focus();
    }
  });
}

async function lockApp(silent = false) {
  try {
    await api.lock();
  } catch (e) {}
  S.unlocked = false;
  S.accounts = [];
  S.allMode = true;
  S.selectedAccount = null;
  S.zones = [];
  S.displayZones = [];
  S.selectedZone = null;
  S.records = [];
  S.filteredRecords = [];
  S.lines = [];
  S.nsCache = {};
  S.typeFilter = '';
  S.query = '';
  document.querySelectorAll('dialog[open]').forEach((d) => d.close());
  $('account-form').reset();
  $('acc-cred-fields').innerHTML = '';
  $('record-form').reset();
  renderAccounts();
  renderZones();
  clearZoneView();
  S.pinMode = 'unlock';
  $('pin-title').textContent = '安全验证';
  $('pin-subtitle').textContent = '请输入安全 PIN 码解锁';
  $('btn-submit-pin').textContent = '解锁';
  $('pin-reset-row').hidden = false;
  $('pin-overlay').classList.add('active');
  $('pin-input').value = '';
  $('pin-error').textContent = '';
  setTimeout(() => $('pin-input').focus(), 60);
  if (!silent) toast('已锁定', 'info');
}

/* ---------------- accounts ---------------- */

function sortedAccounts() {
  const list = [...S.accounts];
  if (S.accountSort === 'name-asc') list.sort((a, b) => (a.name || '').localeCompare(b.name || '', 'zh-CN', { numeric: true }));
  if (S.accountSort === 'name-desc') list.sort((a, b) => (b.name || '').localeCompare(a.name || '', 'zh-CN', { numeric: true }));
  if (S.accountSort === 'provider') {
    list.sort((a, b) => {
      const p1 = (S.metaByKey[a.provider]?.name || a.provider || '');
      const p2 = (S.metaByKey[b.provider]?.name || b.provider || '');
      return p1.localeCompare(p2, 'zh-CN') || (a.name || '').localeCompare(b.name || '', 'zh-CN', { numeric: true });
    });
  }
  return list;
}

function renderAccounts() {
  const box = $('accounts-list');
  const sortLabel = (ACCOUNT_SORTS.find((x) => x[0] === S.accountSort) || ACCOUNT_SORTS[0])[1];
  $('sort-acc-text').textContent = sortLabel;
  if (!S.accounts.length) {
    box.innerHTML = '<div class="empty-hint">暂无账号，点击右上角“+ 新增”</div>';
    return;
  }
  let html = `<div class="nav-item all ${S.allMode ? 'active' : ''}" data-all="1">
    <div class="nav-left"><span class="provider-tag all">ALL</span><span class="item-name">全部云厂商</span></div>
    <span class="counter">${S.accounts.length}</span></div>`;
  for (const acc of sortedAccounts()) {
    const meta = S.metaByKey[acc.provider] || {};
    const active = !S.allMode && S.selectedAccount && S.selectedAccount.id === acc.id;
    html += `<div class="nav-item ${active ? 'active' : ''}" data-acc="${esc(acc.id)}">
      <div class="nav-left"><span class="provider-tag">${esc(meta.short || (acc.provider || '').slice(0, 4))}</span>
      <span class="item-name" title="${esc(acc.name)}">${esc(acc.name)}</span></div>
      <div class="nav-actions"><button type="button" data-act="more" title="更多操作" aria-label="更多操作">···</button>
      <button type="button" class="del" data-act="delete" title="删除账号" aria-label="删除账号">&times;</button></div></div>`;
  }
  box.innerHTML = html;
}

async function loadAccounts() {
  S.accounts = await api.listAccounts();
  if (!S.accounts.length) {
    S.allMode = true;
    S.selectedAccount = null;
    renderAccounts();
    S.zones = [];
    renderZones();
    clearZoneView();
    return;
  }
  if (!S.allMode && S.selectedAccount) {
    const found = S.accounts.find((a) => a.id === S.selectedAccount.id);
    if (found) {
      S.selectedAccount = found;
      renderAccounts();
      await loadZones(found.id);
      return;
    }
  }
  if (S.settings.aggregate_all_default !== false) await selectAllAccounts();
  else await selectAccount(S.accounts[0]);
}

async function selectAllAccounts() {
  S.allMode = true;
  S.selectedAccount = null;
  renderAccounts();
  await loadZones(null);
}

async function selectAccount(acc) {
  S.allMode = false;
  S.selectedAccount = acc;
  renderAccounts();
  await loadZones(acc.id);
}

async function deleteAccount(acc) {
  const ok = await confirmDialog('删除账号', `确定要移除账号 “${acc.name}” 吗？此操作不会影响云端数据。`, '删除');
  if (!ok) return;
  try {
    await api.deleteAccount(acc.id);
    toast('账号已移除', 'success');
    await loadAccounts();
  } catch (err) {
    toast(`移除失败：${errText(err)}`, 'error');
  }
}

function showAccountMenu(x, y, acc) {
  S.ctxAccount = acc;
  const menu = $('account-menu');
  menu.hidden = false;
  const w = 180;
  const h = 150;
  menu.style.left = `${Math.min(window.innerWidth - w - 8, Math.max(8, x))}px`;
  menu.style.top = `${Math.min(window.innerHeight - h - 8, Math.max(8, y))}px`;
}

function hideAccountMenu() {
  $('account-menu').hidden = true;
}

/* ---------------- zone NS / filters ---------------- */

const zoneKey = (z) => `${z.account_id || ''}:${z.name || ''}`;

function nsInfo(z) {
  return S.nsCache[zoneKey(z)];
}

function zoneBadgeHtml(z) {
  const isEdge = z.provider === 'aliyun_esa' || z.provider === 'tencent_edgeone';
  const access = String(z.access_type || '').toUpperCase();
  let html = '';
  if (isEdge) html += `<span class="badge">${access === 'CNAME' ? 'CNAME' : 'NS'}</span>`;
  if (isEdge && access === 'CNAME') {
    html += '<span class="badge ok" title="CNAME 接入">正常</span>';
    return html;
  }
  const info = nsInfo(z);
  if (!info) {
    html += '<span class="badge querying">检测中</span>';
  } else if (info.status === 'matched') {
    html += '<span class="badge ok" title="权威 NS 与当前厂商匹配">正常</span>';
  } else if (info.status === 'mismatched') {
    const ns = (info.actual_ns || []).slice(0, 2).join(', ');
    let target = '';
    if (info.detected_provider && info.detected_provider !== 'other') {
      target = S.metaByKey[info.detected_provider]?.name || info.detected_provider;
    } else if (info.actual_ns && info.actual_ns.length) {
      const parts = String(info.actual_ns[0]).toLowerCase().replace(/\.$/, '').split('.');
      target = parts.length >= 2 ? parts.slice(-2).join('.') : parts[0];
    }
    html += `<span class="badge warn" title="${esc(`实际权威 NS: ${ns || '-'}`)}">未生效${target ? ` (${esc(target)})` : ''}</span>`;
  } else if (info.status === 'query_failed') {
    html += `<span class="badge err" title="${esc(info.error_message || '')}">检测失败</span>`;
  } else {
    html += '<span class="badge">未知</span>';
  }
  return html;
}

function getDisplayZones() {
  const filter = S.zoneFilter;
  const autoHide = !!S.settings.auto_hide_mismatched_ns;
  const filtered = S.zones.filter((z) => {
    const info = nsInfo(z);
    const mismatched = info && info.status === 'mismatched';
    if (filter === 'hidden') return z.is_hidden === true;
    if (filter === 'mismatch') return !z.is_hidden && mismatched;
    if (z.is_hidden) return false;
    if (filter === 'active') return info ? info.status === 'matched' || info.status === 'query_failed' : true;
    if (autoHide && mismatched) return false;
    return true;
  });
  const byName = (a, b) => (a.name || '').localeCompare(b.name || '', undefined, { numeric: true });
  if (S.zoneSort === 'name-desc') filtered.sort((a, b) => byName(b, a));
  else if (S.zoneSort === 'status') {
    const score = (z) => {
      const i = nsInfo(z);
      return !i ? 1 : i.status === 'matched' ? 0 : i.status === 'mismatched' ? 2 : 1;
    };
    filtered.sort((a, b) => score(a) - score(b) || byName(a, b));
  } else if (S.zoneSort === 'provider') {
    filtered.sort((a, b) => ((a.provider || '') + (a.account_name || '')).localeCompare((b.provider || '') + (b.account_name || '')) || byName(a, b));
  } else if (S.zoneSort === 'name-asc') {
    filtered.sort(byName);
  }
  const limit = parseInt(S.settings.zone_page_size ?? 20, 10);
  const useLimit = limit > 0 && !S.expandZones;
  return { all: filtered, shown: useLimit ? filtered.slice(0, limit) : filtered, limit: useLimit ? limit : 0 };
}

function renderZones() {
  const box = $('zones-list');
  $('sort-zone-text').textContent = (ZONE_SORTS.find((x) => x[0] === S.zoneSort) || ZONE_SORTS[0])[1];
  const hiddenCount = S.zones.filter((z) => z.is_hidden).length;
  const hc = $('hidden-count');
  hc.hidden = hiddenCount === 0;
  hc.textContent = hiddenCount;

  const { all, shown, limit } = getDisplayZones();
  S.displayZones = shown;
  if (!shown.length) {
    let msg = '该账号下暂无域名';
    let action = '';
    if (S.zoneFilter === 'hidden') msg = '暂无已隐藏的域名';
    else if (S.zoneFilter === 'mismatch') msg = '暂无未生效的域名';
    else if (S.zoneFilter === 'active') msg = '暂无正常生效的域名';
    else if (S.zones.length) {
      msg = `共有 ${S.zones.length} 个域名被隐藏或过滤`;
      action = '<br><button class="btn btn-secondary btn-sm" type="button" data-goto-filter="hidden">查看已隐藏</button>';
    }
    box.innerHTML = `<div class="empty-hint">${esc(msg)}${action}</div>`;
    return;
  }
  let html = '';
  shown.forEach((z, idx) => {
    const active = S.selectedZone && S.selectedZone.id === z.id && S.selectedZone.account_id === z.account_id;
    const hidden = z.is_hidden === true;
    html += `<div class="zone-item ${active ? 'active' : ''}" data-idx="${idx}">
      <div class="zone-row"><span class="zone-name" title="${esc(z.name)}">${esc(z.name)}</span>
        <button class="zone-action" type="button" data-hide="${hidden ? '0' : '1'}" title="${hidden ? '恢复显示' : '隐藏此域名'}">${hidden ? '恢复' : '隐藏'}</button></div>
      <div class="zone-meta">${zoneBadgeHtml(z)}
        ${S.allMode && z.account_name ? `<span class="zone-acc" title="${esc(z.account_name)}">${esc(z.account_name)}</span>` : ''}
      </div></div>`;
  });
  if (limit && all.length > shown.length) {
    html += `<button class="load-more" type="button" data-more="1">加载更多 (${shown.length} / ${all.length})</button>`;
  }
  box.innerHTML = html;
}

function currentZoneVisible() {
  if (!S.selectedZone) return null;
  return S.displayZones.find((z) => z.id === S.selectedZone.id && z.account_id === S.selectedZone.account_id) || null;
}

function ensureSelection() {
  const visible = currentZoneVisible();
  if (visible) {
    S.selectedZone = visible;
    updateZoneHeader(visible);
    return;
  }
  if (S.displayZones.length) {
    chooseZone(S.displayZones[0]);
  } else {
    clearZoneView();
  }
}

function updateZoneHeader(zone) {
  const title = $('current-zone-title');
  const pill = $('current-zone-provider');
  if (!zone) {
    title.textContent = '未选择域名';
    pill.textContent = '';
    $('btn-add-record').disabled = true;
    return;
  }
  title.textContent = zone.name;
  const meta = S.metaByKey[zone.provider];
  pill.textContent = S.allMode && zone.account_name
    ? `${meta?.name || zone.provider} · ${zone.account_name}`
    : (meta?.name || zone.provider || '');
  $('btn-add-record').disabled = false;
}

function clearZoneView() {
  S.selectedZone = null;
  S.records = [];
  S.filteredRecords = [];
  S.lines = [];
  S.zonesReq += 0;
  S.recordsReq++;
  updateZoneHeader(null);
  $('records-count').textContent = '0 条记录';
  $('records-body').innerHTML = '<tr><td colspan="8" class="empty-row">请从左侧选择域名以查看解析记录</td></tr>';
}

async function chooseZone(zone) {
  if (!zone) {
    clearZoneView();
    return;
  }
  const same = S.selectedZone && S.selectedZone.id === zone.id && S.selectedZone.account_id === zone.account_id;
  S.selectedZone = zone;
  updateZoneHeader(zone);
  renderZones();
  if (!same) await loadRecords(zone);
}

async function loadZones(accountId) {
  const req = ++S.zonesReq;
  S.expandZones = false;
  $('zones-list').innerHTML = `<div class="empty-hint">${accountId === null ? '正在聚合所有云厂商域名...' : '正在同步域名列表...'}</div>`;
  try {
    const zones = accountId === null ? await api.listAllZones() : await api.listZones(accountId);
    if (req !== S.zonesReq) return;
    S.zones = Array.isArray(zones) ? zones : [];
    for (const z of S.zones) {
      const k = zoneKey(z);
      if (z.ns_status && !S.nsCache[k]) {
        S.nsCache[k] = {
          account_id: z.account_id,
          domain: z.name,
          status: z.ns_status,
          actual_ns: z.actual_ns || [],
          detected_provider: z.detected_provider || z.provider,
        };
      }
    }
    renderZones();
    ensureSelection();
    triggerBatchNSCheck(req);
  } catch (err) {
    if (req !== S.zonesReq) return;
    S.zones = [];
    S.displayZones = [];
    $('zones-list').innerHTML = `<div class="empty-hint" style="color:var(--danger)">同步失败：${esc(errText(err))}</div>`;
    clearZoneView();
    toast(`获取域名列表失败：${errText(err)}`, 'error');
  }
}

async function triggerBatchNSCheck(req = S.zonesReq) {
  if (S.nsRunning) return;
  const toCheck = [];
  const seen = new Set();
  for (const z of S.zones) {
    const k = zoneKey(z);
    if (S.nsCache[k] || seen.has(k)) continue;
    if ((z.provider === 'aliyun_esa' || z.provider === 'tencent_edgeone') && String(z.access_type).toUpperCase() === 'CNAME') continue;
    seen.add(k);
    toCheck.push({ account_id: z.account_id, domain: z.name, provider: z.provider });
  }
  if (!toCheck.length) return;
  S.nsRunning = true;
  try {
    const results = await api.checkZonesNSBatch(toCheck);
    if (req !== S.zonesReq) return;
    for (const res of results) {
      if (res && res.domain) S.nsCache[`${res.account_id || ''}:${res.domain}`] = res;
    }
    renderZones();
    ensureSelection();
  } catch (err) {
    toast(`NS 检测失败：${errText(err)}`, 'error');
  } finally {
    S.nsRunning = false;
  }
}

async function toggleHide(zone, hide) {
  try {
    await api.toggleHideZone(zone.account_id, zone.name, hide);
    const target = S.zones.find((z) => z.id === zone.id && z.account_id === zone.account_id);
    if (target) target.is_hidden = hide;
    toast(hide ? `已隐藏域名 ${zone.name}` : `已恢复显示域名 ${zone.name}`, 'info');
    renderZones();
    ensureSelection();
  } catch (err) {
    toast(`操作失败：${errText(err)}`, 'error');
  }
}

/* ---------------- records ---------------- */

function providerTypes(provider) {
  return S.metaByKey[provider]?.record_types || [];
}

function currentFilteredRecords() {
  const q = S.query.trim().toLowerCase();
  const t = S.typeFilter;
  return S.records.filter((r) => {
    if (t && String(r.type).toUpperCase() !== t) return false;
    if (!q) return true;
    return [r.name, r.content, r.type, r.line, r.line_name, r.comment]
      .some((v) => v && String(v).toLowerCase().includes(q));
  });
}

function updateTypeFilterOptions() {
  const sel = $('record-type-filter');
  const zone = S.selectedZone;
  const actual = S.records.map((r) => String(r.type || '').toUpperCase()).filter(Boolean);
  const set = new Set([...providerTypes(zone?.provider), ...actual]);
  const types = [...set].sort((a, b) => {
    const ia = TYPE_ORDER.indexOf(a);
    const ib = TYPE_ORDER.indexOf(b);
    return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib) || a.localeCompare(b);
  });
  if (S.typeFilter && !set.has(S.typeFilter)) S.typeFilter = '';
  sel.innerHTML = '<option value="">全部类型</option>' + types.map((t) => `<option value="${esc(t)}">${esc(t)}</option>`).join('');
  sel.value = S.typeFilter;
}

function renderRecords() {
  const body = $('records-body');
  const list = currentFilteredRecords();
  S.filteredRecords = list;
  $('records-count').textContent = S.records.length === list.length
    ? `${S.records.length} 条记录`
    : `${list.length} / ${S.records.length} 条记录`;
  if (!list.length) {
    body.innerHTML = `<tr><td colspan="8" class="empty-row">${S.records.length ? '没有符合筛选条件的解析记录' : '暂无解析记录'}</td></tr>`;
    return;
  }
  body.innerHTML = list.map((r, i) => {
    const proxied = r.proxied === true ? '<span class="proxy-on">已开启</span>'
      : r.proxied === false ? '<span class="proxy-off">仅 DNS</span>' : '<span class="proxy-off">-</span>';
    const ttl = r.ttl === 1 ? '自动' : `${r.ttl}s`;
    const lineName = r.line_name || r.line || '-';
    const type = String(r.type || '');
    return `<tr>
      <td><span class="type-badge ${esc(type.toLowerCase())}">${esc(type)}</span></td>
      <td><span class="cell-ellipsis mono" title="${esc(r.name)}">${esc(r.name)}</span></td>
      <td><div class="value-cell"><input class="value-input" readonly value="${esc(r.content)}" title="点击全选，Ctrl+C 复制" data-val-idx="${i}" aria-label="${esc(type)} 记录值"><button class="copy-btn" type="button" data-copy-idx="${i}" title="复制记录值" aria-label="复制记录值">复制</button></div></td>
      <td><span class="line-badge" title="${esc(lineName)}">${esc(lineName)}</span></td>
      <td class="mono">${esc(ttl)}</td>
      <td>${proxied}</td>
      <td><span class="cell-ellipsis" title="${esc(r.comment || '')}">${esc(r.comment || '-')}</span></td>
      <td><div class="row-actions"><button class="row-btn" type="button" data-edit-idx="${i}">编辑</button><button class="row-btn danger" type="button" data-del-idx="${i}">删除</button></div></td>
    </tr>`;
  }).join('');
}

async function loadRecords(zone) {
  const accountID = zone.account_id;
  const req = ++S.recordsReq;
  S.records = [];
  $('records-body').innerHTML = '<tr><td colspan="8" class="empty-row">正在加载解析记录...</td></tr>';
  updateZoneHeader(zone);
  try {
    const [records, lines] = await Promise.all([
      api.listRecords(accountID, zone.id, zone.name),
      api.getZoneLines(accountID, zone.id, zone.name).catch(() => []),
    ]);
    if (req !== S.recordsReq || !S.selectedZone || zoneKey(S.selectedZone) !== zoneKey(zone)) return;
    S.records = Array.isArray(records) ? records : [];
    S.lines = Array.isArray(lines) ? lines : [];
    S.typeFilter = '';
    updateTypeFilterOptions();
    renderRecords();
  } catch (err) {
    if (req !== S.recordsReq) return;
    S.records = [];
    S.filteredRecords = [];
    $('records-body').innerHTML = `<tr><td colspan="8" class="empty-row" style="color:var(--danger)">加载失败：${esc(errText(err))}</td></tr>`;
    toast(`获取解析记录失败：${errText(err)}`, 'error');
  }
}

function activeAccountID() {
  return S.selectedZone?.account_id || S.selectedAccount?.id || '';
}

/* ---------------- record modal ---------------- */

function fillTypeOptions(selected) {
  const sel = $('rec-type');
  const types = new Set(providerTypes(S.selectedZone?.provider));
  const extra = new Set(S.records.map((r) => String(r.type || '').toUpperCase()));
  if (selected) extra.add(selected.toUpperCase());
  for (const t of extra) if (t) types.add(t);
  const ordered = [...types].sort((a, b) => {
    const ia = TYPE_ORDER.indexOf(a);
    const ib = TYPE_ORDER.indexOf(b);
    return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib) || a.localeCompare(b);
  });
  sel.innerHTML = ordered.map((t) => `<option value="${esc(t)}">${esc(t)}</option>`).join('');
  if (selected && !types.has(selected)) sel.insertAdjacentHTML('beforeend', `<option value="${esc(selected)}">${esc(selected)}</option>`);
  sel.value = selected || (types.has('A') ? 'A' : ordered[0] || 'A');
}

function fillLineOptions(selected) {
  const field = $('field-rec-line');
  const sel = $('rec-line');
  const lines = S.lines || [];
  if (!lines.length && !selected) {
    field.hidden = true;
    return;
  }
  field.hidden = false;
  const options = [...lines];
  if (selected && !options.some((l) => l.id === selected || l.name === selected)) {
    options.push({ id: selected, name: selected });
  }
  sel.innerHTML = options.map((l) => `<option value="${esc(l.id)}">${esc(l.name || l.id)}</option>`).join('') || '<option value="default">默认</option>';
  const match = options.find((l) => l.id === selected || l.name === selected);
  if (match) sel.value = match.id;
}

function updateRecordFields() {
  const type = $('rec-type').value;
  const meta = S.metaByKey[S.selectedZone?.provider] || {};
  $('field-rec-priority').hidden = !(type === 'MX' || type === 'SRV');
  $('field-rec-proxied').hidden = !(meta.supports_proxied && ['A', 'AAAA', 'CNAME'].includes(type));
}

function openRecordModal(rec) {
  if (!S.selectedZone) {
    toast('请先选择一个域名', 'error');
    return;
  }
  $('record-form').reset();
  $('record-dialog-title').textContent = rec ? '编辑解析记录' : '新增解析记录';
  $('rec-id').value = rec ? rec.id : '';
  fillTypeOptions(rec ? rec.type : 'A');
  fillLineOptions(rec ? (rec.line || rec.line_name || '') : '');
  $('rec-name').value = rec ? rec.name : '';
  $('rec-content').value = rec ? rec.content : '';
  $('rec-ttl').value = rec ? rec.ttl : 600;
  $('rec-priority').value = rec && rec.priority ? rec.priority : 10;
  $('rec-proxied').checked = !!(rec && rec.proxied);
  $('rec-comment').value = rec ? (rec.comment || '') : '';
  updateRecordFields();
  openDialog('dlg-record');
  setTimeout(() => $('rec-name').focus(), 40);
}

async function saveRecord(e) {
  e.preventDefault();
  if (!S.selectedZone) return;
  const id = $('rec-id').value.trim();
  const type = $('rec-type').value;
  const name = $('rec-name').value.trim();
  const content = $('rec-content').value.trim();
  const ttl = parseInt($('rec-ttl').value, 10);
  const priority = parseInt($('rec-priority').value, 10) || 0;
  const comment = $('rec-comment').value.trim();
  const line = $('field-rec-line').hidden ? '' : $('rec-line').value;
  if (!name || !content) {
    toast('主机记录和记录值不能为空', 'error');
    return;
  }
  if (!Number.isFinite(ttl) || ttl < 1) {
    toast('TTL 必须为大于 0 的整数', 'error');
    return;
  }
  const payload = { id, type, name, content, ttl, priority: (type === 'MX' || type === 'SRV') ? Math.max(0, priority) : 0, comment, line };
  if (!$('field-rec-proxied').hidden) payload.proxied = $('rec-proxied').checked;
  const account = activeAccountID();
  const zone = S.selectedZone;
  const btn = $('btn-save-record');
  await withBusy(btn, async () => {
    try {
      if (id) await api.updateRecord(account, zone.id, zone.name, payload);
      else await api.createRecord(account, zone.id, zone.name, payload);
      $('dlg-record').close();
      toast(id ? '记录修改成功' : '记录新增成功', 'success');
      await loadRecords(zone);
    } catch (err) {
      toast(`保存记录失败：${errText(err)}`, 'error');
    }
  });
}

async function deleteRecord(rec) {
  const ok = await confirmDialog('删除解析记录', `确定要删除记录 “${rec.name} → ${rec.content}” 吗？`, '删除');
  if (!ok || !S.selectedZone) return;
  const zone = S.selectedZone;
  try {
    await api.deleteRecord(activeAccountID(), zone.id, zone.name, rec.id);
    toast('解析记录已删除', 'success');
    await loadRecords(zone);
  } catch (err) {
    toast(`删除失败：${errText(err)}`, 'error');
  }
}

/* ---------------- account modal ---------------- */

function providerSelectHtml() {
  const groups = [['domestic', '国内公有云与边缘加速'], ['global', '国际云与专业 DNS'], ['private', '私有与自建 DNS']];
  return groups.map(([g, label]) => {
    const items = S.metas.filter((m) => m.group === g);
    if (!items.length) return '';
    return `<optgroup label="${esc(label)}">${items.map((m) => `<option value="${esc(m.key)}">${esc(m.name)}</option>`).join('')}</optgroup>`;
  }).join('');
}

function credInput(id, label, value, placeholder = '') {
  return `<div class="field"><label for="${id}">${esc(label)}</label>
    <div class="value-cell"><input id="${id}" type="password" value="${esc(value || '')}" placeholder="${esc(placeholder)}" autocomplete="off">
    <button class="copy-btn eye-btn" type="button" data-eye="${id}" title="显示/隐藏" aria-label="显示或隐藏">显示</button></div></div>`;
}

function renderCredFields(meta, creds = {}) {
  const box = $('acc-cred-fields');
  $('acc-help').textContent = meta.help || '';
  const kind = meta.cred_kind;
  if (kind === 'token') {
    box.innerHTML = credInput('cred-token', 'API Token / Personal Access Token', creds.api_token || creds.token || '', '输入访问令牌');
  } else if (kind === 'aksk') {
    box.innerHTML = credInput('cred-ak', meta.ak_label || 'API Key', creds.access_key_id || creds.api_key || '')
      + credInput('cred-sk', meta.sk_label || 'API Secret', creds.access_key_secret || creds.api_secret || '')
      + (meta.needs_region ? `<div class="field"><label for="cred-region">服务地域 Region（可选）</label><input id="cred-region" type="text" value="${esc(creds.region || '')}" placeholder="例如 cn-hangzhou"></div>` : '');
  } else if (kind === 'dnspod') {
    const secretMode = !!(creds.access_key_id || creds.api_key);
    box.innerHTML = `<div class="radio-row">
        <label><input type="radio" name="dp-mode" value="token" ${secretMode ? '' : 'checked'}><span>DNSPod Token</span></label>
        <label><input type="radio" name="dp-mode" value="secret" ${secretMode ? 'checked' : ''}><span>腾讯云 API 密钥</span></label>
      </div>
      <div id="dp-token-fields" ${secretMode ? 'hidden' : ''}>
        ${credInput('cred-dp-id', 'DNSPod Token ID', creds.token_id || '')}
        ${credInput('cred-dp-token', 'DNSPod Token', creds.token || '')}
      </div>
      <div id="dp-secret-fields" ${secretMode ? '' : 'hidden'}>
        ${credInput('cred-dp-ak', 'SecretId', creds.access_key_id || creds.api_key || '')}
        ${credInput('cred-dp-sk', 'SecretKey', creds.access_key_secret || creds.api_secret || '')}
      </div>`;
  } else if (kind === 'porkbun') {
    box.innerHTML = credInput('cred-pb-key', 'Porkbun API Key', creds.api_key || creds.access_key_id || '', 'pk1_...')
      + credInput('cred-pb-secret', 'Porkbun Secret API Key', creds.secret_api_key || creds.api_secret || '', 'sk1_...');
  } else {
    box.innerHTML = `<div class="field"><label for="cred-srv-url">服务器 API 地址</label>
        <input id="cred-srv-url" type="text" value="${esc(creds.server_url || '')}" placeholder="例如 http://192.168.1.100:8081"></div>`
      + credInput('cred-srv-key', 'X-API-Key', creds.api_token || creds.api_key || '');
  }
}

function readCredValue(id) {
  const el = $(id);
  return el ? el.value.trim() : '';
}

function collectCreds(meta) {
  const kind = meta.cred_kind;
  if (kind === 'token') {
    const token = readCredValue('cred-token');
    if (!token) throw new Error('请输入 API Token');
    return JSON.stringify({ api_token: token });
  }
  if (kind === 'aksk') {
    const ak = readCredValue('cred-ak');
    const sk = readCredValue('cred-sk');
    if (!ak || !sk) throw new Error('请输入 Key 与 Secret');
    const obj = { access_key_id: ak, access_key_secret: sk };
    const region = readCredValue('cred-region');
    if (region) obj.region = region;
    return JSON.stringify(obj);
  }
  if (kind === 'dnspod') {
    const mode = document.querySelector('input[name="dp-mode"]:checked')?.value || 'token';
    if (mode === 'secret') {
      const ak = readCredValue('cred-dp-ak');
      const sk = readCredValue('cred-dp-sk');
      if (!ak || !sk) throw new Error('请输入 SecretId 和 SecretKey');
      return JSON.stringify({ access_key_id: ak, access_key_secret: sk });
    }
    const id = readCredValue('cred-dp-id');
    const token = readCredValue('cred-dp-token');
    if (!id || !token) throw new Error('请输入 DNSPod Token ID 和 Token');
    return JSON.stringify({ token_id: id, token });
  }
  if (kind === 'porkbun') {
    const key = readCredValue('cred-pb-key');
    const secret = readCredValue('cred-pb-secret');
    if (!key || !secret) throw new Error('请输入 Porkbun API Key 和 Secret API Key');
    return JSON.stringify({ api_key: key, secret_api_key: secret });
  }
  const url = readCredValue('cred-srv-url');
  const token = readCredValue('cred-srv-key');
  if (!url || !token) throw new Error('请输入服务器地址和 API Key');
  return JSON.stringify({ server_url: url, api_token: token });
}

function onProviderChange() {
  const key = $('acc-provider').value;
  const meta = S.metaByKey[key];
  if (!meta) return;
  renderCredFields(meta, {});
}

function openAccountModal(acc = null) {
  $('account-form').reset();
  $('acc-edit-id').value = '';
  $('account-dialog-title').textContent = acc ? `修改账号配置 - ${acc.name}` : '添加云厂商账号';
  $('btn-save-account').textContent = acc ? '保存修改' : '保存账号';
  if (acc) {
    api.getAccountDetail(acc.id).then((detail) => {
      const meta = S.metaByKey[detail.provider] || S.metas[0];
      $('acc-edit-id').value = detail.id;
      $('acc-name').value = detail.name || '';
      $('acc-provider').value = detail.provider;
      $('acc-proxy').value = detail.custom_proxy || '';
      renderCredFields(meta, detail.credentials || {});
      openDialog('dlg-account');
    }).catch((err) => toast(`读取账号详情失败：${errText(err)}`, 'error'));
    return;
  }
  $('acc-name').value = '';
  $('acc-proxy').value = '';
  $('acc-provider').value = S.metas.some((m) => m.key === 'cloudflare') ? 'cloudflare' : (S.metas[0]?.key || '');
  renderCredFields(S.metaByKey[$('acc-provider').value] || {}, {});
  openDialog('dlg-account');
}

async function testAccountForm() {
  const meta = S.metaByKey[$('acc-provider').value];
  if (!meta) return;
  try {
    const creds = collectCreds(meta);
    await withBusy($('btn-test-account'), async () => {
      await api.testAccount(meta.key, creds);
      toast('连接测试成功，凭据有效', 'success');
    });
  } catch (err) {
    toast(`连通性测试失败：${errText(err)}`, 'error');
  }
}

async function saveAccount(e) {
  e.preventDefault();
  const editID = $('acc-edit-id').value.trim();
  const name = $('acc-name').value.trim();
  const provider = $('acc-provider').value;
  const customProxy = $('acc-proxy').value.trim();
  const meta = S.metaByKey[provider];
  if (!name) {
    toast('请输入账号备注名称', 'error');
    return;
  }
  if (!meta) return;
  try {
    const creds = collectCreds(meta);
    await withBusy($('btn-save-account'), async () => {
      if (editID) await api.updateAccount(editID, name, provider, creds, customProxy);
      else await api.addAccount(name, provider, creds, customProxy);
      $('dlg-account').close();
      toast(editID ? '账号配置已更新' : '账号已添加并加密保存', 'success');
      S.settings = await api.getSettings();
      await loadAccounts();
    });
  } catch (err) {
    toast(`保存账号失败：${errText(err)}`, 'error');
  }
}

/* ---------------- settings ---------------- */

function openSettingsModal() {
  const st = S.settings;
  $('setting-theme').value = st.theme || 'auto';
  $('setting-page-size').value = String(st.zone_page_size ?? 20);
  $('setting-aggregate-all').checked = st.aggregate_all_default !== false;
  $('setting-auto-hide-ns').checked = !!st.auto_hide_mismatched_ns;
  $('setting-proxy-enabled').checked = !!st.proxy_enabled;
  $('setting-proxy-url').value = st.proxy_url || '';
  $('setting-proxy-routing').value = st.proxy_routing || 'smart';
  $('setting-autolock').value = String(st.auto_lock_minutes ?? 15);
  $('change-pin-fields').hidden = true;
  $('old-pin').value = '';
  $('new-pin').value = '';
  openDialog('dlg-settings');
}

async function saveSettings(e) {
  e.preventDefault();
  const updated = {
    ...S.settings,
    theme: $('setting-theme').value,
    zone_page_size: parseInt($('setting-page-size').value, 10) || 0,
    aggregate_all_default: $('setting-aggregate-all').checked,
    auto_hide_mismatched_ns: $('setting-auto-hide-ns').checked,
    proxy_enabled: $('setting-proxy-enabled').checked,
    proxy_url: $('setting-proxy-url').value.trim(),
    proxy_routing: $('setting-proxy-routing').value,
    auto_lock_minutes: parseInt($('setting-autolock').value, 10) || 0,
  };
  await withBusy($('btn-save-settings'), async () => {
    try {
      await api.saveSettings(updated);
      S.settings = updated;
      applyTheme(updated.theme);
      updateProxyBadge();
      $('dlg-settings').close();
      renderZones();
      ensureSelection();
      toast('系统设置已保存', 'success');
    } catch (err) {
      toast(`保存设置失败：${errText(err)}`, 'error');
    }
  });
}

async function restoreHidden() {
  const ok = await confirmDialog('恢复隐藏域名', '确定要恢复所有已手动隐藏的域名吗？', '恢复', false);
  if (!ok) return;
  try {
    await api.restoreAllHiddenZones();
    S.settings.hidden_zones = [];
    S.zones.forEach((z) => { z.is_hidden = false; });
    renderZones();
    ensureSelection();
    toast('已恢复全部隐藏域名', 'success');
  } catch (err) {
    toast(`恢复失败：${errText(err)}`, 'error');
  }
}

async function changePin() {
  const oldPin = $('old-pin').value.trim();
  const newPin = $('new-pin').value.trim();
  if (!oldPin || !newPin) {
    toast('原 PIN 码和新 PIN 码均不能为空', 'error');
    return;
  }
  try {
    await withBusy($('btn-change-pin'), async () => {
      await api.changePin(oldPin, newPin);
      $('old-pin').value = '';
      $('new-pin').value = '';
      $('change-pin-fields').hidden = true;
      toast('安全 PIN 码修改成功', 'success');
    });
  } catch (err) {
    toast(`修改失败：${errText(err)}`, 'error');
  }
}

/* ---------------- events ---------------- */

function bind() {
  // dialog close buttons / backdrop click
  document.addEventListener('click', (e) => {
    const closeID = e.target.closest('[data-close]')?.dataset.close;
    if (closeID) {
      const d = $(closeID);
      if (d && d.open) d.close();
    }
  });
  document.querySelectorAll('dialog').forEach((d) => {
    d.addEventListener('click', (e) => {
      if (e.target === d) d.close();
    });
  });

  $('pin-form').addEventListener('submit', handlePinSubmit);
  $('btn-forgot-pin').addEventListener('click', async () => {
    const ok = await confirmDialog('重置应用', 'PIN 码采用本地加密，无法找回。重置将清空本地全部账号与凭据，且无法恢复。确定继续吗？', '重置');
    if (!ok) return;
    try {
      await api.resetApp();
      S.settings = await api.getSettings();
      applyTheme(S.settings.theme || 'auto');
      updateProxyBadge();
      toast('应用已重置，请设置新的 PIN 码', 'success');
      await initSecurity();
    } catch (err) {
      toast(`重置失败：${errText(err)}`, 'error');
    }
  });

  $('btn-lock-app').addEventListener('click', () => lockApp());
  $('btn-open-settings').addEventListener('click', openSettingsModal);
  $('proxy-indicator').addEventListener('click', openSettingsModal);
  $('btn-toggle-theme').addEventListener('click', async () => {
    const dark = document.documentElement.dataset.theme === 'dark';
    const target = dark ? 'light' : 'dark';
    applyTheme(target);
    S.settings.theme = target;
    try {
      await api.saveSettings(S.settings);
    } catch (err) {
      toast(`保存主题失败：${errText(err)}`, 'error');
    }
  });

  const versionLink = $('link-app-version');
  versionLink.addEventListener('click', (e) => {
    e.preventDefault();
    const url = versionLink.href;
    if (window.runtime && window.runtime.BrowserOpenURL) window.runtime.BrowserOpenURL(url);
    else window.open(url, '_blank');
  });

  // accounts list delegation
  $('accounts-list').addEventListener('click', (e) => {
    const item = e.target.closest('.nav-item');
    if (!item) return;
    if (item.dataset.all) {
      selectAllAccounts();
      return;
    }
    const acc = S.accounts.find((a) => a.id === item.dataset.acc);
    if (!acc) return;
    const act = e.target.closest('[data-act]')?.dataset.act;
    if (act === 'more') {
      const r = e.target.getBoundingClientRect();
      showAccountMenu(r.left, r.bottom + 4, acc);
    } else if (act === 'delete') {
      deleteAccount(acc);
    } else {
      selectAccount(acc);
    }
  });
  $('accounts-list').addEventListener('contextmenu', (e) => {
    const item = e.target.closest('.nav-item[data-acc]');
    if (!item) return;
    e.preventDefault();
    const acc = S.accounts.find((a) => a.id === item.dataset.acc);
    if (acc) showAccountMenu(e.clientX, e.clientY, acc);
  });
  $('account-menu').addEventListener('click', async (e) => {
    const action = e.target.closest('[data-action]')?.dataset.action;
    const acc = S.ctxAccount;
    hideAccountMenu();
    if (!action || !acc) return;
    if (action === 'edit') openAccountModal(acc);
    if (action === 'refresh') selectAccount(acc);
    if (action === 'delete') deleteAccount(acc);
    if (action === 'test') {
      try {
        await withBusy(null, async () => {
          toast(`正在测试账号 “${acc.name}” ...`, 'info');
          await api.testAccountByID(acc.id);
          toast(`账号 “${acc.name}” 连通性测试通过`, 'success');
        });
      } catch (err) {
        toast(`测试失败：${errText(err)}`, 'error');
      }
    }
  });
  document.addEventListener('click', (e) => {
    if (!e.target.closest('#account-menu')) hideAccountMenu();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') hideAccountMenu();
  });
  window.addEventListener('blur', hideAccountMenu);

  $('btn-sort-accounts').addEventListener('click', () => {
    const idx = ACCOUNT_SORTS.findIndex((x) => x[0] === S.accountSort);
    S.accountSort = ACCOUNT_SORTS[(idx + 1) % ACCOUNT_SORTS.length][0];
    localStorage.setItem('anyzone_account_sort', S.accountSort);
    renderAccounts();
  });
  $('btn-add-account').addEventListener('click', () => openAccountModal());

  // zones
  $('zones-list').addEventListener('click', (e) => {
    const filterBtn = e.target.closest('[data-goto-filter]');
    if (filterBtn) {
      document.querySelector(`.filter-tab[data-filter="${filterBtn.dataset.gotoFilter}"]`)?.click();
      return;
    }
    if (e.target.closest('[data-more]')) {
      S.expandZones = true;
      renderZones();
      return;
    }
    const item = e.target.closest('.zone-item');
    if (!item) return;
    const zone = S.displayZones[Number(item.dataset.idx)];
    if (!zone) return;
    const hideBtn = e.target.closest('[data-hide]');
    if (hideBtn) {
      e.stopPropagation();
      toggleHide(zone, hideBtn.dataset.hide === '1');
      return;
    }
    chooseZone(zone);
  });
  document.querySelectorAll('.filter-tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      document.querySelectorAll('.filter-tab').forEach((t) => t.classList.remove('active'));
      tab.classList.add('active');
      S.zoneFilter = tab.dataset.filter;
      S.expandZones = false;
      renderZones();
      ensureSelection();
    });
  });
  $('btn-sort-zones').addEventListener('click', () => {
    const idx = ZONE_SORTS.findIndex((x) => x[0] === S.zoneSort);
    S.zoneSort = ZONE_SORTS[(idx + 1) % ZONE_SORTS.length][0];
    localStorage.setItem('anyzone_zone_sort', S.zoneSort);
    renderZones();
    ensureSelection();
  });
  $('btn-refresh-zones').addEventListener('click', async () => {
    if (S.allMode || !S.selectedAccount) await loadZones(null);
    else await loadZones(S.selectedAccount.id);
  });
  $('btn-check-ns').addEventListener('click', async () => {
    if (!S.zones.length) {
      toast('暂无可检测的域名', 'info');
      return;
    }
    Object.keys(S.nsCache).forEach((k) => delete S.nsCache[k]);
    renderZones();
    await triggerBatchNSCheck();
    ensureSelection();
    toast('权威 NS 检测完成', 'success');
  });

  // records toolbar and table delegation
  let searchTimer = null;
  $('record-search').addEventListener('input', () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      S.query = $('record-search').value;
      renderRecords();
    }, 120);
  });
  $('record-type-filter').addEventListener('change', () => {
    S.typeFilter = $('record-type-filter').value;
    renderRecords();
  });
  $('records-body').addEventListener('click', (e) => {
    const copyBtn = e.target.closest('[data-copy-idx]');
    if (copyBtn) {
      const rec = S.filteredRecords[Number(copyBtn.dataset.copyIdx)];
      if (!rec) return;
      copyText(rec.content);
      return;
    }
    const editBtn = e.target.closest('[data-edit-idx]');
    if (editBtn) {
      openRecordModal(S.filteredRecords[Number(editBtn.dataset.editIdx)]);
      return;
    }
    const delBtn = e.target.closest('[data-del-idx]');
    if (delBtn) {
      deleteRecord(S.filteredRecords[Number(delBtn.dataset.delIdx)]);
      return;
    }
    if (e.target.matches('[data-val-idx]')) e.target.select();
  });
  $('records-body').addEventListener('focusin', (e) => {
    if (e.target.matches('[data-val-idx]')) setTimeout(() => e.target.select(), 0);
  });
  $('btn-refresh-records').addEventListener('click', () => {
    if (S.selectedZone) loadRecords(S.selectedZone);
  });
  $('btn-add-record').addEventListener('click', () => openRecordModal(null));

  // record dialog
  $('rec-type').addEventListener('change', updateRecordFields);
  $('record-form').addEventListener('submit', saveRecord);

  // account dialog
  $('acc-provider').addEventListener('change', onProviderChange);
  $('account-form').addEventListener('submit', saveAccount);
  $('btn-test-account').addEventListener('click', testAccountForm);
  $('acc-cred-fields').addEventListener('change', (e) => {
    if (e.target.name === 'dp-mode') {
      const secret = e.target.value === 'secret';
      $('dp-token-fields').hidden = secret;
      $('dp-secret-fields').hidden = !secret;
    }
  });

  document.addEventListener('click', (e) => {
    const eye = e.target.closest('[data-eye]');
    if (!eye) return;
    const input = $(eye.dataset.eye);
    if (!input) return;
    const show = input.type === 'password';
    input.type = show ? 'text' : 'password';
    eye.textContent = show ? '隐藏' : '显示';
  });

  // settings
  $('settings-form').addEventListener('submit', saveSettings);
  $('btn-restore-hidden').addEventListener('click', restoreHidden);
  $('btn-toggle-change-pin').addEventListener('click', () => {
    $('change-pin-fields').hidden = !$('change-pin-fields').hidden;
  });
  $('btn-change-pin').addEventListener('click', changePin);

  // shortcuts & idle
  window.addEventListener('keydown', (e) => {
    if (!S.unlocked) return;
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'l') {
      e.preventDefault();
      lockApp();
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f') {
      e.preventDefault();
      $('record-search').focus();
    }
  });
  ['pointerdown', 'keydown', 'mousemove', 'touchstart'].forEach((evt) => {
    window.addEventListener(evt, () => { S.lastActivity = Date.now(); }, { passive: true });
  });
  setInterval(() => {
    if (!S.unlocked) return;
    const minutes = Number(S.settings.auto_lock_minutes || 0);
    if (minutes > 0 && Date.now() - S.lastActivity > minutes * 60000) {
      lockApp(true);
      toast('由于长时间无操作，应用已自动锁定', 'info');
    }
  }, 5000);

  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    if ((S.settings.theme || 'auto') === 'auto') applyTheme('auto');
  });
}

function copyText(text) {
  const value = String(text ?? '');
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(value).then(() => toast('已复制记录值', 'success')).catch(() => fallbackCopy(value));
  } else {
    fallbackCopy(value);
  }
}

function fallbackCopy(value) {
  const ta = document.createElement('textarea');
  ta.value = value;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  try {
    document.execCommand('copy');
    toast('已复制记录值', 'success');
  } catch (e) {
    toast('复制失败，请手动复制', 'error');
  }
  ta.remove();
}

/* ---------------- boot ---------------- */

async function loadApp() {
  try {
    const [settings, metas] = await Promise.all([api.getSettings(), api.getProviderMetas()]);
    S.settings = settings || {};
    S.metas = metas || [];
    S.metaByKey = Object.fromEntries(S.metas.map((m) => [m.key, m]));
    applyTheme(S.settings.theme || 'auto');
    updateProxyBadge();
    $('acc-provider').innerHTML = providerSelectHtml();
    await loadAccounts();
  } catch (err) {
    toast(`加载应用数据失败：${errText(err)}`, 'error');
  }
}

async function init() {
  bind();
  api.getAppVersion().then((ver) => {
    if (ver) $('link-app-version').textContent = String(ver).startsWith('v') ? ver : `v${ver}`;
  }).catch(() => {});
  try {
    const [settings, metas] = await Promise.all([api.getSettings(), api.getProviderMetas()]);
    S.settings = settings || {};
    S.metas = metas || [];
    S.metaByKey = Object.fromEntries(S.metas.map((m) => [m.key, m]));
    applyTheme(S.settings.theme || 'auto');
    updateProxyBadge();
  } catch (err) {
    toast(`初始化失败：${errText(err)}`, 'error');
  }
  await initSecurity();
}

document.addEventListener('DOMContentLoaded', init);
