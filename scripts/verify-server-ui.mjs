#!/usr/bin/env node
import { spawn } from "node:child_process";
import fs from "node:fs/promises";
import { existsSync } from "node:fs";
import http from "node:http";
import net from "node:net";
import path from "node:path";
import os from "node:os";

const BASE_URL = (process.env.BASE_URL || "http://127.0.0.1:8080").replace(/\/+$/, "");
const CHROME_BIN = process.env.CHROME_BIN || "google-chrome";
const DOWNLOAD_DIR = process.env.DOWNLOAD_DIR || path.join(os.tmpdir(), "anyzone-e2e-downloads");
const INITIAL_MODE = process.env.INITIAL_MODE === "unlock" ? "unlock" : "setup";
const TEST_PIN = "246810";
const PROFILE_DIR = `/tmp/opencode/anyzone-e2e-${process.pid}-${Date.now()}`;
const CDP_TIMEOUT_MS = 15000;
const assertions = [];

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function record(name, pass = true) {
  assertions.push({ name, pass });
  if (!pass) throw new Error(`assertion failed: ${name}`);
}

function assert(condition, message) {
  if (!condition) throw new Error(message);
}

function getFreePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });
}

async function fetchJson(url) {
  return new Promise((resolve, reject) => {
    const req = http.get(url, (res) => {
      let body = "";
      res.setEncoding("utf8");
      res.on("data", (chunk) => (body += chunk));
      res.on("end", () => {
        if (res.statusCode !== 200) {
          reject(new Error(`GET ${url} returned ${res.statusCode}: ${body}`));
          return;
        }
        try {
          resolve(JSON.parse(body));
        } catch (err) {
          reject(new Error(`invalid JSON from ${url}: ${err.message}`));
        }
      });
    });
    req.on("error", reject);
    req.setTimeout(2000, () => req.destroy(new Error(`timeout fetching ${url}`)));
  });
}

async function waitForChromeTarget(port) {
  const deadline = Date.now() + 15000;
  let lastError = null;
  while (Date.now() < deadline) {
    try {
      const targets = await fetchJson(`http://127.0.0.1:${port}/json/list`);
      const page = targets.find((target) => target.type === "page" && target.webSocketDebuggerUrl);
      if (page) return page.webSocketDebuggerUrl;
    } catch (err) {
      lastError = err;
    }
    await sleep(150);
  }
  throw new Error(`Chrome DevTools endpoint did not become ready: ${lastError?.message || "no page target"}`);
}

function createCDPClient(wsUrl) {
  const ws = new WebSocket(wsUrl);
  const pending = new Map();
  const listeners = new Map();
  let nextId = 1;
  let closed = false;
  const opened = new Promise((resolve, reject) => {
    ws.addEventListener("open", () => resolve(), { once: true });
    ws.addEventListener("error", (event) => reject(new Error(`CDP WebSocket error: ${event.message || "unknown"}`)), { once: true });
  });
  ws.addEventListener("message", (event) => {
    let message;
    try {
      message = JSON.parse(typeof event.data === "string" ? event.data : Buffer.from(event.data).toString("utf8"));
    } catch (err) {
      return;
    }
    if (message.id) {
      const entry = pending.get(message.id);
      if (!entry) return;
      pending.delete(message.id);
      clearTimeout(entry.timer);
      if (message.error) entry.reject(new Error(`${entry.method}: ${message.error.message || JSON.stringify(message.error)}`));
      else entry.resolve(message.result);
      return;
    }
    if (message.method) {
      const handlers = listeners.get(message.method);
      if (handlers) for (const handler of handlers) handler(message.params || {});
    }
  });
  ws.addEventListener("close", () => {
    closed = true;
    for (const entry of pending.values()) {
      clearTimeout(entry.timer);
      entry.reject(new Error(`CDP connection closed while waiting for ${entry.method}`));
    }
    pending.clear();
  });

  function on(method, handler) {
    if (!listeners.has(method)) listeners.set(method, new Set());
    listeners.get(method).add(handler);
  }

  async function send(method, params = {}, timeoutMs = CDP_TIMEOUT_MS) {
    await opened;
    if (closed) throw new Error(`CDP connection is closed (${method})`);
    return new Promise((resolve, reject) => {
      const id = nextId++;
      const timer = setTimeout(() => {
        pending.delete(id);
        reject(new Error(`CDP command timed out after ${timeoutMs}ms: ${method}`));
      }, timeoutMs);
      pending.set(id, { resolve, reject, timer, method });
      ws.send(JSON.stringify({ id, method, params }));
    });
  }

  async function close() {
    for (const entry of pending.values()) {
      clearTimeout(entry.timer);
      entry.reject(new Error(`CDP connection closing`));
    }
    pending.clear();
    if (ws.readyState === WebSocket.CONNECTING || ws.readyState === WebSocket.OPEN) {
      try {
        ws.close();
      } catch (err) {
        // ignore close failures
      }
    }
  }

  return { send, on, close };
}

