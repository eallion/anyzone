#!/usr/bin/env node
// 采集 AnyZone 桌面端冷启动与空闲资源数据；仅使用 Node 内置模块。
import { spawn, execFile, execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const DEFAULT_RUNS = 20;
const DEFAULT_IDLE_SECONDS = 60;
const DEFAULT_SETTLE_SECONDS = 30;
const DEFAULT_STARTUP_TIMEOUT = 20;
const MARKER_NAMES = new Set([
  "process_start",
  "ui_ready",
  "domain_click",
  "records_loaded",
  "filter_change",
  "table_painted",
  "line_tree_open",
]);

function parseArgs(argv) {
  const args = {
    binary: "",
    out: "",
    runs: DEFAULT_RUNS,
    idleSeconds: DEFAULT_IDLE_SECONDS,
    settleSeconds: DEFAULT_SETTLE_SECONDS,
    startupTimeout: DEFAULT_STARTUP_TIMEOUT,
    skipStartup: false,
    skipIdle: false,
    nativeInteractions: false,
  };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    const next = () => {
      if (i + 1 >= argv.length) throw new Error(`missing value for ${arg}`);
      return argv[++i];
    };
    if (arg === "--binary") args.binary = next();
    else if (arg === "--out") args.out = next();
    else if (arg === "--runs") args.runs = Number.parseInt(next(), 10);
    else if (arg === "--idle-seconds") args.idleSeconds = Number.parseFloat(next());
    else if (arg === "--settle-seconds") args.settleSeconds = Number.parseFloat(next());
    else if (arg === "--startup-timeout") args.startupTimeout = Number.parseFloat(next());
    else if (arg === "--skip-startup") args.skipStartup = true;
    else if (arg === "--skip-idle") args.skipIdle = true;
    else if (arg === "--native-interactions") args.nativeInteractions = true;
    else if (arg === "--help" || arg === "-h") {
      console.log(
        "Usage: node scripts/measure-desktop.mjs --binary <path> [--out <json>] [--runs 20] [--idle-seconds 60] [--settle-seconds 30] [--skip-startup] [--skip-idle] [--native-interactions]"
      );
      process.exit(0);
    } else {
      throw new Error(`unknown argument: ${arg}`);
    }
  }
  if (!args.binary) throw new Error("--binary is required");
  if (!Number.isFinite(args.runs) || args.runs < 1) throw new Error("--runs must be >= 1");
  if (!Number.isFinite(args.idleSeconds) || args.idleSeconds < 0) throw new Error("--idle-seconds must be >= 0");
  if (!Number.isFinite(args.settleSeconds) || args.settleSeconds < 0) throw new Error("--settle-seconds must be >= 0");
  return args;
}

function percentile(values, p) {
  if (!values.length) return null;
  const sorted = [...values].sort((a, b) => a - b);
  const idx = (sorted.length - 1) * p;
  const lo = Math.floor(idx);
  const hi = Math.ceil(idx);
  if (lo === hi) return sorted[lo];
  return sorted[lo] + (sorted[hi] - sorted[lo]) * (idx - lo);
}

