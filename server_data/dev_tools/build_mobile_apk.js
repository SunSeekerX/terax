#!/usr/bin/env node
/**
 * TeraX Flutter Android Release APK 一键打包并输出至前端下载目录
 *
 * 用法：
 *   pnpm build:mobile:apk
 *   pnpm build:mobile:apk -- --api-base https://terax.example.com/api/terax
 *   pnpm build:mobile:apk -- --target-platform android-arm64 --timeout-sec 900
 *
 * 输出至 server_admin_ui/public/downloads/：
 *   - terax_mobile_latest.apk  （正式安装包，供站点 /downloads/terax_mobile_latest.apk 直链下载）
 *   - app_release.json         （版本/体积/SHA-256/构建时间元数据清单，零私有域名或本机路径）
 *   - SHA256SUMS.txt           （标准校验文件）
 */

"use strict";

const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const { spawnSync } = require("node:child_process");

const {
  findFlutter,
  hasWorkspacePackageConfig,
  runBoundedFlutterCommand,
  buildWindowsBatchCommandLine,
} = require("./run_ldplayer_dev.js");

const REPO_ROOT = path.resolve(__dirname, "..", "..");
const MOBILE_ROOT = path.join(REPO_ROOT, "mobile_app");
const APP_DIR = path.join(MOBILE_ROOT, "apps", "terax_mobile");
const PUBSPEC_PATH = path.join(APP_DIR, "pubspec.yaml");
const OUTPUT_DIR = path.join(REPO_ROOT, "server_admin_ui", "public", "downloads");

function parseEnvFile(content) {
  const out = {};
  for (const rawLine of String(content || "").split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) continue;
    const eq = line.indexOf("=");
    if (eq <= 0) continue;
    const key = line.slice(0, eq).trim();
    let val = line.slice(eq + 1).trim();
    if (
      (val.startsWith('"') && val.endsWith('"') && val.length >= 2) ||
      (val.startsWith("'") && val.endsWith("'") && val.length >= 2)
    ) {
      val = val.slice(1, -1);
    }
    if (key) out[key] = val;
  }
  return out;
}

function loadLocalEnv(repoRoot = REPO_ROOT) {
  const merged = {};
  for (const name of [".env.local", ".env.production.local"]) {
    const p = path.join(repoRoot, name);
    if (!fs.existsSync(p)) continue;
    try {
      Object.assign(merged, parseEnvFile(fs.readFileSync(p, "utf8")));
    } catch {
      // ignore unreadable local env
    }
  }
  return merged;
}

