// 雷电模拟器 + Flutter 一键开发启动脚本（Windows 原生工具链，零第三方依赖）
// 功能：
//   1. 自动定位当前运行或已安装的雷电模拟器（LDPlayer 14 / 9 / 4）与 Android SDK adb / Flutter SDK
//   2. 目标雷电实例未启动时自动通过 ldconsole 拉起并等待 Android 启动完成与 ADB 挂载就绪
//   3. 自动建立 adb reverse tcp:<port> tcp:<port> 端口映射，使 App 默认直连宿主机 Go 后端 (127.0.0.1:9811)
//   4. 交互式运行 flutter run -d <serial>，完整保留热重载 (r) / 热重启 (R) / 退出 (q)
//
// 常用用法：
//   pnpm dev:mobile                                # 自动拉起/复用雷电模拟器并启动 Flutter App
//   pnpm dev:mobile -- --index 1                   # 指定第 2 个雷电多开实例
//   pnpm dev:mobile -- --device <serial>           # 指定特定 ADB 设备（也支持真机）
//   pnpm dev:mobile -- --check                     # 仅做环境/模拟器/端口映射自检，不进入 flutter run
//   pnpm dev:mobile -- --no-enable-impeller        # 透传任意参数给 flutter run
//   pnpm dev:mobile -- --index 1 -- --flavor dev   # 启动器选项后用第二个 -- 强制透传参数给 flutter run
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");
const { spawn, spawnSync } = require("node:child_process");
const { setTimeout: delay } = require("node:timers/promises");

const ROOT_DIR = path.resolve(__dirname, "..", "..");
const MOBILE_ROOT = path.join(ROOT_DIR, "mobile_app");
const MOBILE_APP_DIR = path.join(MOBILE_ROOT, "apps", "terax_mobile");
const GO_DEV_CONFIG = path.join(ROOT_DIR, "server_go", "config", "config.development.yaml");
const DEFAULT_PUB_TIMEOUT_MS = 180000;

const useColor =
  !Object.hasOwn(process.env, "NO_COLOR") &&
  process.env.FORCE_COLOR !== "0" &&
  (process.stdout.isTTY || Boolean(process.env.FORCE_COLOR));
const paint = (code, text) => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const green = (s) => paint("32", s);
const yellow = (s) => paint("33", s);
const red = (s) => paint("31", s);
const cyan = (s) => paint("36", s);

function parseNonNegInt(raw, flagName) {
  const n = Number(raw);
  if (!Number.isInteger(n) || n < 0) {
    throw new Error(`参数 ${flagName} 必须为非负整数，实际收到: ${raw}`);
  }
  return n;
}

function parsePositiveInt(raw, flagName) {
  const n = Number(raw);
  if (!Number.isInteger(n) || n <= 0) {
    throw new Error(`参数 ${flagName} 必须为正整数，实际收到: ${raw}`);
  }
  return n;
}

function parseArgs(argv, env = process.env) {
  const opts = {
    index: env.LDPLAYER_INDEX != null && env.LDPLAYER_INDEX !== "" ? parseNonNegInt(env.LDPLAYER_INDEX, "LDPLAYER_INDEX") : null,
    name: env.LDPLAYER_NAME || "",
    device: env.TERAX_ADB_DEVICE || "",
    port: env.TERAX_API_PORT ? parsePositiveInt(env.TERAX_API_PORT, "TERAX_API_PORT") : null,
    apiBase: env.TERAX_API_BASE || "",
    pubTimeoutMs: env.TERAX_PUB_TIMEOUT_MS
      ? parsePositiveInt(env.TERAX_PUB_TIMEOUT_MS, "TERAX_PUB_TIMEOUT_MS")
      : DEFAULT_PUB_TIMEOUT_MS,
    checkOnly: false,
    help: false,
    flutterArgs: [],
  };

  // pnpm `pnpm dev:mobile -- --index 1` 会把首个 `--` 原样保留在 argv[0]，跳过它以支持文档推荐的双 -- 写法；
  // 后续再出现 `--` 时才将其后的全部参数强制原样透传给 flutter run。
  let start = 0;
  if (argv.length > 0 && argv[0] === "--") {
    start = 1;
  }

  for (let i = start; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--") {
      opts.flutterArgs.push(...argv.slice(i + 1));
      break;
    }
    if (a === "--check") {
      opts.checkOnly = true;
    } else if (a === "--index" && argv[i + 1] != null) {
      opts.index = parseNonNegInt(argv[++i], "--index");
    } else if (a.startsWith("--index=")) {
      opts.index = parseNonNegInt(a.slice("--index=".length), "--index");
    } else if (a === "--name" && argv[i + 1] != null) {
      opts.name = argv[++i];
    } else if (a.startsWith("--name=")) {
      opts.name = a.slice("--name=".length);
    } else if ((a === "--device" || a === "-d") && argv[i + 1] != null) {
      opts.device = argv[++i];
    } else if (a.startsWith("--device=")) {
      opts.device = a.slice("--device=".length);
    } else if (a === "--port" && argv[i + 1] != null) {
      opts.port = parsePositiveInt(argv[++i], "--port");
    } else if (a.startsWith("--port=")) {
      opts.port = parsePositiveInt(a.slice("--port=".length), "--port");
    } else if (a === "--api-base" && argv[i + 1] != null) {
      opts.apiBase = argv[++i];
    } else if (a.startsWith("--api-base=")) {
      opts.apiBase = a.slice("--api-base=".length);
    } else if (a === "--pub-timeout-ms" && argv[i + 1] != null) {
      opts.pubTimeoutMs = parsePositiveInt(argv[++i], "--pub-timeout-ms");
    } else if (a.startsWith("--pub-timeout-ms=")) {
      opts.pubTimeoutMs = parsePositiveInt(a.slice("--pub-timeout-ms=".length), "--pub-timeout-ms");
    } else if (a === "--help" || a === "-h") {
      opts.help = true;
    } else {
      opts.flutterArgs.push(a);
    }
  }
  return opts;
}

