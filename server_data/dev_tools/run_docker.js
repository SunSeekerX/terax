// docker 入口统一包装:未就绪时启动 Docker Desktop,等待守护进程就绪后执行命令;
// 没装、启动失败或等待超时时打印中文提示并 exit 0.
// 用法: node server_data/dev_tools/run_docker.js "docker compose ..."
"use strict";

const { spawn, spawnSync } = require("node:child_process");
const { setTimeout: delay } = require("node:timers/promises");

const tty = !Object.hasOwn(process.env, "NO_COLOR") && process.env.FORCE_COLOR !== "0" && (process.stderr.isTTY || Boolean(process.env.FORCE_COLOR));
const yellow = (s) => (tty ? `\x1b[33m${s}\x1b[0m` : s);

const probeDocker = (timeout = 5000) => spawnSync("docker", ["version", "--format", "{{.Server.Version}}"], {
  stdio: "ignore",
  windowsHide: true,
  timeout,
});

// 严格白名单解析命令（禁用 shell: true，防止任意命令注入）
function parseAllowedCommand(argv) {
  const tokens = argv.length === 1 ? argv[0].trim().split(/\s+/).filter(Boolean) : argv.filter(Boolean);
  if (tokens.length === 0) {
    throw new Error("缺少要执行的命令");
  }
  if (tokens[0] === "docker") {
    return { bin: "docker", args: tokens.slice(1) };
  }
  if (tokens[0] === "node" && tokens[1] === "server_data/dev_tools/dev_env.mjs") {
    return { bin: process.execPath, args: tokens.slice(1) };
  }
  throw new Error(`不允许通过 run_docker.js 执行未授权命令: ${tokens[0]}`);
}

const main = async () => {
  let probe = probeDocker();

  if (probe.error && probe.error.code === "ENOENT") {
    console.error(yellow("\n[Docker] 没检测到 docker 命令,请先安装 Docker Desktop 并确认它在 PATH 里:\n  https://www.docker.com/products/docker-desktop/\n"));
    return;
  }

  if (probe.status !== 0) {
    console.error(yellow("\n[Docker] Docker 未就绪,正在启动 Docker Desktop..."));
    const start = spawnSync("docker", ["desktop", "start", "--detach"], {
      stdio: ["ignore", "pipe", "pipe"],
      encoding: "utf8",
      windowsHide: true,
      timeout: 15000,
    });
    if (start.status !== 0) {
      console.error(yellow("\n[Docker] 自动启动 Docker Desktop 失败,请手动打开后重试."), start.error ?? start.stderr);
      return;
    }

    console.error(yellow("[Docker] 等待 Docker 就绪,最多 120 秒..."));
    const deadline = Date.now() + 120000;
    while (Date.now() < deadline) {
      probe = probeDocker(Math.max(1, Math.min(5000, deadline - Date.now())));
      if (probe.status === 0) break;
      await delay(Math.min(2000, Math.max(0, deadline - Date.now())));
    }
    if (probe.status !== 0) {
      console.error(yellow("\n[Docker] 等待 Docker 就绪超时,请检查 Docker Desktop 状态后重试.\n"));
      return;
    }
    console.error("[Docker] Docker 已就绪,继续执行命令.\n");
  }

  const { bin, args } = parseAllowedCommand(process.argv.slice(2));
  const run = spawn(bin, args, {
    shell: false,
    detached: process.platform !== "win32",
    windowsHide: true,
    stdio: "inherit",
    env: { ...process.env, COMPOSE_COMPATIBILITY: "true" },
  });
  for (const signal of ["SIGINT", "SIGTERM", "SIGBREAK"]) {
    process.on(signal, () => {
      if (process.platform !== "win32" && run.pid) {
        try { process.kill(-run.pid, signal === "SIGBREAK" ? "SIGINT" : signal); }
        catch (error) { if (error.code !== "ESRCH") console.error(error); }
      }
    });
  }
  run.on("error", (error) => { console.error(error); process.exitCode = 1; });
  run.on("close", (code) => { process.exitCode = code ?? 1; });
};

main().catch((error) => {
  console.error("[Docker] 执行失败:", error);
  process.exitCode = 1;
});
