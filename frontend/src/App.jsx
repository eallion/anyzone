import React, { useCallback, useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { Banner, Loader } from "@cloudflare/kumo";
import { api, errText, setSessionExpiredHandler } from "./api.js";
import { notify } from "./toast.js";
import PinScreen from "./components/PinScreen.jsx";
import Sidebar from "./components/Sidebar.jsx";
import RecordsPanel from "./components/RecordsPanel.jsx";
import AccountDialog from "./components/AccountDialog.jsx";
import RecordDialog from "./components/RecordDialog.jsx";
import SettingsDialog from "./components/SettingsDialog.jsx";
import ConfirmDialog from "./components/ConfirmDialog.jsx";
import BatchEditDialog from "./components/BatchEditDialog.jsx";
import MigrateRecordsDialog from "./components/MigrateRecordsDialog.jsx";
import { recordKey, zoneKey } from "./utils.js";
import { findLine } from "./lineTree.js";
import { buildZoneTree } from "./zoneTree.js";

function applyTheme(theme) {
  const t = theme || "auto";
  const dark = t === "dark" || (t === "auto" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.style.colorScheme = dark ? "dark" : "light";
  document.documentElement.dataset.mode = dark ? "dark" : "light";
  try {
    localStorage.setItem("anyzone_theme", t);
  } catch (e) {
    // ignore storage errors
  }
}

function useDebounced(value, delay = 120) {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    if (value === "") {
      setDebounced("");
      return undefined;
    }
    const t = setTimeout(() => setDebounced(value), delay);
    return () => clearTimeout(t);
  }, [value, delay]);
  return debounced;
}