function printHelp() {
  console.log(`
TeraX 雷电模拟器 Flutter 一键启动工具

用法:
  pnpm dev:mobile -- [选项] [-- 透传给 flutter run 的参数]

选项:
  --index <n>            指定雷电模拟器多开序号（默认优先已运行实例，否则 0）
  --name <名称>          按实例标题匹配雷电模拟器
  --device <serial>      指定 ADB 设备序列号（跳过雷电自动检测，也支持真机）
  --port <端口>          指定宿主机 Go 后端端口（默认读取 server_go 开发配置 9811）
  --api-base <URL>       覆盖 TERAX_API_BASE（默认 http://127.0.0.1:<port>/api/terax）
  --pub-timeout-ms <ms>  flutter pub get 等待上限毫秒数（默认 ${DEFAULT_PUB_TIMEOUT_MS}）
  --check                仅执行环境、模拟器与端口映射自检，不进入 flutter run

环境变量:
  LDPLAYER_DIR / LDCONSOLE_PATH / LDPLAYER_INDEX / TERAX_API_PORT / TERAX_API_BASE / TERAX_PUB_TIMEOUT_MS
`);
}

function runSync(cmd, args, options = {}) {
  return spawnSync(cmd, args, {
    encoding: "utf8",
    windowsHide: true,
    timeout: 15000,
    ...options,
  });
}

function whereFirst(bin) {
  const cmd = process.platform === "win32" ? "where.exe" : "which";
  const res = runSync(cmd, [bin], { timeout: 5000 });
  if (res.status !== 0 || !res.stdout) return null;
  const lines = res.stdout
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
  const preferred =
    lines.find((p) => /\.(exe|bat|cmd)$/i.test(p) && fs.existsSync(p)) ||
    lines.find((p) => fs.existsSync(p));
  return preferred || null;
}

function readBackendPort(overridePort) {
  if (Number.isInteger(overridePort) && overridePort > 0 && overridePort <= 65535) {
    return overridePort;
  }
  try {
    const raw = fs.readFileSync(GO_DEV_CONFIG, "utf8");
    const appBlock = raw.match(/^app:\s*\r?\n((?:[ \t]+.*\r?\n?)*)/m);
    if (appBlock) {
      const portMatch = appBlock[1].match(/^\s+port:\s*(\d+)/m);
      if (portMatch) {
        const p = Number(portMatch[1]);
        if (p > 0 && p <= 65535) return p;
      }
    }
  } catch {
    // ignore missing config
  }
  return 9811;
}

function findFlutter() {
  if (process.env.FLUTTER_BIN && fs.existsSync(process.env.FLUTTER_BIN)) {
    return process.env.FLUTTER_BIN;
  }
  const fromPath = whereFirst("flutter");
  if (fromPath) return fromPath;
  const candidates = [
    process.env.FLUTTER_ROOT && path.join(process.env.FLUTTER_ROOT, "bin", "flutter.bat"),
    "C:\\flutter\\bin\\flutter.bat",
    "C:\\src\\flutter\\bin\\flutter.bat",
  ].filter(Boolean);
  return candidates.find((p) => fs.existsSync(p)) || null;
}

function findAdb(ldDir) {
  if (process.env.TERAX_ADB_PATH && fs.existsSync(process.env.TERAX_ADB_PATH)) {
    return process.env.TERAX_ADB_PATH;
  }
  const sdkDirs = [
    process.env.ANDROID_HOME,
    process.env.ANDROID_SDK_ROOT,
    process.env.LOCALAPPDATA && path.join(process.env.LOCALAPPDATA, "Android", "Sdk"),
  ].filter(Boolean);
  for (const sdk of sdkDirs) {
    const p = path.join(sdk, "platform-tools", process.platform === "win32" ? "adb.exe" : "adb");
    if (fs.existsSync(p)) return p;
  }
  const fromPath = whereFirst("adb");
  if (fromPath) return fromPath;
  if (ldDir) {
    const ldAdb = path.join(ldDir, "adb.exe");
    if (fs.existsSync(ldAdb)) return ldAdb;
  }
  return null;
}