function parseVersionFromPubspec(content) {
  const m = String(content || "").match(/^\s*version\s*:\s*([^\s#]+)/m);
  const raw = m ? m[1].trim() : "1.0.0+1";
  const [ver, build] = raw.split("+");
  const version = (ver || "1.0.0").trim();
  const buildNumber = (build || "1").trim();
  return {
    version,
    buildNumber,
    versionFull: `${version}+${buildNumber}`,
  };
}

function formatBeijingTime(date) {
  const cst = new Date(date.getTime() + 8 * 3600 * 1000);
  const pad = (n) => String(n).padStart(2, "0");
  return (
    `${cst.getUTCFullYear()}-${pad(cst.getUTCMonth() + 1)}-${pad(cst.getUTCDate())} ` +
    `${pad(cst.getUTCHours())}:${pad(cst.getUTCMinutes())}:${pad(cst.getUTCSeconds())} 北京时间`
  );
}

function parseCliArgs(argv) {
  const opts = {
    apiBase: "",
    targetPlatform: "",
    timeoutSec: 900,
    skipPubGet: false,
    outputDir: OUTPUT_DIR,
  };
  let i = 0;
  if (argv[0] === "--") i = 1;
  for (; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--api-base" && argv[i + 1]) {
      opts.apiBase = argv[++i].trim();
    } else if (a.startsWith("--api-base=")) {
      opts.apiBase = a.slice("--api-base=".length).trim();
    } else if (a === "--target-platform" && argv[i + 1]) {
      opts.targetPlatform = argv[++i].trim();
    } else if (a.startsWith("--target-platform=")) {
      opts.targetPlatform = a.slice("--target-platform=".length).trim();
    } else if (a === "--timeout-sec" && argv[i + 1]) {
      const n = Number(argv[++i]);
      if (Number.isFinite(n) && n >= 60) opts.timeoutSec = Math.floor(n);
    } else if (a === "--skip-pub-get") {
      opts.skipPubGet = true;
    } else if (a === "--output-dir" && argv[i + 1]) {
      opts.outputDir = path.resolve(argv[++i]);
    } else if (a === "--help" || a === "-h") {
      console.log(
        "用法: pnpm build:mobile:apk [-- --api-base <URL> --target-platform android-arm64 --timeout-sec 900 --skip-pub-get]",
      );
      process.exit(0);
    }
  }
  return opts;
}

function buildReleaseManifest({ versionInfo, apkBuffer, abiLabel, now = new Date() }) {
  const sha256 = crypto.createHash("sha256").update(apkBuffer).digest("hex");
  const latestFileName = "terax_mobile_latest.apk";
  const suggestedFileName = `terax_mobile_v${versionInfo.version}_b${versionInfo.buildNumber}.apk`;
  return {
    appName: "TeraX Mobile",
    packageId: "com.terax.terax_mobile",
    platform: "android",
    version: versionInfo.version,
    buildNumber: versionInfo.buildNumber,
    versionFull: versionInfo.versionFull,
    fileName: suggestedFileName,
    latestFileName,
    downloadUrl: `/downloads/${latestFileName}`,
    sizeBytes: apkBuffer.length,
    sha256,
    builtAt: now.toISOString(),
    builtAtCST: formatBeijingTime(now),
    minSdk: 21,
    abi: abiLabel || "universal",
    notes: [
      "12 大硬件品类全量图谱与变体/魔改血统库掌上检索",
      "AI 算力评估 / 游戏帧率推演 / 装机兼容 / SN 验卡工具箱",
      "10 套日夜护眼主题色板 + 高对比度与字号本地持久化",
    ],
  };
}

function stopGradleDaemonSafe() {
  const gradlew = path.join(APP_DIR, "android", process.platform === "win32" ? "gradlew.bat" : "gradlew");
  if (!fs.existsSync(gradlew)) return;
  try {
    if (process.platform === "win32") {
      const comspec = process.env.ComSpec || "cmd.exe";
      spawnSync(comspec, ["/d", "/s", "/c", buildWindowsBatchCommandLine(gradlew, ["--stop"])], {
        cwd: path.join(APP_DIR, "android"),
        stdio: "ignore",
        timeout: 20000,
        windowsHide: true,
        windowsVerbatimArguments: true,
      });
    } else {
      spawnSync(gradlew, ["--stop"], {
        cwd: path.join(APP_DIR, "android"),
        stdio: "ignore",
        timeout: 20000,
      });
    }
  } catch {
    // best effort daemon stop
  }
}

async function main() {
  const opts = parseCliArgs(process.argv.slice(2));
  const localEnv = loadLocalEnv(REPO_ROOT);
  const { validateHttpUrl, sanitizeBuildEnv, verifyReleaseApkSignature } = require("./release_mobile_apk.js");
  const rawApiBase =
    opts.apiBase ||
    (process.env.MOBILE_API_BASE || "").trim() ||
    (process.env.TERAX_API_BASE || "").trim() ||
    (localEnv.MOBILE_API_BASE || "").trim();

  // Fail-Closed：与移动端 Release api_client.dart 保持一致，严禁回退本地 HTTP 回环地址产出启动即崩的 Release APK
  let apiBase;
  try {
    apiBase = validateHttpUrl(rawApiBase, "MOBILE_API_BASE", {
      allowInsecureHttp: false,
      rejectLoopback: true,
    });
  } catch (err) {
    console.error(`[MobileBuild] ${err.message}`);
    console.error("[MobileBuild] 正式 Release APK 必须指定公网 https:// 接口地址，请传入 --api-base https://<你的域名>/api/terax 或在 .env.local 配置 MOBILE_API_BASE。");
    process.exit(1);
  }

  const flutterBin = findFlutter();
  if (!flutterBin) {
    console.error("[MobileBuild] 未找到 Flutter SDK，请将其加入 PATH 或设置 FLUTTER_ROOT / FLUTTER_BIN。");
    process.exit(1);
  }
  const versionInfo = parseVersionFromPubspec(fs.readFileSync(PUBSPEC_PATH, "utf8"));
  console.log(`[MobileBuild] Flutter: ${flutterBin}`);
  console.log(`[MobileBuild] 版本:    v${versionInfo.versionFull}`);
  console.log(`[MobileBuild] 接口:    ${apiBase}`);

  const cleanEnv = sanitizeBuildEnv(process.env);
  if (!opts.skipPubGet && !hasWorkspacePackageConfig(MOBILE_ROOT)) {
    console.log("[MobileBuild] 正在执行 flutter pub get...");
    const pubRes = await runBoundedFlutterCommand(flutterBin, ["pub", "get"], MOBILE_ROOT, {
      timeoutMs: 180000,
      env: cleanEnv,
    });
    if (pubRes.timedOut || pubRes.code !== 0) {
      console.error("[MobileBuild] flutter pub get 失败。");
      process.exit(pubRes.code || 1);
    }
  }

  const buildArgs = [
    "build",
    "apk",
    "--release",
    "--no-pub",
    `--dart-define=TERAX_API_BASE=${apiBase}`,
  ];
  if (opts.targetPlatform) {
    buildArgs.push(`--target-platform=${opts.targetPlatform}`);
  }

  console.log(`[MobileBuild] 开始构建 Android Release APK（超时上限 ${opts.timeoutSec}s）...`);
  const buildEnv = {
    ...cleanEnv,
    GRADLE_OPTS: [cleanEnv.GRADLE_OPTS || "", "-Dorg.gradle.daemon=false"].filter(Boolean).join(" "),
  };
  let res;
  try {
    res = await runBoundedFlutterCommand(flutterBin, buildArgs, APP_DIR, {
      timeoutMs: opts.timeoutSec * 1000,
      waitForDescendants: false,
      env: buildEnv,
    });
  } finally {
    // 兜底清理可能存在的 Gradle 常驻守护进程，避免留下后台 java.exe
    stopGradleDaemonSafe();
  }
  if (res.timedOut) {
    console.error(`[MobileBuild] 构建超过 ${opts.timeoutSec}s 已强制回收子进程树。`);
    process.exit(124);
  }
  if (res.code !== 0) {
    console.error(`[MobileBuild] flutter build apk 失败（exit=${res.code}）。`);
    process.exit(res.code || 1);
  }

  const builtApkPath = path.join(APP_DIR, "build", "app", "outputs", "flutter-apk", "app-release.apk");
  if (!fs.existsSync(builtApkPath)) {
    console.error(`[MobileBuild] 未找到构建产物: ${builtApkPath}`);
    process.exit(1);
  }

  const expectedCertSha256 = (process.env.RELEASE_APK_CERT_SHA256 || "").trim();
  const certInfo = await verifyReleaseApkSignature(builtApkPath, {
    expectedCertSha256,
    allowDebug: false,
  });
  console.log(
    `[MobileBuild] APK 签名门禁通过: DN=${certInfo.signerDNs.join("; ")} | SHA-256=${certInfo.certSha256s[0]}`,
  );

  fs.mkdirSync(opts.outputDir, { recursive: true });
  const apkBuffer = fs.readFileSync(builtApkPath);
  const abiLabel = opts.targetPlatform ? opts.targetPlatform.replace(/^android-/, "") : "universal";
  const manifest = buildReleaseManifest({ versionInfo, apkBuffer, abiLabel });

  const destApkPath = path.join(opts.outputDir, manifest.latestFileName);
  const destManifestPath = path.join(opts.outputDir, "app_release.json");
  const destSumsPath = path.join(opts.outputDir, "SHA256SUMS.txt");

  fs.writeFileSync(destApkPath, apkBuffer);
  fs.writeFileSync(destManifestPath, JSON.stringify(manifest, null, 2) + "\n", "utf8");
  fs.writeFileSync(destSumsPath, `${manifest.sha256}  ${manifest.latestFileName}\n`, "utf8");

  const sizeMB = (manifest.sizeBytes / (1024 * 1024)).toFixed(2);
  console.log(`[MobileBuild] 打包完成并已写入前端下载目录:`);
  console.log(`  APK:      ${destApkPath} (${sizeMB} MB)`);
  console.log(`  Manifest: ${destManifestPath}`);
  console.log(`  SHA-256:  ${manifest.sha256}`);
}

module.exports = {
  parseEnvFile,
  parseVersionFromPubspec,
  formatBeijingTime,
  parseCliArgs,
  buildReleaseManifest,
};

if (require.main === module) {
  main().catch((err) => {
    console.error("[MobileBuild] 异常:", err && err.message ? err.message : err);
    process.exit(1);
  });
}
