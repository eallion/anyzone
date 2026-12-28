import React, { useEffect, useMemo, useState } from "react";
import {
  Badge,
  Button,
  DropdownMenu,
  Empty,
  Loader,
  Tabs,
} from "@cloudflare/kumo";
import { ContextMenu } from "@cloudflare/kumo/primitives/context-menu";
import {
  ArrowClockwiseIcon,
  ArrowsDownUpIcon,
  BroadcastIcon,
  CaretRightIcon,
  DotsThreeIcon,
  EyeIcon,
  EyeSlashIcon,
  PlusIcon,
} from "@phosphor-icons/react";
import { providerLabel } from "../utils.js";
import ProviderLogo from "./ProviderLogo.jsx";

const ACCOUNT_SORTS = [
  ["default", "默认"],
  ["name-asc", "A-Z"],
  ["name-desc", "Z-A"],
  ["provider", "厂商"],
];
const ZONE_SORTS = [
  ["name-asc", "A-Z"],
  ["name-desc", "Z-A"],
  ["status", "状态"],
  ["provider", "厂商"],
  ["default", "默认"],
];

function sortedAccounts(accounts, accountSort, metaByKey) {
  const list = [...accounts];
  if (accountSort === "name-asc") list.sort((a, b) => (a.name || "").localeCompare(b.name || "", "zh-CN", { numeric: true }));
  if (accountSort === "name-desc") list.sort((a, b) => (b.name || "").localeCompare(a.name || "", "zh-CN", { numeric: true }));
  if (accountSort === "provider") {
    list.sort((a, b) => {
      const p1 = metaByKey[a.provider]?.name || a.provider || "";
      const p2 = metaByKey[b.provider]?.name || b.provider || "";
      return p1.localeCompare(p2, "zh-CN") || (a.name || "").localeCompare(b.name || "", "zh-CN", { numeric: true });
    });
  }
  return list;
}

function nsFallbackLabel(actualNs) {
  const first = String((actualNs || [])[0] || "").toLowerCase().replace(/\.$/, "");
  if (!first) return "";
  const parts = first.split(".");
  return parts.length >= 2 ? parts.slice(-2).join(".") : parts[0];
}

function zoneStatusBadge(zone) {
  const raw = String(zone.status || "").trim().toLowerCase();
  if (!raw || ["active", "enable", "enabled"].includes(raw)) return null;
  if (["disabled", "disable", "paused", "pause", "offline", "inactive", "moved", "deleted"].includes(raw)) {
    return <Badge variant="warning">已停用</Badge>;
  }
  if (["pending", "initializing", "process"].includes(raw)) {
    return <Badge variant="secondary">待生效</Badge>;
  }
  if (["locked", "lock"].includes(raw)) return <Badge variant="secondary">已锁定</Badge>;
  if (raw === "spam") return <Badge variant="error">已封禁</Badge>;
  if (raw === "expired" || raw === "expire") return <Badge variant="warning">已过期</Badge>;
  return null;
}

function ZoneBadge({ zone, info, status, metaByKey }) {
  const meta = metaByKey?.[zone.provider] || null;
  const access = String(zone.access_type || "").toUpperCase();
  const supportsCNAME = !!meta?.supports_cname;
  const supportsNS = !!meta?.supports_ns;
  const effectiveStatus = status || info?.status || "pending";
  const statusBadge = zoneStatusBadge(zone);
  const actualNS = (info?.actual_ns || []).slice(0, 2).join(", ");
  const cnameAccess = access === "CNAME" || (supportsCNAME && !supportsNS);
  if (cnameAccess) {
    return (
      <>
        <Badge variant="secondary" title={actualNS ? `实际权威 NS: ${actualNS}` : undefined}>CNAME</Badge>
        {statusBadge || <Badge variant="success">正常</Badge>}
      </>
    );
  }
  const nsTag = supportsCNAME && supportsNS
    ? <Badge variant="secondary" title={actualNS ? `实际权威 NS: ${actualNS}` : undefined}>NS</Badge>
    : null;
  if (!info || effectiveStatus === "pending") {
    return (
      <>
        {nsTag}
        {statusBadge}
        <Badge variant="secondary">检测中</Badge>
      </>
    );
  }
  if (effectiveStatus === "matched") {
    return (
      <>
        {nsTag}
        {statusBadge || <Badge variant="success">正常</Badge>}
      </>
    );
  }
  if (effectiveStatus === "mismatched") {
    const ns = (info.actual_ns || []).slice(0, 2).join(", ");
    const detected = info.detected_provider;
    const target =
      detected && detected !== "other"
        ? providerLabel(detected, metaByKey)
        : nsFallbackLabel(info.actual_ns);
    const expected = providerLabel(zone.provider, metaByKey) || zone.provider;
    return (
      <>
        {nsTag}
        {statusBadge}
        <span title={`实际权威 NS: ${ns || "-"}`}>
          <Badge variant="warning">未生效{target ? ` (${target})` : ""}</Badge>
        </span>
        <span className="zone-ns-hint" title={`实际权威 NS: ${ns || "-"}`}>
          请将 NS 修改为{expected}的 DNS 服务器
        </span>
      </>
    );
  }
  if (effectiveStatus === "query_failed") {
    return (
      <>
        {nsTag}
        {statusBadge}
        <span title={info.error_message || ""}>
          <Badge variant="error">检测失败</Badge>
        </span>
      </>
    );
  }
  return (
    <>
      {nsTag}
      {statusBadge}
      <Badge variant="secondary">未知</Badge>
    </>
  );
}