function findRunningLDPlayerDir() {
  if (process.platform !== "win32") return null;
  const ps = runSync(
    "powershell.exe",
    [
      "-NoProfile",
      "-NonInteractive",
      "-Command",
      "Get-CimInstance Win32_Process | Where-Object { $_.Name -in @('dnplayer.exe','ldplayerservice.exe') -and $_.ExecutablePath } | Select-Object -First 1 -ExpandProperty ExecutablePath",
    ],
    { timeout: 8000 },
  );
  if (ps.status === 0 && ps.stdout) {
    const exePath = ps.stdout.trim().split(/\r?\n/)[0]?.trim();
    if (exePath && fs.existsSync(exePath)) {
      const dir = path.dirname(exePath);
      if (fs.existsSync(path.join(dir, "ldconsole.exe"))) {
        return dir;
      }
    }
  }
  return null;
}

function findRegistryLDPlayerDirs() {
  if (process.platform !== "win32") return [];
  const keys = [
    "HKLM\\SOFTWARE\\leidian\\ldplayer14",
    "HKCU\\Software\\leidian\\ldplayer14",
    "HKLM\\SOFTWARE\\leidian\\ldplayer9",
    "HKCU\\Software\\leidian\\ldplayer9",
    "HKLM\\SOFTWARE\\WOW6432Node\\leidian\\ldplayer9",
    "HKLM\\SOFTWARE\\leidian\\ldplayer",
    "HKCU\\Software\\leidian\\ldplayer",
  ];
  const dirs = [];
  for (const key of keys) {
    const res = runSync("reg.exe", ["query", key, "/v", "InstallDir"], { timeout: 3000 });
    if (res.status === 0 && res.stdout) {
      const m = res.stdout.match(/InstallDir\s+REG_\w+\s+(.+)/i);
      if (m) {
        const dir = m[1].trim().replace(/[\\/]+$/, "");
        if (dir && fs.existsSync(path.join(dir, "ldconsole.exe")) && !dirs.includes(dir)) {
          dirs.push(dir);
        }
      }
    }
  }
  return dirs;
}

function findLDPlayer() {
  if (process.env.LDCONSOLE_PATH && fs.existsSync(process.env.LDCONSOLE_PATH)) {
    return {
      dir: path.dirname(process.env.LDCONSOLE_PATH),
      ldconsole: process.env.LDCONSOLE_PATH,
    };
  }
  if (process.env.LDPLAYER_DIR) {
    const p = path.join(process.env.LDPLAYER_DIR, "ldconsole.exe");
    if (fs.existsSync(p)) return { dir: process.env.LDPLAYER_DIR, ldconsole: p };
  }
  const runningDir = findRunningLDPlayerDir();
  if (runningDir) {
    return { dir: runningDir, ldconsole: path.join(runningDir, "ldconsole.exe") };
  }
  const candidates = [];
  for (const drv of ["D", "C", "E", "F"]) {
    for (const sub of [
      "leidian\\LDPlayer14",
      "leidian\\LDPlayer9",
      "leidian\\LDPlayer4",
      "app\\LDPlayer14",
      "app\\LDPlayer9",
      "LDPlayer\\LDPlayer14",
      "LDPlayer\\LDPlayer9",
      "LDPlayer\\LDPlayer4.0",
      "LDPlayer\\LDPlayer4",
      "LDPlayer",
      "Program Files\\LDPlayer\\LDPlayer14",
      "Program Files\\LDPlayer\\LDPlayer9",
    ]) {
      candidates.push(`${drv}:\\${sub}`);
    }
  }
  for (const regDir of findRegistryLDPlayerDirs()) {
    candidates.push(regDir);
  }
  for (const dir of candidates) {
    const ldconsole = path.join(dir, "ldconsole.exe");
    if (fs.existsSync(ldconsole)) {
      return { dir, ldconsole };
    }
  }
  return null;
}

function listLDInstances(ldconsole) {
  const res = runSync(ldconsole, ["list2"], { timeout: 8000 });
  if (res.status !== 0 || !res.stdout) return [];
  const rows = [];
  for (const line of res.stdout.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const parts = trimmed.split(",");
    if (parts.length < 7) continue;
    const index = Number(parts[0]);
    if (!Number.isInteger(index)) continue;
    rows.push({
      index,
      title: parts[1] || `LDPlayer #${index}`,
      inAndroid: parts[4] === "1",
      pid: Number(parts[5]) || 0,
      vboxPid: Number(parts[6]) || 0,
      width: Number(parts[7]) || 0,
      height: Number(parts[8]) || 0,
    });
  }
  return rows;
}

function listAdbDevices(adbPath) {
  const res = runSync(adbPath, ["devices", "-l"], { timeout: 8000 });
  if (res.status !== 0 || !res.stdout) return [];
  const out = [];
  for (const line of res.stdout.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("List of devices") || trimmed.startsWith("*")) continue;
    const parts = trimmed.split(/\s+/);
    if (parts.length >= 2) {
      out.push({ serial: parts[0], state: parts[1], detail: parts.slice(2).join(" ") });
    }
  }
  return out;
}

/**
 * 仅按目标雷电实例序号精确匹配 ADB 序列号（emulator-(5554+2*idx) 或 127.0.0.1:(5555+2*idx)）。
 * 严禁回退选中其他未知或第三方模拟器（如 Android Studio AVD）。
 */