export default function App() {
  const [phase, setPhase] = useState("loading");
  const [fatal, setFatal] = useState("");
  const [pinConfigured, setPinConfigured] = useState(false);
  const [version, setVersion] = useState("");
  const [settings, setSettings] = useState({});
  const [metas, setMetas] = useState([]);
  const metaByKey = useMemo(() => Object.fromEntries(metas.map((m) => [m.key, m])), [metas]);

  const [accounts, setAccounts] = useState([]);
  const [allMode, setAllMode] = useState(true);
  const [selectedAccountId, setSelectedAccountId] = useState(null);
  const [accountSort, setAccountSort] = useState(() => localStorage.getItem("anyzone_account_sort") || "default");

  const [zones, setZones] = useState([]);
  const [selectedDomain, setSelectedDomain] = useState(null);
  const [zoneFilter, setZoneFilter] = useState("all");
  const [zoneSort, setZoneSort] = useState(() => localStorage.getItem("anyzone_zone_sort") || "name-asc");
  const [loadingZones, setLoadingZones] = useState(false);
  const [zonesError, setZonesError] = useState("");
  const [nsCache, setNsCache] = useState({});
  const [nsRunning, setNsRunning] = useState(false);

  const [records, setRecords] = useState([]);
  const [lines, setLines] = useState([]);
  const [recordsLoading, setRecordsLoading] = useState(false);
  const [recordsError, setRecordsError] = useState("");
  const [recordsTick, setRecordsTick] = useState(0);
  const [recordQuery, setRecordQuery] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [lineFilter, setLineFilter] = useState("");
  const [selectedKeys, setSelectedKeys] = useState(() => new Set());
  const [batchEditOpen, setBatchEditOpen] = useState(false);
  const [migrateOpen, setMigrateOpen] = useState(false);
  const debouncedQuery = useDebounced(recordQuery, 120);
  const deferredQuery = useDeferredValue(debouncedQuery);

  const [accountDialog, setAccountDialog] = useState(null);
  const [recordDialog, setRecordDialog] = useState(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [confirmState, setConfirmState] = useState(null);

  const zonesReq = useRef(0);
  const recordsReq = useRef(0);
  const nsCacheRef = useRef({});
  const lastActivityRef = useRef(Date.now());
  const searchRef = useRef(null);

  const updateNsCache = useCallback((updater) => {
    const next = typeof updater === "function" ? updater(nsCacheRef.current) : updater;
    nsCacheRef.current = next;
    setNsCache(next);
  }, []);

  /* ---------------- boot / theme ---------------- */

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const [configured, st, ms] = await Promise.all([api.isPinConfigured(), api.getSettings(), api.getProviderMetas()]);
        if (!alive) return;
        setSettings(st || {});
        setMetas(ms || []);
        setPinConfigured(!!configured);
        setPhase(configured ? "unlock" : "setup");
        try {
          const v = await api.getAppVersion();
          if (alive && v) setVersion(String(v));
        } catch (e) {
          // version is optional
        }
      } catch (e) {
        if (!alive) return;
        setFatal(errText(e));
        setPhase("error");
      }
    })();
    return () => {
      alive = false;
    };
  }, []);

  useEffect(() => {
    applyTheme(settings.theme || "auto");
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => {
      if ((settings.theme || "auto") === "auto") applyTheme("auto");
    };
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, [settings.theme]);

  /* ---------------- NS checking ---------------- */

  const triggerBatchNSCheck = useCallback(
    async (zoneList, reqId = zonesReq.current, { force = false } = {}) => {
      const toCheck = [];
      const seen = new Set();
      for (const z of zoneList) {
        const k = zoneKey(z);
        if (seen.has(k) || (!force && nsCacheRef.current[k])) continue;
        seen.add(k);
        toCheck.push({ account_id: z.account_id, domain: z.name, provider: z.provider });
      }
      if (!toCheck.length) return;
      setNsRunning(true);
      try {
        const results = await api.checkZonesNSBatch(toCheck);
        if (reqId !== zonesReq.current) return;
        updateNsCache((prev) => {
          const next = { ...prev };
          for (const res of results) {
            if (res && res.domain) next[`${res.account_id || ""}:${res.domain}`] = res;
          }
          return next;
        });
      } catch (e) {
        notify("NS 检测失败", "error", errText(e));
      } finally {
        setNsRunning(false);
      }
    },
    [updateNsCache]
  );

  /* ---------------- zones / accounts loading ---------------- */

  const loadZones = useCallback(async () => {
    const req = ++zonesReq.current;
    setLoadingZones(true);
    setZonesError("");
    try {
      const zs = await api.listAllZones();
      if (req !== zonesReq.current) return;
      setZones(zs);
      setLoadingZones(false);
      triggerBatchNSCheck(zs, req);
    } catch (e) {
      if (req !== zonesReq.current) return;
      setZones([]);
      setZonesError(errText(e));
      setLoadingZones(false);
      notify("获取域名列表失败", "error", errText(e));
    }
  }, [triggerBatchNSCheck]);

  const enterApp = useCallback(async () => {
    const [st, accs] = await Promise.all([api.getSettings(), api.listAccounts()]);
    setSettings(st || {});
    setAccounts(accs || []);
    lastActivityRef.current = Date.now();
    if (!accs || !accs.length) {
      setAllMode(true);
      setSelectedAccountId(null);
      setZones([]);
      setSelectedDomain(null);
      return;
    }
    if ((st && st.aggregate_all_default) !== false) {
      setAllMode(true);
      setSelectedAccountId(null);
    } else {
      setAllMode(false);
      setSelectedAccountId(accs[0].id);
    }
    await loadZones();
  }, [loadZones]);

  const reloadAccounts = useCallback(async () => {
    const accs = await api.listAccounts();
    setAccounts(accs);
    if (!accs.length) {
      setAllMode(true);
      setSelectedAccountId(null);
      setZones([]);
      setSelectedDomain(null);
      return;
    }
    if (!allMode && (!selectedAccountId || !accs.some((a) => a.id === selectedAccountId))) {
      setAllMode(false);
      setSelectedAccountId(accs[0].id);
    }
    await loadZones();
  }, [allMode, selectedAccountId, loadZones]);

  /* ---------------- derived zones ---------------- */

  const zoneTree = useMemo(() => buildZoneTree(accounts, zones, nsCache, metaByKey), [accounts, zones, nsCache, metaByKey]);

  const filteredGroups = useMemo(() => {
    const filter = zoneFilter;
    const byName = (a, b) => (a.zone.name || "").localeCompare(b.zone.name || "", undefined, { numeric: true });
    const score = (row) => (row.status === "matched" ? 0 : row.status === "mismatched" ? 2 : 1);
    return zoneTree.groups.map((group) => {
      const filtered = group.rows.filter((row) => {
        const z = row.zone;
        const mismatched = row.status === "mismatched";
        if (filter === "hidden") return z.is_hidden === true;
        if (filter === "mismatch") return !z.is_hidden && mismatched;
        if (z.is_hidden) return false;
        if (filter === "active") return !mismatched;
        return true;
      });
      if (zoneSort === "name-desc") filtered.sort((a, b) => byName(b, a));
      else if (zoneSort === "status") filtered.sort((a, b) => score(a) - score(b) || byName(a, b));
      else if (zoneSort === "provider") {
        filtered.sort(
          (a, b) =>
            `${a.zone.provider || ""}${a.zone.account_name || ""}`.localeCompare(`${b.zone.provider || ""}${b.zone.account_name || ""}`) ||
            byName(a, b)
        );
      } else if (zoneSort === "name-asc") filtered.sort(byName);
      return { ...group, rows: filtered };
    });
  }, [zoneTree, zoneFilter, zoneSort]);

  const zoneCounts = useMemo(() => {
    const counts = { all: 0, active: 0, mismatch: 0, hidden: 0 };
    for (const row of zoneTree.rows) {
      if (row.zone.is_hidden === true) {
        counts.hidden += 1;
        continue;
      }
      counts.all += 1;
      if (row.status === "mismatched") counts.mismatch += 1;
      else counts.active += 1;
    }
    return counts;
  }, [zoneTree]);

  const selectedRow = selectedDomain ? zoneTree.byDomain[selectedDomain] || null : null;
  const selectedZone = selectedRow ? selectedRow.zone : null;
  const selectedZoneRefKey = selectedZone ? zoneKey(selectedZone) : "";

  const migrationTargets = useMemo(() => {
    if (!selectedZone) return [];
    const name = String(selectedZone.name || "").trim().toLowerCase().replace(/\.$/, "");
    return (zones || [])
      .filter((z) => z.account_id !== selectedZone.account_id && String(z.name || "").trim().toLowerCase().replace(/\.$/, "") === name)
      .sort((a, b) => {
        const p1 = metaByKey[a.provider]?.name || a.provider || "";
        const p2 = metaByKey[b.provider]?.name || b.provider || "";
        return p1.localeCompare(p2, "zh-CN") || (a.account_name || "").localeCompare(b.account_name || "", "zh-CN");
      });
  }, [zones, selectedZone, metaByKey]);

  useEffect(() => {
    setRecordQuery("");
  }, [selectedZoneRefKey]);

  useEffect(() => {
    if (phase !== "app" || !selectedDomain) return;
    const visible = filteredGroups.some((group) => group.rows.some((row) => row.domainKey === selectedDomain));
    if (!visible) setSelectedDomain(null);
  }, [filteredGroups, selectedDomain, phase]);

  useEffect(() => {
    if (phase !== "app" || !selectedRow || allMode) return;
    if (selectedAccountId !== selectedRow.accountId) setSelectedAccountId(selectedRow.accountId);
  }, [phase, selectedRow, allMode, selectedAccountId]);

  const handleSelectAccount = (acc) => {
    setAllMode(false);
    setSelectedAccountId(acc.id);
    const group = filteredGroups.find((g) => g.account.id === acc.id);
    const first = group && group.rows.length ? group.rows[0] : null;
    setSelectedDomain(first ? first.domainKey : null);
  };

  const handleSelectZone = (row) => {
    setSelectedDomain(row.domainKey);
    setAllMode(false);
    setSelectedAccountId(row.accountId);
  };

  const handleRefreshAccount = (acc) => {
    setAllMode(false);
    setSelectedAccountId(acc.id);
    loadZones();
  };

  /* ---------------- records loading ---------------- */

  useEffect(() => {
    if (phase !== "app" || !selectedZone) {
      setRecords([]);
      setLines([]);
      setSelectedKeys(new Set());
      setRecordsError("");
      setRecordsLoading(false);
      return;
    }
    let alive = true;
    const req = ++recordsReq.current;
    setRecordsLoading(true);
    setRecordsError("");
    Promise.all([
      api.listRecords(selectedZone.account_id, selectedZone.id, selectedZone.name),
      api.getZoneLines(selectedZone.account_id, selectedZone.id, selectedZone.name).catch(() => []),
    ])
      .then(([recs, lns]) => {
        if (!alive || req !== recordsReq.current) return;
        setRecords(recs);
        setLines(lns);
        setTypeFilter("");
        setLineFilter("");
        setSelectedKeys(new Set());
        setRecordsLoading(false);
      })
      .catch((e) => {
        if (!alive || req !== recordsReq.current) return;
        setRecords([]);
        setLines([]);
        setRecordsError(errText(e));
        setRecordsLoading(false);
        notify("获取解析记录失败", "error", errText(e));
      });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedZoneRefKey, recordsTick, phase]);

  const selectedMeta = selectedZone ? metaByKey[selectedZone.provider] : null;

  const typeOptions = useMemo(() => {
    const actual = records.map((r) => String(r.type || "").toUpperCase()).filter(Boolean);
    const set = new Set([...(selectedMeta?.record_types || []), ...actual]);
    const order = ["A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "HTTPS", "SVCB", "ALIAS", "PTR", "TLSA", "SSHFP", "SPF", "LOC", "NAPTR", "DS"];
    return [...set].sort((a, b) => {
      const ia = order.indexOf(a);
      const ib = order.indexOf(b);
      return (ia < 0 ? 999 : ia) - (ib < 0 ? 999 : ib) || a.localeCompare(b);
    });
  }, [records, selectedMeta]);

  const lineMatches = useCallback(
    (record, selectedId) => {
      if (!selectedId) return true;
      if (record.line === selectedId) return true;
      const node = findLine(lines, selectedId);
      if (!node) return false;
      const wanted = new Set();
      const collect = (item) => {
        for (const v of [item.id, item.key, item.name, item.full_name]) {
          if (v) wanted.add(String(v));
        }
        for (const child of item.children || []) collect(child);
      };
      collect(node);
      const recNames = [record.line_name, record.line].filter(Boolean);
      return recNames.some((n) => wanted.has(String(n)));
    },
    [lines]
  );

  const filteredRecords = useMemo(() => {
    const q = deferredQuery.trim().toLowerCase();
    return records.filter((r) => {
      if (typeFilter && String(r.type).toUpperCase() !== typeFilter) return false;
      if (!lineMatches(r, lineFilter)) return false;
      if (!q) return true;
      return [r.name, r.content, r.type, r.line, r.line_name, r.comment].some((v) => v && String(v).toLowerCase().includes(q));
    });
  }, [records, typeFilter, lineFilter, lineMatches, deferredQuery]);

  /* ---------------- actions ---------------- */

  const handleLock = useCallback(async (silent = false) => {
    try {
      await api.lock();
    } catch (e) {
      // ignore
    }
    zonesReq.current++;
    recordsReq.current++;
    nsCacheRef.current = {};
    setNsCache({});
    setAccounts([]);
    setAllMode(true);
    setSelectedAccountId(null);
    setZones([]);
    setSelectedDomain(null);
    setRecords([]);
    setLines([]);
    setSelectedKeys(new Set());
    setBatchEditOpen(false);
    setMigrateOpen(false);
    setRecordQuery("");
    setTypeFilter("");
    setLineFilter("");
    setRecordsError("");
    setZonesError("");
    setAccountDialog(null);
    setRecordDialog(null);
    setSettingsOpen(false);
    setConfirmState(null);
    setPhase("unlock");
    if (!silent) notify("已锁定", "info");
  }, []);

  useEffect(() => {
    setSessionExpiredHandler(() => {
      void handleLock(true);
    });
    return () => setSessionExpiredHandler(null);
  }, [handleLock]);

  const askConfirm = useCallback((config) => {
    setConfirmState(config);
  }, []);

  useEffect(() => {
    if (phase !== "app") return;
    const onActivity = () => {
      lastActivityRef.current = Date.now();
    };
    const events = ["pointerdown", "keydown", "mousemove", "touchstart"];
    events.forEach((ev) => window.addEventListener(ev, onActivity, { passive: true }));
    const timer = setInterval(() => {
      const minutes = Number(settings.auto_lock_minutes || 0);
      if (minutes > 0 && Date.now() - lastActivityRef.current > minutes * 60000) {
        handleLock(true);
        notify("由于长时间无操作，应用已自动锁定", "info");
      }
    }, 5000);
    const onKey = (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "l") {
        e.preventDefault();
        handleLock();
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "f") {
        e.preventDefault();
        searchRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      events.forEach((ev) => window.removeEventListener(ev, onActivity));
      window.removeEventListener("keydown", onKey);
      clearInterval(timer);
    };
  }, [phase, settings.auto_lock_minutes, handleLock]);

  const handleToggleTheme = async () => {
    const target = document.documentElement.dataset.mode === "dark" ? "light" : "dark";
    const next = { ...settings, theme: target };
    applyTheme(target);
    setSettings(next);
    try {
      await api.saveSettings(next);
    } catch (e) {
      notify("保存主题失败", "error", errText(e));
    }
  };

  const handleToggleHide = async (zone, hide) => {
    try {
      await api.toggleHideZone(zone.account_id, zone.name, hide);
      setZones((prev) =>
        prev.map((z) => (z.id === zone.id && z.account_id === zone.account_id ? { ...z, is_hidden: hide } : z))
      );
      notify(hide ? `已隐藏域名 ${zone.name}` : `已恢复显示域名 ${zone.name}`, "info");
    } catch (e) {
      notify("操作失败", "error", errText(e));
    }
  };

  const handleCheckNS = async () => {
    if (!zones.length) {
      notify("暂无可检测的域名", "info");
      return;
    }
    await triggerBatchNSCheck(zones, zonesReq.current, { force: true });
    notify("权威 NS 检测完成", "success");
  };

  const handleRefreshZones = () => loadZones();

  const handleToggleSelect = (key, checked) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev);
      if (checked) next.add(key);
      else next.delete(key);
      return next;
    });
  };

  const handleToggleSelectAll = (keys, checked) => {
    setSelectedKeys((prev) => {
      const next = new Set(prev);
      for (const key of keys) {
        if (checked) next.add(key);
        else next.delete(key);
      }
      return next;
    });
  };

  const handleBatchDelete = () => {
    if (!selectedZone) return;
    const targets = records.filter((r) => selectedKeys.has(recordKey(r)));
    if (!targets.length) return;
    askConfirm({
      title: "批量删除解析记录",
      message: `确定要删除已选择的 ${targets.length} 条解析记录吗？此操作不可撤销。`,
      okLabel: "批量删除",
      variant: "destructive",
      onConfirm: async () => {
        try {
          const errs = await api.batchDeleteRecords(
            selectedZone.account_id,
            selectedZone.id,
            selectedZone.name,
            targets.map((r) => r.id)
          );
          const failed = errs.filter(Boolean).length;
          if (failed === 0) {
            notify(`已删除 ${targets.length} 条解析记录`, "success");
          } else {
            notify(
              `已删除 ${targets.length - failed} 条，${failed} 条失败`,
              "error",
              errs.find(Boolean)
            );
          }
          setSelectedKeys(new Set());
          setRecordsTick((t) => t + 1);
        } catch (e) {
          notify("批量删除失败", "error", errText(e));
        }
      },
    });
  };

  const handleBatchSubmit = async (updates) => {
    if (!selectedZone) return false;
    try {
      const errs = await api.batchUpdateRecords(
        selectedZone.account_id,
        selectedZone.id,
        selectedZone.name,
        updates
      );
      const failed = errs.filter(Boolean).length;
      if (failed === 0) {
        notify(`已修改 ${updates.length} 条解析记录`, "success");
      } else {
        notify(
          `已修改 ${updates.length - failed} 条，${failed} 条失败`,
          "error",
          errs.find(Boolean)
        );
      }
      setSelectedKeys(new Set());
      setRecordsTick((t) => t + 1);
      return failed === 0;
    } catch (e) {
      notify("批量修改失败", "error", errText(e));
      return false;
    }
  };

  const handleExportConfig = async () => {
    try {
      const path = await api.exportConfig();
      if (path) {
        notify("配置已导出", "success", path);
        return true;
      }
      return false;
    } catch (e) {
      notify("导出配置失败", "error", errText(e));
      return false;
    }
  };

  const handleImportConfigClick = () => {
    askConfirm({
      title: "导入配置",
      message: "导入将替换当前全部设置、账号与加密凭据，并在完成后锁定应用，需要使用导入配置对应的 PIN 解锁。确定继续吗？",
      okLabel: "选择文件并导入",
      variant: "primary",
      onConfirm: async () => {
        try {
          const path = await api.importConfig();
          if (!path) return;
          const configured = await api.isPinConfigured();
          setSettings({});
          setAccounts([]);
          await handleLock(true);
          setPinConfigured(!!configured);
          setPhase(configured ? "unlock" : "setup");
          notify(
            configured ? "配置导入成功，请使用对应 PIN 解锁" : "配置导入成功，请设置新的 PIN 码",
            "success",
            path
          );
        } catch (e) {
          notify("导入配置失败", "error", errText(e));
        }
      },
    });
  };

  const handleSortAccounts = () => {
    const modes = ["default", "name-asc", "name-desc", "provider"];
    const next = modes[(modes.indexOf(accountSort) + 1) % modes.length];
    setAccountSort(next);
    localStorage.setItem("anyzone_account_sort", next);
  };

  const handleSortZones = () => {
    const modes = ["name-asc", "name-desc", "status", "provider", "default"];
    const next = modes[(modes.indexOf(zoneSort) + 1) % modes.length];
    setZoneSort(next);
    localStorage.setItem("anyzone_zone_sort", next);
  };

  const handleDeleteAccount = async (acc) => {
    askConfirm({
      title: "删除账号",
      message: `确定要移除账号 “${acc.name}” 吗？此操作不会影响云端数据。`,
      okLabel: "删除",
      variant: "destructive",
      onConfirm: async () => {
        try {
          await api.deleteAccount(acc.id);
          notify("账号已移除", "success");
          await reloadAccounts();
        } catch (e) {
          notify("移除失败", "error", errText(e));
        }
      },
    });
  };

  const handleTestAccount = async (acc) => {
    notify(`正在测试账号 “${acc.name}” ...`, "info");
    try {
      await api.testAccountByID(acc.id);
      notify(`账号 “${acc.name}” 连通性测试通过`, "success");
    } catch (e) {
      notify("测试失败", "error", errText(e));
    }
  };

  const handleSaveSettings = async (updated) => {
    try {
      await api.saveSettings(updated);
      setSettings(updated);
      notify("系统设置已保存", "success");
      return true;
    } catch (e) {
      notify("保存设置失败", "error", errText(e));
      return false;
    }
  };

  const handleRestoreHidden = async () => {
    try {
      await api.restoreAllHiddenZones();
      setSettings((prev) => ({ ...prev, hidden_zones: [] }));
      setZones((prev) => prev.map((z) => ({ ...z, is_hidden: false })));
      notify("已恢复全部隐藏域名", "success");
      return true;
    } catch (e) {
      notify("恢复失败", "error", errText(e));
      return false;
    }
  };

  const handleRestoreHiddenClick = () => {
    askConfirm({
      title: "恢复隐藏域名",
      message: "确定要恢复所有已手动隐藏的域名吗？",
      okLabel: "恢复",
      variant: "primary",
      onConfirm: handleRestoreHidden,
    });
  };

  const handleChangePin = async (oldPin, newPin) => {
    try {
      await api.changePin(oldPin, newPin);
      notify("安全 PIN 码修改成功", "success");
      return true;
    } catch (e) {
      notify("修改失败", "error", errText(e));
      return false;
    }
  };

  const handleResetApp = () => {
    askConfirm({
      title: "重置应用",
      message: "PIN 码采用本地加密，无法找回。重置将清空本地全部账号与凭据，且无法恢复。确定继续吗？",
      okLabel: "重置",
      variant: "destructive",
      onConfirm: async () => {
        try {
          await api.resetApp();
          const st = await api.getSettings();
          setSettings(st || {});
          setPinConfigured(false);
          setPhase("setup");
          notify("应用已重置，请设置新的 PIN 码", "success");
        } catch (e) {
          notify("重置失败", "error", errText(e));
        }
      },
    });
  };

  /* ---------------- render ---------------- */

  if (phase === "loading") {
    return (
      <div className="pin-screen">
        <div className="flex items-center gap-3 text-sm">
          <Loader size="base" />
          <span>正在初始化 AnyZone...</span>
        </div>
      </div>
    );
  }

  if (phase === "error") {
    return (
      <div className="pin-screen">
        <div className="pin-card">
          <Banner variant="error" title="应用初始化失败" description={fatal} />
        </div>
      </div>
    );
  }

  if (phase === "setup" || phase === "unlock") {
    return (
      <PinScreen
        mode={phase}
        onUnlock={async (pin) => {
          if (phase === "setup") await api.setupPin(pin);
          else await api.verifyPin(pin);
          setPinConfigured(true);
          await enterApp();
          setPhase("app");
        }}
        onForgot={handleResetApp}
      />
    );
  }

  return (
    <div className="app-shell isolate">
      <header className="topbar">
        <div className="flex min-w-0 items-center gap-2">
          <img src={new URL("./assets/icon.svg", import.meta.url).href} alt="" className="h-7 w-7 rounded-lg" />
          <span className="text-[15px] font-bold tracking-tight">AnyZone</span>
          <button
            type="button"
            className="text-xs text-kumo-subtle hover:text-kumo-brand"
            title="访问 GitHub 仓库"
            onClick={() => {
              window.open("https://github.com/eallion/anyzone", "_blank", "noopener,noreferrer");
            }}
          >
            {version ? (version.startsWith("v") ? version : `v${version}`) : "v..."}
          </button>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            className={`toolbar-chip ${settings.proxy_enabled && settings.proxy_url ? "active" : ""}`}
            title="网络代理设置"
            onClick={() => setSettingsOpen(true)}
          >
            <span className="dot" />
            <span>
              {settings.proxy_enabled && settings.proxy_url
                ? `代理中 (${settings.proxy_routing === "all" ? "全局" : "智能"})`
                : "直连模式"}
            </span>
          </button>
          <button
            type="button"
            className="h-8 rounded-md px-2.5 text-[13px] text-kumo-subtle hover:bg-kumo-fill hover:text-kumo-default"
            title="切换主题"
            onClick={handleToggleTheme}
          >
            主题
          </button>
          <button
            type="button"
            className="h-8 rounded-md px-2.5 text-[13px] text-kumo-subtle hover:bg-kumo-fill hover:text-kumo-default"
            title="系统设置"
            onClick={() => setSettingsOpen(true)}
          >
            设置
          </button>
          <button
            type="button"
            className="h-8 rounded-md px-2.5 text-[13px] text-kumo-subtle hover:bg-kumo-fill hover:text-kumo-default"
            title="立即锁定 (Ctrl+L)"
            onClick={() => handleLock()}
          >
            锁定
          </button>
        </div>
      </header>

      <div className="workspace">
        <Sidebar
          accounts={accounts}
          metaByKey={metaByKey}
          allMode={allMode}
          selectedAccountId={selectedAccountId}
          accountSort={accountSort}
          groups={filteredGroups}
          counts={zoneCounts}
          selectedDomain={selectedDomain}
          zoneFilter={zoneFilter}
          zoneSort={zoneSort}
          pageSize={parseInt(settings.zone_page_size ?? 10, 10) || 0}
          loadingZones={loadingZones}
          zonesError={zonesError}
          nsRunning={nsRunning}
          onSelectAccount={handleSelectAccount}
          onSortAccounts={handleSortAccounts}
          onAddAccount={() => setAccountDialog({ mode: "add" })}
          onEditAccount={(acc) => setAccountDialog({ mode: "edit", account: acc })}
          onDeleteAccount={handleDeleteAccount}
          onTestAccount={handleTestAccount}
          onRefreshAccount={handleRefreshAccount}
          onFilterChange={setZoneFilter}
          onSortZones={handleSortZones}
          onCheckNS={handleCheckNS}
          onRefreshZones={handleRefreshZones}
          onSelectZone={handleSelectZone}
          onToggleHide={handleToggleHide}
        />

        <RecordsPanel
          zone={selectedZone}
          meta={selectedMeta}
          allMode={allMode}
          records={records}
          filteredRecords={filteredRecords}
          typeOptions={typeOptions}
          typeFilter={typeFilter}
          onTypeFilterChange={setTypeFilter}
          lines={lines}
          lineFilter={lineFilter}
          onLineFilterChange={setLineFilter}
          query={recordQuery}
          onQueryChange={setRecordQuery}
          searchRef={searchRef}
          loading={recordsLoading}
          error={recordsError}
          selectedKeys={selectedKeys}
          onToggleSelect={handleToggleSelect}
          onToggleSelectAll={handleToggleSelectAll}
          onRefresh={() => setRecordsTick((t) => t + 1)}
          onAdd={() => setRecordDialog({ mode: "add" })}
          onMigrate={() => setMigrateOpen(true)}
          migrateDisabled={migrationTargets.length === 0}
          onBatchEdit={() => setBatchEditOpen(true)}
          onBatchDelete={handleBatchDelete}
          onEdit={(rec) => setRecordDialog({ mode: "edit", record: rec })}
          onDelete={(rec) => {
            if (!selectedZone) return;
            askConfirm({
              title: "删除解析记录",
              message: `确定要删除记录 “${rec.name} → ${rec.content}” 吗？`,
              okLabel: "删除",
              variant: "destructive",
              onConfirm: async () => {
                try {
                  await api.deleteRecord(selectedZone.account_id, selectedZone.id, selectedZone.name, rec.id);
                  notify("解析记录已删除", "success");
                  setRecordsTick((t) => t + 1);
                } catch (e) {
                  notify("删除失败", "error", errText(e));
                }
              },
            });
          }}
        />
      </div>

      <AccountDialog
        open={!!accountDialog}
        mode={accountDialog?.mode}
        account={accountDialog?.account}
        metas={metas}
        metaByKey={metaByKey}
        onOpenChange={(open) => {
          if (!open) setAccountDialog(null);
        }}
        onSaved={async () => {
          setSettings(await api.getSettings());
          await reloadAccounts();
        }}
      />

      <RecordDialog
        open={!!recordDialog}
        mode={recordDialog?.mode}
        record={recordDialog?.record}
        zone={selectedZone}
        meta={selectedMeta}
        lines={lines}
        records={records}
        onOpenChange={(open) => {
          if (!open) setRecordDialog(null);
        }}
        onSaved={() => {
          setRecordsTick((t) => t + 1);
        }}
      />

      <BatchEditDialog
        open={batchEditOpen}
        zone={selectedZone}
        meta={selectedMeta}
        lines={lines}
        records={records.filter((r) => selectedKeys.has(recordKey(r)))}
        onOpenChange={setBatchEditOpen}
        onSubmit={handleBatchSubmit}
      />

      <MigrateRecordsDialog
        open={migrateOpen}
        zone={selectedZone}
        metaByKey={metaByKey}
        targets={migrationTargets}
        initialRecordIds={records.filter((r) => selectedKeys.has(recordKey(r))).map((r) => r.id).filter(Boolean)}
        onOpenChange={setMigrateOpen}
      />

      <SettingsDialog
        open={settingsOpen}
        settings={settings}
        onOpenChange={setSettingsOpen}
        onSave={handleSaveSettings}
        onRestoreHidden={handleRestoreHiddenClick}
        onChangePin={handleChangePin}
        onExportConfig={handleExportConfig}
        onImportConfig={handleImportConfigClick}
      />

      <ConfirmDialog
        state={confirmState}
        onClose={() => setConfirmState(null)}
      />
    </div>
  );
}