function summarize(values) {
  if (!values.length) return { count: 0, mean: null, p50: null, p95: null, min: null, max: null };
  const sum = values.reduce((a, b) => a + b, 0);
  return {
    count: values.length,
    mean: sum / values.length,
    p50: percentile(values, 0.5),
    p95: percentile(values, 0.95),
    min: Math.min(...values),
    max: Math.max(...values),
  };
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

let cachedClockTicks = 0;
function linuxClockTicks() {
  if (cachedClockTicks > 0) return cachedClockTicks;
  try {
    const out = execFileSync("getconf", ["CLK_TCK"], { encoding: "utf8" }).trim();
    const n = Number.parseFloat(out);
    if (Number.isFinite(n) && n > 0) cachedClockTicks = n;
  } catch {
    // fall through
  }
  if (!cachedClockTicks) cachedClockTicks = 100;
  return cachedClockTicks;
}

function readLinuxProcTable() {
  const table = new Map();
  let entries = [];
  try {
    entries = fs.readdirSync("/proc");
  } catch {
    return table;
  }
  for (const name of entries) {
    if (!/^\d+$/.test(name)) continue;
    const pid = Number(name);
    try {
      const raw = fs.readFileSync(`/proc/${pid}/stat`, "utf8");
      const close = raw.lastIndexOf(")");
      if (close < 0) continue;
      const rest = raw.slice(close + 2).split(" ");
      const ppid = Number.parseInt(rest[1], 10);
      const utime = Number.parseFloat(rest[11]);
      const stime = Number.parseFloat(rest[12]);
      let rssBytes = 0;
      try {
        const status = fs.readFileSync(`/proc/${pid}/status`, "utf8");
        const match = status.match(/^VmRSS:\s+(\d+)\s+kB/m);
        if (match) rssBytes = Number.parseInt(match[1], 10) * 1024;
      } catch {
        // process may have exited
      }
      table.set(pid, { pid, ppid, cpuSeconds: (utime + stime) / linuxClockTicks(), rssBytes });
    } catch {
      // process may have exited
    }
  }
  return table;
}

function collectDescendants(table, rootPid) {
  if (!table.has(rootPid)) return [];
  const children = new Map();
  for (const proc of table.values()) {
    if (!children.has(proc.ppid)) children.set(proc.ppid, []);
    children.get(proc.ppid).push(proc.pid);
  }
  const out = [];
  const stack = [rootPid];
  const seen = new Set();
  while (stack.length) {
    const pid = stack.pop();
    if (seen.has(pid)) continue;
    seen.add(pid);
    const proc = table.get(pid);
    if (proc) out.push(proc);
    for (const child of children.get(pid) || []) stack.push(child);
  }
  return out;
}

function parsePsTime(text) {
  const raw = String(text || "").trim();
  if (!raw) return 0;
  const daySplit = raw.split("-");
  const days = daySplit.length > 1 ? Number.parseInt(daySplit[0], 10) : 0;
  const clock = daySplit.length > 1 ? daySplit[1] : daySplit[0];
  const parts = clock.split(":").map((v) => Number.parseFloat(v));
  let seconds = 0;
  if (parts.length === 3) seconds = parts[0] * 3600 + parts[1] * 60 + parts[2];
  else if (parts.length === 2) seconds = parts[0] * 60 + parts[1];
  else seconds = parts[0] || 0;
  return (Number.isFinite(days) ? days * 86400 : 0) + (Number.isFinite(seconds) ? seconds : 0);
}

function sampleProcessTree(rootPid) {
  if (!rootPid || rootPid <= 0) return { pids: [], cpuSeconds: 0, rssBytes: 0 };
  if (process.platform === "linux") {
    const table = readLinuxProcTable();
    const procs = collectDescendants(table, rootPid);
    return {
      pids: procs.map((p) => p.pid),
      cpuSeconds: procs.reduce((a, p) => a + p.cpuSeconds, 0),
      rssBytes: procs.reduce((a, p) => a + p.rssBytes, 0),
    };
  }
  if (process.platform === "darwin") {
    try {
      const out = execFileSync("ps", ["-ax", "-o", "pid=,ppid=,time=,rss="], { encoding: "utf8" });
      const table = new Map();
      for (const line of out.split("\n")) {
        const parts = line.trim().split(/\s+/);
        if (parts.length < 4) continue;
        const pid = Number.parseInt(parts[0], 10);
        const ppid = Number.parseInt(parts[1], 10);
        const cpuSeconds = parsePsTime(parts.slice(2, parts.length - 1).join(" "));
        const rssBytes = Number.parseInt(parts[parts.length - 1], 10) * 1024;
        if (Number.isFinite(pid)) table.set(pid, { pid, ppid, cpuSeconds, rssBytes });
      }
      const procs = collectDescendants(table, rootPid);
      return {
        pids: procs.map((p) => p.pid),
        cpuSeconds: procs.reduce((a, p) => a + p.cpuSeconds, 0),
        rssBytes: procs.reduce((a, p) => a + p.rssBytes, 0),
      };
    } catch {
      return { pids: [], cpuSeconds: 0, rssBytes: 0 };
    }
  }
  if (process.platform === "win32") {
    try {
      const script =
        "Get-CimInstance Win32_Process | Select-Object ProcessId,ParentProcessId,KernelModeTime,UserModeTime,WorkingSetSize | ConvertTo-Json -Compress";
      const out = execFileSync("powershell", ["-NoProfile", "-Command", script], { encoding: "utf8" });
      const parsed = JSON.parse(out);
      const list = Array.isArray(parsed) ? parsed : [parsed];
      const table = new Map();
      for (const p of list) {
        const pid = Number(p.ProcessId);
        const ppid = Number(p.ParentProcessId);
        const cpuSeconds = (Number(p.KernelModeTime || 0) + Number(p.UserModeTime || 0)) / 1e7;
        const rssBytes = Number(p.WorkingSetSize || 0);
        if (Number.isFinite(pid)) table.set(pid, { pid, ppid, cpuSeconds, rssBytes });
      }
      const procs = collectDescendants(table, rootPid);
      return {
        pids: procs.map((p) => p.pid),
        cpuSeconds: procs.reduce((a, p) => a + p.cpuSeconds, 0),
        rssBytes: procs.reduce((a, p) => a + p.rssBytes, 0),
      };
    } catch {
      return { pids: [], cpuSeconds: 0, rssBytes: 0 };
    }
  }
  return { pids: [], cpuSeconds: 0, rssBytes: 0 };
}

function killTree(child) {
  if (!child || !child.pid) return;
  if (process.platform === "win32") {
    try {
      execFileSync("taskkill", ["/PID", String(child.pid), "/T", "/F"], { stdio: "ignore" });
    } catch {
      try {
        child.kill("SIGKILL");
      } catch {
        // ignore
      }
    }
    return;
  }
  try {
    process.kill(-child.pid, "SIGTERM");
  } catch {
    try {
      child.kill("SIGTERM");
    } catch {
      // ignore
    }
  }
  setTimeout(() => {
    try {
      process.kill(-child.pid, "SIGKILL");
    } catch {
      try {
        child.kill("SIGKILL");
      } catch {
        // ignore
      }
    }
  }, 400).unref();
}

function makeIsolatedCwd() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "anyzone-measure-"));
  fs.mkdirSync(path.join(dir, "anyzone_data"), { recursive: true });
  return dir;
}