function pickLDDeviceSerial(adbDevices, idx, verifySerial = () => true) {
  const online = adbDevices.filter((d) => d.state === "device");
  if (!online.length) return null;
  const emuSerial = `emulator-${5554 + idx * 2}`;
  const tcpSerial = `127.0.0.1:${5555 + idx * 2}`;
  const exact = online.find((d) => (d.serial === emuSerial || d.serial === tcpSerial) && verifySerial(d.serial));
  return exact ? exact.serial : null;
}

/**
 * 自动选设备必须取得雷电身份正向证据；探测失败、空输出和未知设备一律留待重试。
 */
function isLDPlayerDevice(adbPath, serial, run = runSync) {
  const res = run(
    adbPath,
    [
      "-s",
      serial,
      "shell",
      "echo LD=$(getprop init.svc.ldinit); echo PROD=$(getprop phone.productname); echo AVD=$(getprop ro.kernel.qemu.avd_name)",
    ],
    { timeout: 5000 },
  );
  if (res.status !== 0 || !res.stdout) return false;
  return /^LD=\S+\r?$/m.test(res.stdout) || /^PROD=dnplayer\r?$/im.test(res.stdout);
}

function isAndroidBootCompleted(adbPath, serial) {
  const res = runSync(adbPath, ["-s", serial, "shell", "getprop", "sys.boot_completed"], { timeout: 5000 });
  return res.status === 0 && (res.stdout || "").trim() === "1";
}

function probeBackend(port) {
  return new Promise((resolve) => {
    const req = http.get(
      { host: "127.0.0.1", port, path: "/api/terax/stats", timeout: 2500 },
      (res) => {
        res.resume();
        resolve(res.statusCode === 200);
      },
    );
    req.on("timeout", () => {
      req.destroy();
      resolve(false);
    });
    req.on("error", () => resolve(false));
  });
}

/**
 * Windows cmd.exe /d /s /c 批处理参数安全转义：
 * - 拒绝 \r / \n / \0 以及嵌入双引号 `"`（批处理 %* 会二次解析引号，CVE-2024-27980 不可安全透传）；
 * - 将 `%` 拆成 `"seg1"^%"seg2"` 防止 cmd.exe 展开环境变量；
 * - 对每段末尾反斜杠加倍防止 MSVC CommandLineToArgvW 把 `\"` 吃掉；
 * - 所有元字符（& | < > ^ ( ) ; , 空格）全部锁在双引号内，避免命令注入。
 */
function quoteWindowsBatchToken(raw, label = "参数") {
  const s = String(raw);
  if (/[\r\n\0]/.test(s)) {
    throw new Error(`${label}包含非法控制字符（换行或 NUL），已拒绝执行。`);
  }
  if (s.includes('"')) {
    throw new Error(`${label}包含双引号 "，Windows 批处理透传存在命令注入风险，已拒绝执行: ${s}`);
  }
  return s
    .split("%")
    .map((part) => `"${part.replace(/(\\+)$/g, "$1$1")}"`)
    .join("^%");
}

function buildWindowsBatchCommandLine(batchPath, args) {
  const tokens = [quoteWindowsBatchToken(batchPath, "可执行路径"), ...args.map((a) => quoteWindowsBatchToken(a, "Flutter 参数"))];
  // 配合 cmd.exe /d /s /c + windowsVerbatimArguments: true，外层首尾引号由 /s 剥离
  return `"${tokens.join(" ")}"`;
}

