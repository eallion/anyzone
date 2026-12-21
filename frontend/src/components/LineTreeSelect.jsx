import React, { useMemo, useState } from "react";
import { Input, Popover } from "@cloudflare/kumo";
import {
  CaretDownIcon,
  CaretRightIcon,
  CheckIcon,
} from "@phosphor-icons/react";
import {
  filterLineTree,
  findLinePath,
  linePathLabel,
  normalizeLineTree,
} from "../lineTree.js";

export default function LineTreeSelect({
  lines,
  value,
  onChange,
  placeholder = "请选择线路",
  emptyOptionLabel,
  label,
  ariaLabel,
  className = "",
  disabled = false,
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [expanded, setExpanded] = useState(() => new Set());

  const tree = useMemo(() => normalizeLineTree(lines), [lines]);
  const selectedPath = useMemo(() => findLinePath(tree, value) || [], [tree, value]);
  const selectedLabel = selectedPath.length
    ? linePathLabel(selectedPath)
    : value === "" && emptyOptionLabel
      ? emptyOptionLabel
      : "";
  const filteredTree = useMemo(() => filterLineTree(tree, query), [tree, query]);
  const searching = !!query.trim();

  const handleOpenChange = (next) => {
    setOpen(next);
    if (next) {
      setQuery("");
      const path = findLinePath(tree, value) || [];
      const nextExpanded = new Set();
      for (let i = 0; i < path.length - 1; i += 1) {
        nextExpanded.add(path[i].key);
      }
      setExpanded(nextExpanded);
    }
  };

  const toggleKey = (key) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const choose = (id) => {
    onChange(id);
    setOpen(false);
    setQuery("");
  };

  const renderNodes = (nodes, depth) => {
    return nodes.map((node) => {
      const hasChildren = !!(node.children && node.children.length);
      const isExpanded = searching || expanded.has(node.key);
      const selected = node.id !== "" && node.id === value;
      const selectable = node.id !== "";
      const handleLabel = () => {
        if (selectable) {
          choose(node.id);
        } else if (hasChildren) {
          toggleKey(node.key);
        }
      };
      return (
        <React.Fragment key={node.key}>
          <div
            className="line-tree-row"
            style={{ paddingLeft: `${6 + depth * 14}px` }}
            role="treeitem"
            aria-expanded={hasChildren ? isExpanded : undefined}
          >
            {hasChildren ? (
              <button
                type="button"
                className="line-tree-caret-btn"
                disabled={searching}
                aria-label={`${isExpanded ? "收起" : "展开"} ${node.name}`}
                title={isExpanded ? "收起" : "展开"}
                onClick={(e) => {
                  e.stopPropagation();
                  if (!searching) toggleKey(node.key);
                }}
              >
                <CaretRightIcon
                  size={12}
                  weight="bold"
                  className={`line-tree-caret ${isExpanded ? "open" : ""}`}
                />
              </button>
            ) : (
              <span className="line-tree-caret-spacer" aria-hidden="true" />
            )}
            <button
              type="button"
              className={`line-tree-option ${selected ? "selected" : ""} ${selectable ? "" : "group"}`}
              title={node.full_name || node.name}
              onClick={handleLabel}
            >
              <span className="line-tree-option-label">{node.name}</span>
              {selected && (
                <CheckIcon size={13} weight="bold" className="line-tree-check" />
              )}
            </button>
          </div>
          {hasChildren && isExpanded && renderNodes(node.children, depth + 1)}
        </React.Fragment>
      );
    });
  };

  const hasResults = filteredTree.length > 0;

  return (
    <div className={`line-tree-select min-w-0 ${className}`.trim()}>
      {label && <span className="line-field-label">{label}</span>}
      <Popover.Root open={open} onOpenChange={handleOpenChange}>
        <Popover.Trigger
          disabled={disabled}
          render={
            <button
              type="button"
              className="line-tree-trigger"
              disabled={disabled}
              aria-label={ariaLabel || (typeof label === "string" ? label : undefined)}
              aria-haspopup="dialog"
              aria-expanded={open}
              title={selectedLabel || placeholder}
            >
              <span
                className={`line-tree-trigger-value ${selectedLabel ? "" : "placeholder"}`}
              >
                {selectedLabel || placeholder}
              </span>
              <CaretDownIcon size={14} className="line-tree-trigger-icon" />
            </button>
          }
        />
        <Popover.Portal>
          <Popover.Positioner
            side="bottom"
            align="start"
            sideOffset={6}
            className="z-[80]"
          >
            <Popover.Popup className="line-tree-popup">
              <div className="line-tree-search">
                <Input
                  size="base"
                  type="search"
                  aria-label="搜索线路"
                  placeholder="搜索线路..."
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  className="w-full text-sm"
                  autoComplete="off"
                  spellCheck={false}
                  autoFocus
                />
              </div>
              <div className="line-tree-list" role="tree" aria-label="解析线路">
                {emptyOptionLabel && !searching && (
                  <div className="line-tree-row" style={{ paddingLeft: "6px" }}>
                    <span className="line-tree-caret-spacer" aria-hidden="true" />
                    <button
                      type="button"
                      className={`line-tree-option ${value === "" ? "selected" : ""}`}
                      onClick={() => choose("")}
                    >
                      <span className="line-tree-option-label">{emptyOptionLabel}</span>
                      {value === "" && (
                        <CheckIcon size={13} weight="bold" className="line-tree-check" />
                      )}
                    </button>
                  </div>
                )}
                {hasResults ? (
                  renderNodes(filteredTree, 0)
                ) : (
                  <div className="line-tree-empty">没有匹配的线路</div>
                )}
              </div>
            </Popover.Popup>
          </Popover.Positioner>
        </Popover.Portal>
      </Popover.Root>
    </div>
  );
}