function cleanupCwd(dir) {
  try {
    fs.rmSync(dir, { recursive: true, force: true });
  } catch {
    // ignore
  }
}

function launchBinary(binaryPath, cwd) {
  const env = { ...process.env, ANYZONE_PERF: "1" };
  return spawn(binaryPath, [], {
    cwd,
    env,
    detached: process.platform !== "win32",
    stdio: ["ignore", "pipe", "pipe"],
  });
}

function attachMarkerReader(child, onMarker) {
  let buffer = "";
  const stderrChunks = [];
  const handleLine = (line) => {
    const trimmed = line.trim();
    if (!trimmed) return;
    try {
      const parsed = JSON.parse(trimmed);
      if (parsed && typeof parsed.name === "string" && MARKER_NAMES.has(parsed.name)) {
        onMarker(parsed);
      }
    } catch {
      // not a perf marker line
    }
  };
  child.stdout.setEncoding("utf8");
  child.stdout.on("data", (chunk) => {
    buffer += chunk;
    let idx = buffer.indexOf("\n");
    while (idx >= 0) {
      handleLine(buffer.slice(0, idx));
      buffer = buffer.slice(idx + 1);
      idx = buffer.indexOf("\n");
    }
  });
  if (child.stderr) {
    child.stderr.setEncoding("utf8");
    child.stderr.on("data", (chunk) => {
      if (stderrChunks.length < 20) stderrChunks.push(chunk);
    });
  }
  return {
    flush() {
      if (buffer.trim()) handleLine(buffer);
      buffer = "";
    },
    stderr() {
      return stderrChunks.join("").slice(0, 4000);
    },
  };
}