function quoteWindowsExeArg(raw) {
  const s = String(raw);
  if (/[\r\n\0]/.test(s)) {
    throw new Error("参数包含非法控制字符（换行或 NUL），已拒绝执行。");
  }
  if (s === "" || /[\s"]/.test(s)) {
    return `"${s.replace(/(\\*)"/g, '$1$1\\"').replace(/(\\+)$/, "$1$1")}"`;
  }
  return s;
}

function buildWindowsExeCommandLine(exePath, args) {
  return [quoteWindowsExeArg(exePath), ...args.map(quoteWindowsExeArg)].join(" ");
}

// Windows Win32 Job Object 托管宿主：
// 即使父 CMD 提前退出、留下 start /b 或孙子后台进程，Job Object (JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
// 仍由内核原子跟踪整个后代树；超时或宿主被回收时一次性终结所有残留后代。
const WIN32_JOB_RUNNER_PS = `
$ErrorActionPreference = 'Stop'
$code = @"
using System;
using System.ComponentModel;
using System.Runtime.InteropServices;
public static class TxJobRunner {
  [StructLayout(LayoutKind.Sequential)] struct JOBOBJECT_BASIC_LIMIT_INFORMATION { public long PerProcessUserTimeLimit, PerJobUserTimeLimit; public uint LimitFlags; public UIntPtr MinimumWorkingSetSize, MaximumWorkingSetSize; public uint ActiveProcessLimit; public UIntPtr Affinity; public uint PriorityClass, SchedulingClass; }
  [StructLayout(LayoutKind.Sequential)] struct IO_COUNTERS { public ulong a,b,c,d,e,f; }
  [StructLayout(LayoutKind.Sequential)] struct JOBOBJECT_EXTENDED_LIMIT_INFORMATION { public JOBOBJECT_BASIC_LIMIT_INFORMATION BasicLimitInformation; public IO_COUNTERS IoInfo; public UIntPtr a,b,c,d; }
  [StructLayout(LayoutKind.Sequential)] struct JOBOBJECT_BASIC_ACCOUNTING_INFORMATION { public long a,b,c,d; public uint TotalPageFaultCount, TotalProcesses, ActiveProcesses, TotalTerminatedProcesses; }
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)] struct STARTUPINFO { public int cb; public string a,b,c; public int d,e,f,g,h,i,j,k; public short l,m; public IntPtr n,o,p,q; }
  [StructLayout(LayoutKind.Sequential)] struct PROCESS_INFORMATION { public IntPtr hProcess, hThread; public uint dwProcessId, dwThreadId; }
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern IntPtr CreateJobObject(IntPtr a, string n);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool SetInformationJobObject(IntPtr j, int c, ref JOBOBJECT_EXTENDED_LIMIT_INFORMATION i, uint l);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool AssignProcessToJobObject(IntPtr j, IntPtr p);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool TerminateJobObject(IntPtr j, uint e);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool CloseHandle(IntPtr h);
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern bool CreateProcess(string app, string cmd, IntPtr pa, IntPtr ta, bool inh, uint fl, IntPtr env, string cwd, ref STARTUPINFO si, out PROCESS_INFORMATION pi);
  [DllImport("kernel32.dll", SetLastError = true)] static extern uint ResumeThread(IntPtr t);
  [DllImport("kernel32.dll", SetLastError = true)] static extern uint WaitForSingleObject(IntPtr p, uint ms);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool TerminateProcess(IntPtr p, uint c);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool GetExitCodeProcess(IntPtr p, out uint c);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool QueryInformationJobObject(IntPtr j, int c, out JOBOBJECT_BASIC_ACCOUNTING_INFORMATION i, uint l, IntPtr r);
  static void Check(bool ok, string operation) {
    if (!ok) throw new Win32Exception(Marshal.GetLastWin32Error(), operation);
  }
  static uint ActiveProcesses(IntPtr job) {
    JOBOBJECT_BASIC_ACCOUNTING_INFORMATION acc;
    Check(QueryInformationJobObject(job, 1, out acc, (uint)Marshal.SizeOf(typeof(JOBOBJECT_BASIC_ACCOUNTING_INFORMATION)), IntPtr.Zero), "QueryInformationJobObject");
    return acc.ActiveProcesses;
  }
  static void StopJob(IntPtr job) {
    Check(TerminateJobObject(job, 1), "TerminateJobObject");
    var cleanup = System.Diagnostics.Stopwatch.StartNew();
    while (ActiveProcesses(job) != 0) {
      if (cleanup.ElapsedMilliseconds >= 5000) throw new TimeoutException("Windows Job cleanup did not complete");
      System.Threading.Thread.Sleep(10);
    }
  }
  public static int Run(string app, string cmdLine, string cwd, int timeoutMs, bool waitForDescendants) {
    IntPtr job = CreateJobObject(IntPtr.Zero, null);
    if (job == IntPtr.Zero) return 1;
    try {
      var info = new JOBOBJECT_EXTENDED_LIMIT_INFORMATION();
      info.BasicLimitInformation.LimitFlags = 0x2000;
      Check(SetInformationJobObject(job, 9, ref info, (uint)Marshal.SizeOf(info)), "SetInformationJobObject");
      var si = new STARTUPINFO(); si.cb = Marshal.SizeOf(si);
      PROCESS_INFORMATION pi;
      Check(CreateProcess(app, cmdLine, IntPtr.Zero, IntPtr.Zero, true, 0x00000004, IntPtr.Zero, cwd, ref si, out pi), "CreateProcess");
      bool assigned = false;
      try {
        Check(AssignProcessToJobObject(job, pi.hProcess), "AssignProcessToJobObject");
        assigned = true;
        Check(ResumeThread(pi.hThread) != 0xFFFFFFFF, "ResumeThread");
        var sw = System.Diagnostics.Stopwatch.StartNew();
        while (true) {
          if (!waitForDescendants) {
            uint state = WaitForSingleObject(pi.hProcess, 0);
            Check(state != 0xFFFFFFFF, "WaitForSingleObject");
            if (state == 0) break;
          }
          if (ActiveProcesses(job) == 0) break;
          if (timeoutMs > 0 && sw.ElapsedMilliseconds >= timeoutMs) return 124;
          System.Threading.Thread.Sleep(25);
        }
        uint code; Check(GetExitCodeProcess(pi.hProcess, out code), "GetExitCodeProcess"); return (int)code;
      } finally {
        if (!assigned) { TerminateProcess(pi.hProcess, 1); WaitForSingleObject(pi.hProcess, 5000); }
        CloseHandle(pi.hThread); CloseHandle(pi.hProcess);
      }
    } finally { try { StopJob(job); } finally { CloseHandle(job); } }
  }
}
"@
Add-Type -TypeDefinition $code -Language CSharp
exit ([TxJobRunner]::Run($env:TERAX_JOB_APP, $env:TERAX_JOB_CMDLINE, $env:TERAX_JOB_CWD, [int]$env:TERAX_JOB_TIMEOUT_MS, $env:TERAX_JOB_WAIT_DESCENDANTS -eq '1'))
`;

function spawnFlutterCommand(flutterPath, args, cwd, extraOpts = {}) {
  const stdio = extraOpts.stdio ?? "inherit";
  const baseEnv = extraOpts.env ?? process.env;
  const timeoutMs = Number.isInteger(extraOpts.timeoutMs) && extraOpts.timeoutMs > 0 ? extraOpts.timeoutMs : 0;
  if (process.platform === "win32") {
    const isBatch = /\.(bat|cmd)$/i.test(flutterPath);
    const comspec = process.env.ComSpec || "C:\\Windows\\System32\\cmd.exe";
    const jobApp = isBatch ? comspec : flutterPath;
    const jobCmdLine = isBatch
      ? `${quoteWindowsExeArg(comspec)} /d /s /c ${buildWindowsBatchCommandLine(flutterPath, args)}`
      : buildWindowsExeCommandLine(flutterPath, args);
    return spawn("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command", WIN32_JOB_RUNNER_PS], {
      cwd,
      env: {
        ...baseEnv,
        TERAX_JOB_APP: jobApp,
        TERAX_JOB_CMDLINE: jobCmdLine,
        TERAX_JOB_CWD: cwd,
        TERAX_JOB_TIMEOUT_MS: String(timeoutMs),
        TERAX_JOB_WAIT_DESCENDANTS: extraOpts.waitForDescendants ? "1" : "0",
      },
      stdio,
      windowsHide: Boolean(extraOpts.windowsHide),
    });
  }
  return spawn(flutterPath, args, {
    cwd,
    env: baseEnv,
    stdio,
    windowsHide: Boolean(extraOpts.windowsHide),
  });
}