function AccountMenuItems({ acc, onEditAccount, onRefreshAccount, onTestAccount, onDeleteAccount, MenuItem, Separator }) {
  return (
    <>
      <MenuItem onClick={() => onEditAccount(acc)}>修改账号与配置</MenuItem>
      <MenuItem onClick={() => onRefreshAccount(acc)}>刷新此账号域名</MenuItem>
      <MenuItem onClick={() => onTestAccount(acc)}>测试凭据连通性</MenuItem>
      {Separator ? <Separator /> : <div className="kumo-menu-sep" />}
      <MenuItem danger onClick={() => onDeleteAccount(acc)}>移除此账号</MenuItem>
    </>
  );
}

export default function Sidebar({
  accounts,
  metaByKey,
  allMode,
  selectedAccountId,
  accountSort,
  groups,
  counts,
  selectedDomain,
  zoneFilter,
  zoneSort,
  pageSize,
  loadingZones,
  zonesError,
  nsRunning,
  onSelectAccount,
  onSortAccounts,
  onAddAccount,
  onEditAccount,
  onDeleteAccount,
  onTestAccount,
  onRefreshAccount,
  onFilterChange,
  onSortZones,
  onCheckNS,
  onRefreshZones,
  onSelectZone,
  onToggleHide,
}) {
  const [expandedId, setExpandedId] = useState(null);
  const [showMore, setShowMore] = useState(() => new Set());

  const sorted = useMemo(() => sortedAccounts(accounts, accountSort, metaByKey), [accounts, accountSort, metaByKey]);
  const accountSortLabel = (ACCOUNT_SORTS.find((x) => x[0] === accountSort) || ACCOUNT_SORTS[0])[1];
  const zoneSortLabel = (ZONE_SORTS.find((x) => x[0] === zoneSort) || ZONE_SORTS[0])[1];
  const totalVisible = groups.reduce((n, g) => n + g.rows.length, 0);

  const groupByAccount = useMemo(() => new Map(groups.map((g) => [g.account.id, g])), [groups]);
  const accountNameCounts = useMemo(() => {
    const counts = {};
    for (const acc of accounts || []) {
      const key = `${acc.provider}|${acc.name || ""}`;
      counts[key] = (counts[key] || 0) + 1;
    }
    return counts;
  }, [accounts]);

  const openAccount = (id) => {
    setExpandedId(id);
  };

  const toggleAccount = (id) => {
    setExpandedId((prev) => (prev === id ? null : id));
  };

  useEffect(() => {
    if (!allMode && selectedAccountId) openAccount(selectedAccountId);
  }, [allMode, selectedAccountId]);

  const handleAccountClick = (acc) => {
    const opening = expandedId !== acc.id;
    toggleAccount(acc.id);
    if (opening) onSelectAccount(acc);
  };

  const handleShowMore = (accId) => {
    setShowMore((prev) => {
      const next = new Set(prev);
      next.add(accId);
      return next;
    });
  };

  const filterTabs = [
    { value: "all", label: <span className="zone-tab-label">全部<span className="zone-tab-count">{counts.all}</span></span> },
    { value: "active", label: <span className="zone-tab-label">正常<span className="zone-tab-count">{counts.active}</span></span> },
    { value: "mismatch", label: <span className="zone-tab-label">未生效<span className="zone-tab-count">{counts.mismatch}</span></span> },
    { value: "hidden", label: <span className="zone-tab-label">已隐藏<span className="zone-tab-count">{counts.hidden}</span></span> },
  ];

  const hiddenEmptyTitle =
    zoneFilter === "hidden"
      ? "暂无已隐藏域名"
      : zoneFilter === "mismatch"
        ? "暂无未生效域名"
        : zoneFilter === "active"
          ? "暂无正常生效域名"
          : "暂无域名";

  return (
    <aside className="sidebar">
      <div className="side-head">
        <h2 className="side-title">云厂商账号</h2>
        <div className="side-actions">
          <Button
            variant="ghost"
            size="sm"
            shape="square"
            icon={<ArrowsDownUpIcon size={15} />}
            onClick={onSortAccounts}
            aria-label={`切换账号排序，当前 ${accountSortLabel}`}
            title={`切换账号排序，当前 ${accountSortLabel}`}
          />
          <Button
            variant="ghost"
            size="sm"
            shape="square"
            icon={<ArrowsDownUpIcon size={15} />}
            onClick={onSortZones}
            aria-label={`切换域名排序，当前 ${zoneSortLabel}`}
            title={`切换域名排序，当前 ${zoneSortLabel}`}
          />
          <Button
            variant="ghost"
            size="sm"
            shape="square"
            icon={<BroadcastIcon size={15} />}
            loading={nsRunning}
            onClick={onCheckNS}
            aria-label="重新检测全部域名权威 NS"
            title="重新检测全部域名权威 NS"
          />
          <Button
            variant="ghost"
            size="sm"
            shape="square"
            icon={<ArrowClockwiseIcon size={15} />}
            loading={loadingZones}
            onClick={onRefreshZones}
            aria-label="刷新域名列表"
            title="刷新域名列表"
          />
          <Button variant="ghost" size="sm" icon={<PlusIcon size={15} />} onClick={onAddAccount}>
            新增
          </Button>
        </div>
      </div>

      <Tabs
        className="zone-filter-tabs"
        variant="underline"
        tabs={filterTabs}
        value={zoneFilter}
        onValueChange={onFilterChange}
        aria-label="域名筛选"
      />

      <div className="scroll-list side-tree">
        {zonesError && <div className="zone-error">{zonesError}</div>}

        {accounts.length === 0 ? (
          <Empty
            size="sm"
            title="暂无账号"
            description="点击上方“新增”添加云厂商账号"
            contents={
              <Button variant="primary" size="sm" icon={<PlusIcon size={15} />} onClick={onAddAccount}>
                新增账号
              </Button>
            }
          />
        ) : (
          <>
            {loadingZones && totalVisible === 0 && (
              <div className="side-loading">
                <Loader size="sm" />
                <span>正在同步域名列表...</span>
              </div>
            )}

            {sorted.map((acc) => {
              const active = !allMode && selectedAccountId === acc.id;
              const group = groupByAccount.get(acc.id);
              const rows = group ? group.rows : [];
              const open = expandedId === acc.id;
              const providerName = metaByKey[acc.provider]?.name || acc.provider || "";
              const hint = acc.credential_hint || "";
              const sameNameCount = accountNameCounts[`${acc.provider}|${acc.name || ""}`] || 1;
              const subtitleParts = [providerName];
              if (hint) subtitleParts.push(hint);
              else if (sameNameCount > 1) subtitleParts.push(`#${String(acc.id || "").slice(-6)}`);
              const accountSubtitle = subtitleParts.filter(Boolean).join(" · ");
              const limit = pageSize > 0 ? pageSize : 0;
              const shown = limit > 0 && !showMore.has(acc.id) ? rows.slice(0, limit) : rows;
              return (
                <ContextMenu.Root key={acc.id}>
                  <ContextMenu.Trigger
                    className={`account-item ${active ? "active" : ""}`}
                    onClick={() => handleAccountClick(acc)}
                  >
                    <button
                      type="button"
                      className="tree-toggle"
                      onClick={(e) => {
                        e.stopPropagation();
                        toggleAccount(acc.id);
                      }}
                      aria-expanded={open}
                      aria-label={`${open ? "收起" : "展开"} ${acc.name} 的域名`}
                      title={open ? "收起域名" : "展开域名"}
                    >
                      <CaretRightIcon
                        size={13}
                        weight="bold"
                        className={open ? "tree-caret open" : "tree-caret"}
                      />
                    </button>
                    <div className="nav-left">
                      <ProviderLogo provider={acc.provider} size={18} />
                      <div className="account-text">
                        <span className="item-name" title={acc.name}>{acc.name}</span>
                        {accountSubtitle && <span className="account-sub" title={accountSubtitle}>{accountSubtitle}</span>}
                      </div>
                    </div>
                    <span className="nav-count">{rows.length}</span>
                    <div className="nav-actions" onClick={(e) => e.stopPropagation()}>
                      <DropdownMenu>
                        <DropdownMenu.Trigger
                          render={
                            <Button
                              variant="ghost"
                              size="sm"
                              shape="square"
                              icon={<DotsThreeIcon size={15} />}
                              aria-label={`更多操作 ${acc.name}`}
                            />
                          }
                        />
                        <DropdownMenu.Content>
                          <AccountMenuItems
                            acc={acc}
                            onEditAccount={onEditAccount}
                            onRefreshAccount={onRefreshAccount}
                            onTestAccount={onTestAccount}
                            onDeleteAccount={onDeleteAccount}
                            MenuItem={({ children, onClick, danger }) => (
                              <DropdownMenu.Item variant={danger ? "danger" : "default"} onClick={onClick}>
                                {children}
                              </DropdownMenu.Item>
                            )}
                            Separator={() => <DropdownMenu.Separator />}
                          />
                        </DropdownMenu.Content>
                      </DropdownMenu>
                    </div>
                  </ContextMenu.Trigger>
                  <ContextMenu.Portal>
                    <ContextMenu.Positioner className="z-50">
                      <ContextMenu.Popup className="kumo-menu">
                        <AccountMenuItems
                          acc={acc}
                          onEditAccount={onEditAccount}
                          onRefreshAccount={onRefreshAccount}
                          onTestAccount={onTestAccount}
                          onDeleteAccount={onDeleteAccount}
                          MenuItem={({ children, onClick, danger }) => (
                            <ContextMenu.Item
                              className={`kumo-menu-item ${danger ? "danger" : ""}`}
                              onClick={onClick}
                            >
                              {children}
                            </ContextMenu.Item>
                          )}
                          Separator={() => <ContextMenu.Separator className="kumo-menu-sep" />}
                        />
                      </ContextMenu.Popup>
                    </ContextMenu.Positioner>
                  </ContextMenu.Portal>

                  {open && (
                    <div className="zone-children">
                      {rows.length === 0 ? (
                        <div className="zone-empty">{hiddenEmptyTitle}</div>
                      ) : (
                        <>
                          {shown.map((row) => {
                            const z = row.zone;
                            const domainActive = selectedDomain === row.domainKey;
                            const hidden = z.is_hidden === true;
                            return (
                              <div
                                key={row.domainKey}
                                className={`zone-child ${domainActive ? "active" : ""}`}
                                role="button"
                                tabIndex={0}
                                aria-current={domainActive ? "true" : undefined}
                                onClick={() => onSelectZone(row)}
                                onKeyDown={(e) => {
                                  if (e.key === "Enter" || e.key === " ") {
                                    e.preventDefault();
                                    onSelectZone(row);
                                  }
                                }}
                              >
                                <div className="zone-row">
                                  <span className="zone-name" title={z.name}>{z.name}</span>
                                  <Button
                                    className={`zone-action ${hidden ? "" : "opacity-0"}`}
                                    variant="ghost"
                                    size="sm"
                                    shape="square"
                                    icon={hidden ? <EyeIcon size={15} /> : <EyeSlashIcon size={15} />}
                                    aria-label={hidden ? `恢复显示 ${z.name}` : `隐藏 ${z.name}`}
                                    title={hidden ? "恢复显示" : "隐藏此域名"}
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      onToggleHide(z, !hidden);
                                    }}
                                  />
                                </div>
                                <div className="zone-meta">
                                  <ZoneBadge zone={z} info={row.info} status={row.status} metaByKey={metaByKey} />
                                </div>
                              </div>
                            );
                          })}
                          {limit > 0 && rows.length > shown.length && (
                            <button
                              type="button"
                              className="zone-more"
                              onClick={() => handleShowMore(acc.id)}
                            >
                              加载更多 ({shown.length} / {rows.length})
                            </button>
                          )}
                        </>
                      )}
                    </div>
                  )}
                </ContextMenu.Root>
              );
            })}
          </>
        )}
      </div>
    </aside>
  );
}
