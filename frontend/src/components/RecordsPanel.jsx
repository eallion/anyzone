import React, { useMemo } from "react";
import {
  Badge,
  Button,
  Checkbox,
  ClipboardText,
  Empty,
  Input,
  Loader,
  Select,
  Table,
} from "@cloudflare/kumo";
import {
  ArrowClockwiseIcon,
  ArrowsLeftRightIcon,
  PencilSimpleIcon,
  PlusIcon,
  TrashIcon,
} from "@phosphor-icons/react";
import { notify } from "../toast.js";
import ProviderLogo from "./ProviderLogo.jsx";
import LineTreeSelect from "./LineTreeSelect.jsx";
import { recordKey } from "../utils.js";

function typeVariant(type) {
  const t = String(type || "").toUpperCase();
  if (t === "A" || t === "AAAA") return "info";
  if (t === "CNAME") return "success";
  if (t === "MX" || t === "TXT") return "warning";
  return "secondary";
}

export default function RecordsPanel({
  zone,
  meta,
  allMode,
  records,
  filteredRecords,
  typeOptions,
  typeFilter,
  onTypeFilterChange,
  lines,
  lineFilter,
  onLineFilterChange,
  query,
  onQueryChange,
  searchRef,
  loading,
  error,
  selectedKeys,
  onToggleSelect,
  onToggleSelectAll,
  onRefresh,
  onAdd,
  onMigrate,
  migrateDisabled,
  onEdit,
  onDelete,
  onBatchEdit,
  onBatchDelete,
}) {
  const typeItems = {
    __all__: "全部类型",
    ...Object.fromEntries(typeOptions.map((t) => [t, t])),
  };
  const supportsLines = !!meta?.supports_lines;
  const title = zone ? zone.name : "未选择域名";
  const countText = records.length === filteredRecords.length
    ? `${records.length} 条记录`
    : `${filteredRecords.length} / ${records.length} 条记录`;
  const selectedCount = selectedKeys?.size || 0;
  const filteredKeys = useMemo(
    () => filteredRecords.map((r) => recordKey(r)),
    [filteredRecords]
  );
  const allFilteredSelected =
    filteredKeys.length > 0 && filteredKeys.every((key) => selectedKeys?.has(key));
  const someFilteredSelected =
    !allFilteredSelected && filteredKeys.some((key) => selectedKeys?.has(key));
  const showLineFilter = supportsLines && (lines || []).length > 0;

  return (
    <main className="main">
      <div className="zone-header">
        <div className="zone-title-wrap">
          <h1 id="records-heading" className="zone-title" title={title}>{title}</h1>
          {zone && (
            <div className="zone-meta-inline">
              <Badge variant="secondary" className="shrink-0">
                <span className="inline-flex items-center gap-1.5">
                  <ProviderLogo provider={zone.provider} size={14} />
                  {meta?.name || zone.provider}
                </span>
              </Badge>
              {allMode && zone.account_name && (
                <span className="zone-account" title={zone.account_name}>{zone.account_name}</span>
              )}
              <span className="zone-count">{countText}</span>
            </div>
          )}
        </div>
        <div className="flex flex-none items-center gap-1.5">
          <Button
            variant="secondary"
            icon={<ArrowsLeftRightIcon size={15} />}
            onClick={onMigrate}
            disabled={!zone || migrateDisabled}
            title={migrateDisabled ? "当前没有同域名的其他厂商域名，请先在目标厂商添加域名" : "迁移解析记录"}
          >
            迁移
          </Button>
          <Button variant="secondary" icon={<ArrowClockwiseIcon size={15} />} onClick={onRefresh} disabled={!zone}>
            刷新
          </Button>
          <Button variant="primary" icon={<PlusIcon size={15} />} onClick={onAdd} disabled={!zone}>
            新增记录
          </Button>
        </div>
      </div>

      <div className="records-toolbar">
        <div className="min-w-0 flex-1">
          <Input
            ref={searchRef}
            size="base"
            type="search"
            aria-label="搜索解析记录"
            placeholder="搜索主机记录、记录值、备注..."
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            className="w-full text-sm"
            autoComplete="off"
            spellCheck={false}
          />
        </div>
        <Select
          aria-label="按解析类型筛选"
          size="base"
          className="w-[136px] shrink-0 text-sm"
          value={typeFilter || "__all__"}
          onValueChange={(v) => onTypeFilterChange(!v || v === "__all__" ? "" : v)}
          items={typeItems}
        />
        {showLineFilter && (
          <LineTreeSelect
            ariaLabel="按解析线路筛选"
            className="w-[184px] shrink-0"
            lines={lines}
            value={lineFilter}
            onChange={onLineFilterChange}
            emptyOptionLabel="全部线路"
            placeholder="筛选线路"
          />
        )}
      </div>

      <div className="batch-bar">
        <Checkbox
          aria-label="全选当前筛选结果"
          checked={allFilteredSelected}
          indeterminate={someFilteredSelected}
          disabled={!zone || filteredRecords.length === 0}
          onCheckedChange={(checked) => onToggleSelectAll(filteredKeys, !!checked)}
        />
        <span className="batch-bar-text">
          {selectedCount > 0
            ? `已选 ${selectedCount} 条`
            : `全选当前筛选结果（${filteredRecords.length} 条）`}
        </span>
        <div className="batch-bar-actions">
          <Button
            variant="secondary"
            size="sm"
            disabled={selectedCount === 0}
            onClick={onBatchEdit}
          >
            批量修改
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={selectedCount === 0}
            onClick={onBatchDelete}
          >
            批量删除
          </Button>
        </div>
      </div>

      <div className="table-wrap" role="region" aria-labelledby="records-heading" tabIndex={0}>
        <Table layout="fixed" className="dns-table" aria-label="解析记录列表">
          <colgroup>
            <col className="col-select" />
            <col className="col-type" />
            <col className="col-name" />
            <col className="col-content" />
            {supportsLines && <col className="col-line" />}
            <col className="col-ttl" />
            <col className="col-proxy" />
            <col className="col-comment" />
            <col className="col-actions" />
          </colgroup>
          <Table.Header variant="compact" sticky>
            <Table.Row>
              <Table.Head scope="col" className="col-select">
                <span className="sr-only">选择</span>
              </Table.Head>
              <Table.Head scope="col">类型</Table.Head>
              <Table.Head scope="col">主机记录</Table.Head>
              <Table.Head scope="col">记录值</Table.Head>
              {supportsLines && <Table.Head scope="col">线路</Table.Head>}
              <Table.Head scope="col">TTL</Table.Head>
              <Table.Head scope="col">代理</Table.Head>
              <Table.Head scope="col" className="col-comment-cell">备注</Table.Head>
              <Table.Head scope="col" className="text-right">操作</Table.Head>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {!zone ? (
              <Table.Row>
                <Table.Cell colSpan={supportsLines ? 9 : 8} className="empty-cell">
                  <Empty size="sm" title="未选择域名" description="展开左侧云厂商账号并选择域名查看解析记录" />
                </Table.Cell>
              </Table.Row>
            ) : loading ? (
              <Table.Row>
                <Table.Cell colSpan={supportsLines ? 9 : 8} className="empty-cell">
                  <div className="inline-flex items-center gap-2 text-sm text-kumo-subtle">
                    <Loader size="sm" />
                    正在加载解析记录...
                  </div>
                </Table.Cell>
              </Table.Row>
            ) : error ? (
              <Table.Row>
                <Table.Cell colSpan={supportsLines ? 9 : 8} className="empty-cell">
                  <div className="text-sm text-kumo-danger">加载失败：{error}</div>
                </Table.Cell>
              </Table.Row>
            ) : filteredRecords.length === 0 ? (
              <Table.Row>
                <Table.Cell colSpan={supportsLines ? 9 : 8} className="empty-cell">
                  <Empty
                    size="sm"
                    title={records.length ? "没有符合筛选条件的解析记录" : "暂无解析记录"}
                    description={records.length ? "请调整搜索关键字、解析类型或线路" : "点击右上角“新增记录”创建第一条解析"}
                  />
                </Table.Cell>
              </Table.Row>
            ) : (
              filteredRecords.map((r, idx) => {
                const type = String(r.type || "");
                const lineName = r.line_name || r.line || "-";
                const ttl = r.ttl === 1 ? "自动" : `${r.ttl}s`;
                const key = recordKey(r);
                const selected = selectedKeys?.has(key);
                return (
                  <Table.Row key={`${r.id || "rec"}-${idx}`} className={selected ? "row-selected" : ""}>
                    <Table.Cell className="col-select">
                      <Checkbox
                        aria-label={`选择 ${r.name} ${type} 记录`}
                        checked={!!selected}
                        onCheckedChange={(checked) => onToggleSelect(key, !!checked)}
                      />
                    </Table.Cell>
                    <Table.Cell>
                      <Badge variant={typeVariant(type)} className="font-mono text-[10px]">{type}</Badge>
                    </Table.Cell>
                    <Table.Cell>
                      <span className="ellipsis mono" title={r.name}>{r.name}</span>
                    </Table.Cell>
                    <Table.Cell>
                      <div className="dns-value-cell" title={r.content ?? ""}>
                        <ClipboardText
                          size="sm"
                          text={String(r.content ?? "")}
                          className="dns-value-clip"
                          labels={{
                            copyAction: `复制 ${r.name} 的记录值`,
                            copied: "已复制",
                          }}
                          onCopy={() => notify("已复制记录值", "success")}
                        />
                      </div>
                    </Table.Cell>
                    {supportsLines && (
                      <Table.Cell>
                        <span className="ellipsis text-xs text-kumo-subtle" title={lineName}>{lineName}</span>
                      </Table.Cell>
                    )}
                    <Table.Cell>
                      <span className="mono whitespace-nowrap">{ttl}</span>
                    </Table.Cell>
                    <Table.Cell>
                      {r.proxied === true ? (
                        <Badge variant="warning">已开启</Badge>
                      ) : r.proxied === false ? (
                        <span className="text-xs text-kumo-subtle">仅 DNS</span>
                      ) : (
                        <span className="text-xs text-kumo-subtle">-</span>
                      )}
                    </Table.Cell>
                    <Table.Cell className="col-comment-cell">
                      <span className="ellipsis" title={r.comment || ""}>{r.comment || "-"}</span>
                    </Table.Cell>
                    <Table.Cell>
                      <div className="row-actions">
                        <Button
                          variant="ghost"
                          size="sm"
                          shape="square"
                          icon={<PencilSimpleIcon size={15} />}
                          aria-label={`编辑 ${r.name}`}
                          title="编辑"
                          onClick={() => onEdit(r)}
                        />
                        <Button
                          variant="ghost"
                          size="sm"
                          shape="square"
                          icon={<TrashIcon size={15} />}
                          aria-label={`删除 ${r.name}`}
                          title="删除"
                          onClick={() => onDelete(r)}
                        />
                      </div>
                    </Table.Cell>
                  </Table.Row>
                );
              })
            )}
          </Table.Body>
        </Table>
      </div>
    </main>
  );
}