/**
 * 终止子进程及其完整后代进程树：
 * - Windows 下结合 Job Object（关闭宿主句柄即内核原子终结整棵 Job 进程树，即使父 CMD 已退出）
 *   以及 taskkill /T /F 双重回收。宿主已退出时 Job 已收尾，不能再用可能复用的 PID 扫杀进程。
 */
function killProcessTree(child, signal = "SIGTERM") {
  if (!child || child.exitCode != null || child.signalCode != null) return;
  const pid = child.pid;
  if (process.platform === "win32" && Number.isInteger(pid) && pid > 0) {
    spawnSync("taskkill.exe", ["/PID", String(pid), "/T", "/F"], {
      windowsHide: true,
      timeout: 5000,
    });
    try {
      child.kill();
    } catch {
      // ignore already exited
    }
    return;
  }
  try {
    child.kill(signal);
  } catch {
    // ignore already exited
  }
}

function hasWorkspacePackageConfig(mobileRoot = MOBILE_ROOT, appDir = MOBILE_APP_DIR) {
  const workspaceCfg = path.join(mobileRoot, ".dart_tool", "package_config.json");
  const appCfg = path.join(appDir, ".dart_tool", "package_config.json");
  return fs.existsSync(workspaceCfg) || fs.existsSync(appCfg);
}

/**
 * 有界执行单次 Flutter 子命令（如 pub get），Windows 下由 Win32 Job Object 内核超时 + Node 兜底双保险，
 * 超时/中止必原子回收所有后代进程（含脱离父 CMD 的后台子进程）。
 */
function runBoundedFlutterCommand(flutterPath, args, cwd, { timeoutMs = DEFAULT_PUB_TIMEOUT_MS, onChild, stdio = "inherit", waitForDescendants = true, env } = {}) {
  return new Promise((resolve) => {
    let child;
    try {
      child = spawnFlutterCommand(flutterPath, args, cwd, { stdio, timeoutMs, waitForDescendants, env });
    } catch (err) {
      resolve({ code: 1, timedOut: false, error: err, stdout: "", stderr: "" });
      return;
    }
    if (onChild) onChild(child);

    let stdout = "";
    let stderr = "";
    const maxCaptureBytes = 1024 * 1024;
    if (child.stdout) {
      child.stdout.on("data", (chunk) => {
        if (stdout.length < maxCaptureBytes) stdout += chunk.toString("utf8");
      });
    }
    if (child.stderr) {
      child.stderr.on("data", (chunk) => {
        if (stderr.length < maxCaptureBytes) stderr += chunk.toString("utf8");
      });
    }

    let finished = false;
    let timedOut = false;
    // Windows 下由 Job Object 负责精确 timeoutMs 超时；Node 端保留额外兜底防止宿主自身卡死
    const outerTimeoutMs =
      timeoutMs > 0 ? (process.platform === "win32" ? timeoutMs + 2500 : timeoutMs) : 0;
    const timer =
      outerTimeoutMs > 0
        ? setTimeout(() => {
            if (finished) return;
            timedOut = true;
            killProcessTree(child, "SIGTERM");
          }, outerTimeoutMs)
        : null;

    const done = (code, error = null) => {
      if (finished) return;
      finished = true;
      if (timer) clearTimeout(timer);
      if (onChild) onChild(null);
      const isTimeout = timedOut || code === 124;
      resolve({ code: isTimeout ? 124 : (code ?? 1), timedOut: isTimeout, error, stdout, stderr });
    };

    child.on("error", (err) => done(1, err));
    child.on("close", (code) => done(code ?? (timedOut ? 124 : 1)));
  });
}

