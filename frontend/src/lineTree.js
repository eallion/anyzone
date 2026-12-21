export function normalizeLineTree(nodes) {
  return (nodes || []).map((raw, idx) => {
    const id = raw?.id ?? "";
    const name = raw?.name || raw?.full_name || id;
    const key = raw?.key || id || `${name}#${idx}`;
    const node = {
      id,
      key,
      name,
      full_name: raw?.full_name || name,
      children: normalizeLineTree(raw?.children || []),
    };
    return node;
  });
}

export function findLinePath(nodes, id, trail = []) {
  for (const node of nodes || []) {
    const nextTrail = [...trail, node];
    if (node.id !== "" && node.id === id) return nextTrail;
    if (node.children?.length) {
      const found = findLinePath(node.children, id, nextTrail);
      if (found) return found;
    }
  }
  return null;
}

export function findLine(nodes, id) {
  const path = findLinePath(nodes, id);
  return path ? path[path.length - 1] : null;
}

export function linePathLabel(path) {
  if (!path || !path.length) return "";
  return path.map((node) => node.name).filter(Boolean).join(" / ");
}

export function filterLineTree(nodes, query) {
  const q = String(query || "").trim().toLowerCase();
  if (!q) return nodes || [];
  const out = [];
  for (const node of nodes || []) {
    const selfMatch = [node.name, node.full_name, node.id, node.key]
      .filter(Boolean)
      .some((value) => String(value).toLowerCase().includes(q));
    if (selfMatch) {
      out.push(node);
      continue;
    }
    const children = filterLineTree(node.children || [], q);
    if (children.length) {
      out.push({ ...node, children });
    }
  }
  return out;
}

export function firstLineId(nodes) {
  const list = nodes || [];
  for (const node of list) {
    if (node.id && /默认|default/i.test(`${node.name} ${node.id}`)) return node.id;
  }
  const walk = (items) => {
    for (const node of items || []) {
      if (node.id) return node.id;
      const child = walk(node.children || []);
      if (child) return child;
    }
    return "";
  };
  return walk(list);
}