async function main() {
  await fs.mkdir("/tmp/opencode", { recursive: true });
  await fs.mkdir(DOWNLOAD_DIR, { recursive: true });
  await fs.rm(PROFILE_DIR, { recursive: true, force: true });
  const exportedPath = path.join(DOWNLOAD_DIR, "anyzone-backup.json");
  await fs.rm(exportedPath, { force: true });

  const port = await getFreePort();
  const chrome = spawn(CHROME_BIN, [
    "--headless=new",
    "--no-sandbox",
    "--disable-gpu",
    "--hide-scrollbars",
    "--remote-allow-origins=*",
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-background-networking",
    `--remote-debugging-port=${port}`,
    `--user-data-dir=${PROFILE_DIR}`,
    "--window-size=1200,800",
    "about:blank",
  ], { stdio: ["ignore", "pipe", "pipe"] });
  let chromeStderr = "";
  chrome.stderr.on("data", (chunk) => {
    if (chromeStderr.length < 8000) chromeStderr += chunk.toString();
  });

  let client = null;
  let chromeExited = false;
  let resolveChromeExit;
  const chromeExitPromise = new Promise((resolve) => {
    resolveChromeExit = resolve;
  });
  chrome.once("exit", () => {
    chromeExited = true;
    resolveChromeExit();
  });
  const pageErrors = [];

  try {
    const wsUrl = await waitForChromeTarget(port);
    client = createCDPClient(wsUrl);
    await client.send("Page.enable");
    await client.send("Runtime.enable");
    await client.send("Network.enable");
    await client.send("DOM.enable");

    client.on("Runtime.exceptionThrown", (params) => {
      const details = params.exceptionDetails || {};
      const text = details.exception?.description || details.text || "unknown exception";
      pageErrors.push(`exception: ${text}`);
    });
    client.on("Runtime.consoleAPICalled", (params) => {
      if (params.type === "error" || params.type === "assert") {
        const text = (params.args || [])
          .map((arg) => arg.value ?? arg.description ?? "")
          .join(" ");
        pageErrors.push(`console.${params.type}: ${text}`);
      }
    });
    async function evaluate(expression) {
      const result = await client.send("Runtime.evaluate", {
        expression,
        awaitPromise: true,
        returnByValue: true,
      });
      if (result.exceptionDetails) {
        const details = result.exceptionDetails;
        const text = details.exception?.description || details.text || "evaluate failed";
        throw new Error(`Runtime.evaluate failed: ${text}`);
      }
      return result.result?.value;
    }

    async function waitFor(expression, description, timeoutMs = 10000) {
      const deadline = Date.now() + timeoutMs;
      let lastError = null;
      while (Date.now() < deadline) {
        try {
          if (await evaluate(`Boolean(${expression})`)) return;
        } catch (err) {
          lastError = err;
        }
        await sleep(120);
      }
      throw new Error(`timed out waiting for ${description}${lastError ? `: ${lastError.message}` : ""}`);
    }

    async function clickText(text) {
      const clicked = await evaluate(`(() => {
        const wanted = ${JSON.stringify(text)};
        const candidates = Array.from(document.querySelectorAll('button, [role="button"], a'));
        const el = candidates.find((node) => {
          if (!node.textContent || node.textContent.replace(/\\s+/g, " ").trim() !== wanted) return false;
          if (node.disabled || node.getAttribute("aria-disabled") === "true") return false;
          const rect = node.getBoundingClientRect();
          const style = getComputedStyle(node);
          return rect.width > 0 && rect.height > 0 && style.visibility !== "hidden" && style.display !== "none";
        });
        if (!el) return { ok: false, visible: candidates.filter((n) => n.getBoundingClientRect().width > 0).map((n) => (n.textContent || "").trim()).filter(Boolean) };
        el.scrollIntoView({ block: "center", inline: "center" });
        el.click();
        return { ok: true };
      })()`);
      if (!clicked || !clicked.ok) {
        throw new Error(`clickable text not found: ${text}; visible buttons: ${JSON.stringify(clicked?.visible || [])}`);
      }
    }

    async function enterPinAndSubmit(expectedHeading) {
      await waitFor(
        `document.querySelector('h1')?.textContent.trim() === ${JSON.stringify(expectedHeading)} && !!document.querySelector('input[type="password"]')`,
        `PIN screen heading "${expectedHeading}"`
      );
      const filled = await evaluate(`(() => {
        const input = document.querySelector('input[type="password"]');
        if (!input) return false;
        const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set;
        setter.call(input, ${JSON.stringify(TEST_PIN)});
        input.dispatchEvent(new Event("input", { bubbles: true }));
        return input.value === ${JSON.stringify(TEST_PIN)};
      })()`);
      assert(filled === true, "failed to fill PIN input with native value setter");
      await sleep(80);
      await clickText(expectedHeading === "初始化安全 PIN 码" ? "确认并初始化" : "解锁");
    }

    async function waitForSettingsClosed() {
      await waitFor(`document.querySelectorAll('.settings-section').length === 0`, "settings dialog to close");
    }

    // Force the clipboard API to be unavailable so main.jsx installs its execCommand fallback.
    await client.send("Page.addScriptToEvaluateOnNewDocument", {
      source: `Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true });`,
    });

    // 1. Navigate and wait for PIN screen.
    await client.send("Page.navigate", { url: BASE_URL });
    await sleep(150);
    if (INITIAL_MODE === "setup") {
      await waitFor(
        `document.querySelector('h1')?.textContent.trim() === '初始化安全 PIN 码'`,
        "initial PIN setup screen"
      );
      const isSetupHeading = await evaluate(`document.querySelector('h1')?.textContent.trim() === '初始化安全 PIN 码'`);
      assert(isSetupHeading, "expected setup PIN page on a fresh instance");
      record("initial-setup-screen");
      await enterPinAndSubmit("初始化安全 PIN 码");
    } else {
      await waitFor(
        `document.querySelector('h1')?.textContent.trim() === '安全验证'`,
        "PIN unlock screen after restart"
      );
      const notSetup = await evaluate(`document.querySelector('h1')?.textContent.trim() !== '初始化安全 PIN 码'`);
      assert(notSetup, "restart should not show setup screen");
      record("restart-unlock-screen");
      await enterPinAndSubmit("安全验证");
    }
    await waitFor(`!!document.querySelector('.app-shell')`, "app shell after PIN entry", 12000);
    record("unlock-to-app-shell");

    // 2. Settings dialog layout.
    await clickText("设置");
    await waitFor(`document.querySelectorAll('.settings-section').length === 5`, "five settings sections");
    const layout = await evaluate(`(() => {
      const sections = Array.from(document.querySelectorAll('.settings-section'));
      const rects = sections.map((el) => {
        const r = el.getBoundingClientRect();
        return { x: r.x, width: r.width, y: r.y, scrollWidth: el.scrollWidth, clientWidth: el.clientWidth };
      });
      const dialog = document.querySelector('.settings-dialog');
      const dialogRect = dialog ? dialog.getBoundingClientRect() : null;
      const roleDialog = document.querySelector('[role="dialog"]');
      const roleRect = roleDialog ? roleDialog.getBoundingClientRect() : null;
      return {
        count: sections.length,
        rects,
        dialogScrollWidth: roleDialog ? roleDialog.scrollWidth : (dialog ? dialog.scrollWidth : 0),
        dialogClientWidth: roleDialog ? roleDialog.clientWidth : (dialog ? dialog.clientWidth : 0),
        dialogRectWidth: dialogRect ? dialogRect.width : 0,
        roleRectWidth: roleRect ? roleRect.width : 0,
        docScrollWidth: document.documentElement.scrollWidth,
        docClientWidth: document.documentElement.clientWidth,
      };
    })()`);
    assert(layout.count === 5, `expected 5 settings sections, got ${layout.count}`);
    const baseX = layout.rects[0].x;
    const baseW = layout.rects[0].width;
    for (let i = 1; i < layout.rects.length; i += 1) {
      const r = layout.rects[i];
      assert(Math.abs(r.x - baseX) <= 1, `settings section ${i} x differs: ${r.x} vs ${baseX}`);
      assert(Math.abs(r.width - baseW) <= 1, `settings section ${i} width differs: ${r.width} vs ${baseW}`);
      assert(r.y > layout.rects[i - 1].y, `settings section ${i} is not stacked below previous`);
    }
    assert(layout.dialogScrollWidth <= layout.dialogClientWidth + 1, `settings dialog has horizontal scroll: ${layout.dialogScrollWidth} > ${layout.dialogClientWidth}`);
    record("settings-dialog-single-column-no-horizontal-scroll");
    await clickText("取消");
    await waitForSettingsClosed();

    // 3. Export config via browser download.
    await client.send("Browser.setDownloadBehavior", {
      behavior: "allow",
      downloadPath: DOWNLOAD_DIR,
      eventsEnabled: true,
    });
    await clickText("设置");
    await waitFor(`document.querySelectorAll('.settings-section').length === 5`, "settings sections before export");
    await clickText("导出配置");
    const exportDeadline = Date.now() + 5000;
    let exported = null;
    let lastSize = -1;
    while (Date.now() < exportDeadline) {
      try {
        const stat = await fs.stat(exportedPath);
        if (stat.size > 0 && stat.size === lastSize) {
          exported = await fs.readFile(exportedPath, "utf8");
          break;
        }
        lastSize = stat.size;
      } catch (err) {
        lastSize = -1;
      }
      await sleep(100);
    }
    assert(exported !== null, `exported file not found or unstable: ${exportedPath}`);
    const parsedExport = JSON.parse(exported);
    assert(parsedExport && typeof parsedExport === "object", "exported config must be a JSON object");
    assert(Object.prototype.hasOwnProperty.call(parsedExport, "settings"), "exported config lacks settings");
    assert(Object.prototype.hasOwnProperty.call(parsedExport, "accounts"), "exported config lacks accounts");
    record("export-config-download");
    await clickText("取消");
    await waitForSettingsClosed();

    // 4. Import config through the file input mounted by api.js.
    await clickText("设置");
    await waitFor(`document.querySelectorAll('.settings-section').length === 5`, "settings sections before import");
    await clickText("导入配置");
    await waitFor(`Array.from(document.querySelectorAll('button')).some((b) => b.textContent.replace(/\\s+/g, " ").trim() === '选择文件并导入' && b.getBoundingClientRect().width > 0)`, "import confirmation dialog");
    await clickText("选择文件并导入");
    await waitFor(`!!document.querySelector('input[type="file"]')`, "dynamic file input for import", 5000);
    const doc = await client.send("DOM.getDocument", { depth: 1 });
    const found = await client.send("DOM.querySelectorAll", {
      nodeId: doc.root.nodeId,
      selector: 'input[type="file"]',
    });
    assert(found.nodeIds.length > 0, "file input node not found via DOM.querySelectorAll");
    await client.send("DOM.setFileInputFiles", {
      files: [exportedPath],
      nodeId: found.nodeIds[found.nodeIds.length - 1],
    });
    await waitFor(
      `document.querySelector('h1')?.textContent.trim() === '安全验证' && !!document.querySelector('input[type="password"]')`,
      "unlock screen after import",
      10000
    );
    await waitFor(
      `document.body.innerText.includes('配置导入成功')`,
      "import success toast",
      5000
    );
    record("import-config-locks-and-toasts");
    await enterPinAndSubmit("安全验证");
    await waitFor(`!!document.querySelector('.app-shell')`, "app shell after import unlock", 12000);
    record("import-config-unlock-with-original-pin");

    // App-shell viewport checks before clearing the session cookie.
    for (const size of [{ width: 1200, height: 800 }, { width: 960, height: 640 }]) {
      await client.send("Emulation.setDeviceMetricsOverride", {
        width: size.width,
        height: size.height,
        deviceScaleFactor: 1,
        mobile: false,
      });
      await sleep(250);
      const noOverflow = await evaluate(`document.documentElement.scrollWidth === document.documentElement.clientWidth`);
      assert(noOverflow, `app shell overflows horizontally at ${size.width}x${size.height}`);
    }
    record("app-shell-no-horizontal-overflow");

    // 5. Clear cookie and trigger a protected RPC to verify 401 session expiry handling.
    await client.send("Network.clearBrowserCookies");
    await clickText("设置");
    await waitFor(`document.querySelectorAll('.settings-section').length === 5`, "settings sections before 401 save");
    await clickText("保存设置");
    await waitFor(
      `document.querySelector('h1')?.textContent.trim() === '安全验证' && !!document.querySelector('input[type="password"]')`,
      "PIN screen after 401 session expiry",
      5000
    );
    const stillNoShell = await evaluate(`!document.querySelector('.app-shell')`);
    assert(stillNoShell, "app shell must be removed after 401 session expiry");
    record("401-session-expiry-returns-to-unlock");

    // 6. Transport markers, final viewport checks and error collection.
    const transport = await evaluate(`({
      noWailsGo: typeof window.go === 'undefined',
      transport: window.__ANYZONE_TRANSPORT__,
    })`);
    assert(transport.noWailsGo === true, "window.go must not exist in HTTP mode");
    assert(transport.transport === "http", `expected __ANYZONE_TRANSPORT__ === "http", got ${JSON.stringify(transport.transport)}`);
    record("no-wails-runtime-and-http-transport-marker");

    const clipboard = await evaluate(`(async () => {
      const originalExecCommand = document.execCommand.bind(document);
      const before = document.querySelectorAll("textarea").length;
      let command = null;
      document.execCommand = (cmd) => {
        command = cmd;
        return true;
      };
      try {
        if (!navigator.clipboard || typeof navigator.clipboard.writeText !== "function") {
          return { hasClipboard: false };
        }
        await navigator.clipboard.writeText("anyzone-clipboard-fallback");
      } finally {
        document.execCommand = originalExecCommand;
      }
      return {
        hasClipboard: true,
        command,
        before,
        after: document.querySelectorAll("textarea").length,
      };
    })()`);
    assert(clipboard?.hasClipboard === true, "clipboard fallback was not installed when navigator.clipboard is missing");
    assert(clipboard.command === "copy", `expected execCommand("copy") fallback, got ${JSON.stringify(clipboard.command)}`);
    assert(clipboard.after === clipboard.before, "clipboard fallback must remove its temporary textarea");
    record("clipboard-exec-command-fallback");

    for (const size of [{ width: 1200, height: 800 }, { width: 960, height: 640 }]) {
      await client.send("Emulation.setDeviceMetricsOverride", {
        width: size.width,
        height: size.height,
        deviceScaleFactor: 1,
        mobile: false,
      });
      await sleep(250);
      const noOverflow = await evaluate(`document.documentElement.scrollWidth === document.documentElement.clientWidth`);
      assert(noOverflow, `document overflows horizontally at ${size.width}x${size.height}`);
    }
    record("viewport-1200x800-and-960x640-no-horizontal-overflow");

    await sleep(200);
    assert(pageErrors.length === 0, `page errors detected: ${JSON.stringify(pageErrors)}`);
    record("no-page-errors");
    assert(!chromeExited, `Chrome exited unexpectedly: ${chromeStderr}`);

    const summary = {
      baseUrl: BASE_URL,
      initialMode: INITIAL_MODE,
      downloadPath: exportedPath,
      assertions,
      pass: true,
    };
    console.log(JSON.stringify(summary, null, 2));
  } finally {
    if (client) {
      try {
        await client.send("Browser.close", {}, 3000).catch(() => {});
      } catch (err) {
        // ignore
      }
      await client.close();
    }
    if (chrome.exitCode === null) {
      const exitedAfterClose = await Promise.race([
        chromeExitPromise.then(() => true),
        sleep(1500).then(() => false),
      ]);
      if (!exitedAfterClose && chrome.exitCode === null) {
        try {
          chrome.kill("SIGTERM");
        } catch (err) {
          // ignore
        }
        const terminated = await Promise.race([
          chromeExitPromise.then(() => true),
          sleep(3000).then(() => false),
        ]);
        if (!terminated && chrome.exitCode === null) {
          try {
            chrome.kill("SIGKILL");
          } catch (err) {
            // ignore
          }
          await Promise.race([chromeExitPromise, sleep(1000)]);
        }
      }
    }
    await fs.rm(PROFILE_DIR, { recursive: true, force: true }).catch(() => {});
  }
}

main().catch((err) => {
  console.error(`E2E failed: ${err?.stack || err}`);
  process.exitCode = 1;
});