async function ensureLDPlayerReady(ld, adbPath, opts) {
  let instances = listLDInstances(ld.ldconsole);
  if (!instances.length) {
    console.error(red("[LDPlayer] 未查询到任何雷电模拟器实例，请先在雷电多开器中创建至少一个安卓实例。"));
    process.exit(1);
  }
  let target = null;
  if (opts.index != null && Number.isInteger(opts.index)) {
    target = instances.find((r) => r.index === opts.index);
  } else if (opts.name) {
    target = instances.find((r) => r.title.toLowerCase().includes(opts.name.toLowerCase()));
  } else {
    target = instances.find((r) => r.inAndroid) || instances[0];
  }
  if (!target) {
    console.error(red(`[LDPlayer] 未找到匹配的雷电实例 (index=${opts.index ?? "auto"}, name=${opts.name || "-"})`));
    process.exit(1);
  }

  if (!target.inAndroid) {
    if (opts.checkOnly) {
      console.log(yellow(`[LDPlayer] 实例 #${target.index} 尚未运行（执行 pnpm dev:mobile 时会自动拉起）`));
      return { instance: target, serial: null };
    }
    console.log(cyan(`[LDPlayer] 实例 #${target.index} 未启动，正在拉起雷电模拟器...`));
    const launch = runSync(ld.ldconsole, ["launch", "--index", String(target.index)], { timeout: 15000 });
    if (launch.status !== 0) {
      console.error(red("[LDPlayer] 自动启动雷电模拟器失败:"), launch.stderr || launch.error);
      process.exit(1);
    }
  }

  const tcpAddr = `127.0.0.1:${5555 + target.index * 2}`;
  const deadline = Date.now() + (opts.checkOnly ? 6000 : 120000);
  let serial = null;
  let lastNotice = 0;

  while (Date.now() < deadline) {
    instances = listLDInstances(ld.ldconsole);
    const cur = instances.find((r) => r.index === target.index) || target;
    if (cur.inAndroid) {
      let devices = listAdbDevices(adbPath);
      const verifySerial = (candidate) => isLDPlayerDevice(adbPath, candidate);
      serial = pickLDDeviceSerial(devices, target.index, verifySerial);
      if (!serial) {
        runSync(adbPath, ["connect", tcpAddr], { timeout: 5000 });
        devices = listAdbDevices(adbPath);
        serial = pickLDDeviceSerial(devices, target.index, verifySerial);
      }

      if (serial && isAndroidBootCompleted(adbPath, serial)) {
        return { instance: cur, serial };
      }
    }

    if (Date.now() - lastNotice > 5000) {
      lastNotice = Date.now();
      console.log(yellow(`[LDPlayer] 等待雷电模拟器 #${target.index} 完成开机并挂载 ADB...`));
    }
    await delay(1500);
  }

  console.error(
    red(
      `[LDPlayer] 等待雷电模拟器 #${target.index} 就绪超时（预期 emulator-${5554 + target.index * 2} 或 ${tcpAddr}）。请确认该实例“设置 -> 其他设置 -> ADB调试”已开启。`,
    ),
  );
  process.exit(1);
}