async function runStartupOnce(binaryPath, timeoutSeconds) {
  const cwd = makeIsolatedCwd();
  const child = launchBinary(binaryPath, cwd);
  const markers = [];
  let readyMarker = null;
  let exited = null;
  const start = process.hrtime.bigint();
  const reader = attachMarkerReader(child, (marker) => {
    markers.push(marker);
    if (marker.name === "ui_ready" && !readyMarker) readyMarker = marker;
  });
  child.once("exit", (code, signal) => {
    exited = { code, signal };
  });
  const deadline = Date.now() + timeoutSeconds * 1000;
  while (Date.now() < deadline && !readyMarker && !exited) {
    await sleep(5);
  }
  const wallMs = Number(process.hrtime.bigint() - start) / 1e6;
  reader.flush();
  const stderr = reader.stderr();
  killTree(child);
  await sleep(60);
  cleanupCwd(cwd);
  if (!readyMarker) {
    const reason = exited
      ? `process exited before ui_ready (code=${exited.code}, signal=${exited.signal})`
      : `timeout after ${timeoutSeconds}s waiting for ui_ready`;
    return { ok: false, error: `${reason}${stderr ? `: ${stderr}` : ""}`, wallMs, markers };
  }
  return {
    ok: true,
    wallMs,
    markerMs: typeof readyMarker.elapsed_ms === "number" ? readyMarker.elapsed_ms : wallMs,
    markers,
  };
}

async function runIdleMeasurement(binaryPath, settleSeconds, idleSeconds, timeoutSeconds) {
  const cwd = makeIsolatedCwd();
  const child = launchBinary(binaryPath, cwd);
  const markers = [];
  let readyMarker = null;
  let exited = null;
  const reader = attachMarkerReader(child, (marker) => {
    markers.push(marker);
    if (marker.name === "ui_ready" && !readyMarker) readyMarker = marker;
  });
  child.once("exit", (code, signal) => {
    exited = { code, signal };
  });
  const readyDeadline = Date.now() + timeoutSeconds * 1000;
  while (Date.now() < readyDeadline && !readyMarker && !exited) await sleep(10);
  reader.flush();
  if (!readyMarker) {
    const stderr = reader.stderr();
    killTree(child);
    await sleep(60);
    cleanupCwd(cwd);
    throw new Error(
      `idle measurement failed: ${exited ? `process exited (${exited.code})` : "ui_ready timeout"}${stderr ? `: ${stderr}` : ""}`
    );
  }
  if (settleSeconds > 0) await sleep(settleSeconds * 1000);
  if (exited) {
    cleanupCwd(cwd);
    throw new Error("idle measurement failed: process exited during settle window");
  }
  const before = sampleProcessTree(child.pid);
  const wallStart = Date.now();
  const cpuPercentSamples = [];
  const rssMbSamples = [];
  let lastCpu = before.cpuSeconds;
  let lastWall = wallStart;
  let lastRss = before.rssBytes;
  const intervalMs = 1000;
  const sampleCount = Math.max(1, Math.round(idleSeconds));
  for (let i = 0; i < sampleCount; i++) {
    await sleep(intervalMs);
    const nowWall = Date.now();
    const sample = sampleProcessTree(child.pid);
    const wallDelta = Math.max(0.001, (nowWall - lastWall) / 1000);
    const cpuDelta = Math.max(0, sample.cpuSeconds - lastCpu);
    cpuPercentSamples.push((cpuDelta / wallDelta) * 100);
    rssMbSamples.push((sample.rssBytes || lastRss) / (1024 * 1024));
    lastCpu = sample.cpuSeconds;
    lastWall = nowWall;
    lastRss = sample.rssBytes;
  }
  const finalSample = sampleProcessTree(child.pid);
  const totalWall = Math.max(0.001, (Date.now() - wallStart) / 1000);
  const totalCpu = Math.max(0, finalSample.cpuSeconds - before.cpuSeconds);
  const avgCpuPercent = (totalCpu / totalWall) * 100;
  killTree(child);
  await sleep(60);
  cleanupCwd(cwd);
  return {
    pids: before.pids,
    cpuPercent: {
      mean: avgCpuPercent,
      sampleMean: cpuPercentSamples.length ? cpuPercentSamples.reduce((a, b) => a + b, 0) / cpuPercentSamples.length : null,
      p50: percentile(cpuPercentSamples, 0.5),
      p95: percentile(cpuPercentSamples, 0.95),
    },
    rssMb: {
      mean: rssMbSamples.length ? rssMbSamples.reduce((a, b) => a + b, 0) / rssMbSamples.length : null,
      p50: percentile(rssMbSamples, 0.5),
      p95: percentile(rssMbSamples, 0.95),
      max: rssMbSamples.length ? Math.max(...rssMbSamples) : null,
    },
    sampleCount,
    samplesCpuPercent: cpuPercentSamples,
    samplesRssMb: rssMbSamples,
  };
}