async function main() {
  let opts;
  try {
    opts = parseArgs(process.argv.slice(2));
  } catch (err) {
    console.error(red(`[Mobile] ${err.message}`));
    process.exit(2);
  }

  if (opts.help) {
    printHelp();
    return;
  }

  if (!fs.existsSync(MOBILE_APP_DIR)) {
    console.error(red(`[Mobile] 未找到 Flutter 应用目录: ${MOBILE_APP_DIR}`));
    process.exit(1);
  }

  const flutterPath = findFlutter();
  if (!flutterPath) {
    console.error(red("[Flutter] 未检测到 flutter 命令，请先安装 Flutter SDK 并加入 PATH。"));
    process.exit(1);
  }

  const ld = opts.device ? null : findLDPlayer();
  const adbPath = findAdb(ld?.dir);
  if (!adbPath) {
    console.error(red("[ADB] 未检测到 adb.exe，请安装 Android SDK Platform-Tools 并设置 ANDROID_HOME。"));
    process.exit(1);
  }

  console.log(cyan(`[Mobile] Flutter: ${flutterPath}`));
  console.log(cyan(`[Mobile] ADB:     ${adbPath}`));
  if (ld) {
    console.log(cyan(`[Mobile] LDPlayer: ${ld.dir}`));
  }

  let serial = opts.device;
  if (serial) {
    const devices = listAdbDevices(adbPath);
    const match = devices.find((d) => d.serial === serial && d.state === "device");
    if (!match) {
      console.error(red(`[ADB] 指定设备 ${serial} 未在线。当前设备: ${devices.map((d) => `${d.serial}(${d.state})`).join(", ") || "无"}`));
      process.exit(1);
    }
  } else {
    if (!ld) {
      console.error(red("[LDPlayer] 未自动发现雷电模拟器安装目录，请设置环境变量 LDPLAYER_DIR 或通过 --device 指定设备。"));
      process.exit(1);
    }
    const ready = await ensureLDPlayerReady(ld, adbPath, opts);
    serial = ready.serial;
  }

  const apiPort = readBackendPort(opts.port);
  let apiBase = opts.apiBase || `http://127.0.0.1:${apiPort}/api/terax`;
  let targetPort = apiPort;
  let isLoopbackApi = false;
  try {
    const parsed = new URL(apiBase);
    isLoopbackApi = parsed.hostname === "127.0.0.1" || parsed.hostname === "localhost";
    if (parsed.port) {
      targetPort = Number(parsed.port);
    } else if (parsed.protocol === "https:") {
      targetPort = 443;
    } else if (parsed.protocol === "http:") {
      targetPort = 80;
    }
  } catch {
    // keep default apiPort
  }

  if (serial) {
    console.log(green(`[ADB] 目标设备已就绪: ${serial}`));
    if (isLoopbackApi && targetPort > 0) {
      const rev = runSync(adbPath, ["-s", serial, "reverse", `tcp:${targetPort}`, `tcp:${targetPort}`], { timeout: 6000 });
      if (rev.status === 0) {
        console.log(green(`[ADB] 端口映射就绪: 模拟器 127.0.0.1:${targetPort} -> 宿主机 127.0.0.1:${targetPort}`));
      } else if (!opts.apiBase) {
        apiBase = `http://10.0.2.2:${targetPort}/api/terax`;
        console.log(yellow(`[ADB] adb reverse 未生效，自动回退 API 地址为 ${apiBase}`));
      }
    }
  }

  const backendUp = await probeBackend(targetPort);
  if (backendUp) {
    console.log(green(`[Backend] 本地 Go 后端已就绪: http://127.0.0.1:${targetPort}/api/terax`));
  } else {
    console.log(
      yellow(
        `[Backend] 提示：未检测到宿主机 Go 后端 (127.0.0.1:${targetPort})，如需实时数据请另开终端执行 pnpm dev:go`,
      ),
    );
  }

  const flutterArgs = ["run", "-d", serial || "<auto>", `--dart-define=TERAX_API_BASE=${apiBase}`, ...opts.flutterArgs];

  // 提前校验批处理参数安全性，自检模式也可及早拦截危险输入
  if (process.platform === "win32" && /\.(bat|cmd)$/i.test(flutterPath)) {
    buildWindowsBatchCommandLine(flutterPath, flutterArgs);
  }

  if (opts.checkOnly) {
    console.log(green(`[Check] 自检通过！待执行命令: flutter ${flutterArgs.join(" ")} (cwd: ${MOBILE_APP_DIR})`));
    return;
  }

  // 在任何子进程阶段（包括 pub get 与 flutter run）之前即注册完整进程树回收钩子
  let activeChild = null;
  let terminating = false;
  const handleAbort = (sig) => {
    if (terminating) return;
    terminating = true;
    if (activeChild) {
      killProcessTree(activeChild, sig);
    }
    process.exit(sig === "SIGINT" ? 130 : 143);
  };
  for (const sig of ["SIGINT", "SIGTERM"]) {
    process.on(sig, () => handleAbort(sig));
  }
  process.on("exit", () => {
    if (activeChild) {
      killProcessTree(activeChild, "SIGTERM");
    }
  });

  if (!hasWorkspacePackageConfig(MOBILE_ROOT, MOBILE_APP_DIR)) {
    console.log(cyan(`[Flutter] 首次检测到缺少依赖配置，正在执行 flutter pub get（超时上限 ${Math.round(opts.pubTimeoutMs / 1000)}s）...`));
    const pubGet = await runBoundedFlutterCommand(flutterPath, ["pub", "get"], MOBILE_ROOT, {
      timeoutMs: opts.pubTimeoutMs,
      onChild: (c) => {
        activeChild = c;
      },
    });
    if (pubGet.timedOut) {
      console.error(red(`[Flutter] flutter pub get 超过 ${opts.pubTimeoutMs}ms 未完成，已强制回收进程树。`));
      process.exit(124);
    }
    if (pubGet.code !== 0) {
      console.error(red("[Flutter] flutter pub get 执行失败"), pubGet.error || "");
      process.exit(pubGet.code);
    }
  }

  console.log(cyan(`\n[Flutter] 启动 TeraX Mobile -> ${serial} (API: ${apiBase})`));
  console.log(cyan("          提示：运行中按 r 热重载、R 热重启、q 退出。\n"));

  const child = spawnFlutterCommand(flutterPath, flutterArgs, MOBILE_APP_DIR);
  activeChild = child;
  child.on("error", (err) => {
    activeChild = null;
    console.error(red("[Flutter] 启动失败:"), err);
    process.exit(1);
  });
  child.on("close", (code) => {
    activeChild = null;
    process.exit(code ?? 0);
  });
}

if (require.main === module) {
  main().catch((err) => {
    console.error(red("[Mobile] 执行异常:"), err);
    process.exit(1);
  });
}

module.exports = {
  parseArgs,
  findFlutter,
  pickLDDeviceSerial,
  isLDPlayerDevice,
  quoteWindowsBatchToken,
  buildWindowsBatchCommandLine,
  spawnFlutterCommand,
  killProcessTree,
  hasWorkspacePackageConfig,
  runBoundedFlutterCommand,
};