function runNativeInteractions() {
  const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
  return new Promise((resolve, reject) => {
    execFile(
      "go",
      ["test", "-count=1", "./internal/desktopui", "-run", "^TestPerfInteractionMeasure$", "-v"],
      { cwd: repoRoot, maxBuffer: 8 * 1024 * 1024 },
      (err, stdout, stderr) => {
        if (err) {
          reject(new Error(`native interaction measurement failed: ${err.message}\n${stderr || stdout}`));
          return;
        }
        const match = String(stdout).match(/PERF_INTERACTION_JSON=(\{.*\})/);
        if (!match) {
          reject(new Error(`native interaction measurement produced no JSON: ${stdout}`));
          return;
        }
        try {
          resolve(JSON.parse(match[1]));
        } catch (parseErr) {
          reject(new Error(`invalid native interaction JSON: ${parseErr.message}`));
        }
      }
    );
  });
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const binaryPath = path.resolve(args.binary);
  if (!fs.existsSync(binaryPath)) {
    console.error(`binary not found: ${binaryPath}`);
    process.exit(2);
  }
  const report = {
    schema: 1,
    generatedAt: new Date().toISOString(),
    binary: binaryPath,
    machine: {
      platform: process.platform,
      arch: process.arch,
      release: os.release(),
      cpus: os.cpus().map((c) => c.model).filter(Boolean).slice(0, 1),
      cpuCount: os.cpus().length,
      totalMemMb: Math.round(os.totalmem() / (1024 * 1024)),
      nodeVersion: process.version,
    },
    startup: null,
    idle: null,
    interactions: null,
  };

  if (!args.skipStartup) {
    const runs = [];
    const failures = [];
    for (let i = 0; i < args.runs; i++) {
      const result = await runStartupOnce(binaryPath, args.startupTimeout);
      if (result.ok) {
        runs.push(result);
      } else {
        failures.push(result);
      }
    }
    const markerValues = runs.map((r) => r.markerMs);
    const wallValues = runs.map((r) => r.wallMs);
    report.startup = {
      runs: args.runs,
      success: runs.length,
      failed: failures.length,
      failures: failures.slice(0, 3).map((f) => f.error),
      markerMs: summarize(markerValues),
      wallMs: summarize(wallValues),
      markers: runs[0] ? runs[0].markers.map((m) => m.name) : [],
    };
    if (!runs.length) {
      report.error = failures[0] ? failures[0].error : "all startup runs failed";
    }
  }

  if (!args.skipIdle && !report.error) {
    try {
      report.idle = await runIdleMeasurement(binaryPath, args.settleSeconds, args.idleSeconds, args.startupTimeout);
    } catch (err) {
      report.idle = { error: String(err && err.message ? err.message : err) };
      report.error = report.error || report.idle.error;
    }
  }

  if (args.nativeInteractions && !report.error) {
    try {
      report.interactions = await runNativeInteractions();
    } catch (err) {
      report.interactions = { error: String(err && err.message ? err.message : err) };
      report.error = report.error || report.interactions.error;
    }
  }

  const json = JSON.stringify(report, null, 2);
  if (args.out) {
    fs.mkdirSync(path.dirname(path.resolve(args.out)), { recursive: true });
    fs.writeFileSync(args.out, json + "\n");
  }
  console.log(json);
  if (report.error) process.exit(1);
}

main().catch((err) => {
  console.error(String(err && err.stack ? err.stack : err));
  process.exit(1);
});
