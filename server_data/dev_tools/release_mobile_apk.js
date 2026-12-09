#!/usr/bin/env node
/**
 * TeraX 移动端 Android Release APK（默认 arm64-v8a 精简包）一键打包并上传至自建 S3 / RustFS OSS
 *
 * 用法：
 *   pnpm release:mobile                                           # 编译 arm64-v8a 精简包并上传到 OSS
 *   pnpm release:mobile -- --skip-build                           # 直接上传最近一次编译产物
 *   pnpm release:mobile -- --api-base https://terax.example.com/api/terax
 *   pnpm release:mobile -- --target-platform android-arm64        # 默认 android-arm64；传 universal 打全架构包
 *   pnpm release:mobile -- --dry-run                              # 仅演练校验配置、签名与产物，不执行远端上传
 *
 * 安全门禁：
 *   - 强制校验 HTTPS 端点/公网基址/API 基址（--allow-insecure-http 仅放行本地联调 OSS/S3 端点，Release APK 的 MOBILE_API_BASE 始终强制非回环 https://）
 *   - 构建 Gradle 环境自动剥离所有 S3/DB/Redis/JWT/SSH 密钥变量，防止第三方插件读取发布密钥
 *   - 上传前强制执行 `apksigner verify --print-certs`，拒绝 Debug 签名证书并支持 `RELEASE_APK_CERT_SHA256` 指纹钉扎
 */

"use strict";

const crypto = require("node:crypto");
const fs = require("node:fs");
const http = require("node:http");
const https = require("node:https");
const path = require("node:path");
const { spawnSync } = require("node:child_process");

const {
  findFlutter,
  hasWorkspacePackageConfig,
  runBoundedFlutterCommand,
  buildWindowsBatchCommandLine,
} = require("./run_ldplayer_dev.js");
const {
  parseEnvFile,
  parseVersionFromPubspec,
  formatBeijingTime,
} = require("./build_mobile_apk.js");

const REPO_ROOT = path.resolve(__dirname, "..", "..");
const MOBILE_ROOT = path.join(REPO_ROOT, "mobile_app");
const APP_DIR = path.join(MOBILE_ROOT, "apps", "terax_mobile");
const PUBSPEC_PATH = path.join(APP_DIR, "pubspec.yaml");
const BUILT_APK_PATH = path.join(APP_DIR, "build", "app", "outputs", "flutter-apk", "app-release.apk");

const ALLOWED_SIGNING_ENV_KEYS = new Set([
  "TERAX_KEYSTORE_PATH",
  "TERAX_KEYSTORE_FILE",
  "TERAX_KEYSTORE_PASSWORD",
  "TERAX_KEY_ALIAS",
  "TERAX_KEY_PASSWORD",
]);

const SENSITIVE_BUILD_ENV_PATTERNS = [
  /^RELEASE_S3_/i,
  /^RELEASE_PUBLIC_/i,
  /^APP_JWT_/i,
  /^TERAX_VAULT_/i,
  /^MEDIA_/i,
  /^SNAPSHOT_/i,
  /^SEC_AUDIT_/i,
  /^TURNSTILE_/i,
  /^BOOTSTRAP_ADMIN_/i,
  /^OIDC_/i,
  /^MON_DIAG_/i,
  /^DB_/i,
  /^REDIS_/i,
  /^CLICKHOUSE_/i,
  /^OSS_/i,
  /^AWS_/i,
  /^CF_/i,
  /^SSHPASS$/i,
  /^MYSQL_PWD$/i,
  /^REDISCLI_AUTH$/i,
  /^JENKINS_/i,
  /^GITHUB_TOKEN$/i,
  /^GITEA_/i,
  /(?:_SECRET|_TOKEN|_PASSWORD|_PASSWD|_API_KEY|_ACCESS_KEY|_PRIVATE_KEY|_SIGNING_SECRET|_SIGNING_KEY|_HMAC_KEY|_MASTER_KEY)$/i,
];

function sanitizeBuildEnv(baseEnv = process.env) {
  const clean = {};
  for (const [k, v] of Object.entries(baseEnv || {})) {
    if (!ALLOWED_SIGNING_ENV_KEYS.has(k) && SENSITIVE_BUILD_ENV_PATTERNS.some((re) => re.test(k))) {
      continue;
    }
    clean[k] = v;
  }
  clean.GRADLE_OPTS = [clean.GRADLE_OPTS || "", "-Dorg.gradle.daemon=false"].filter(Boolean).join(" ");
  return clean;
}

function loadReleaseEnv(repoRoot = REPO_ROOT) {
  const merged = {};
  for (const name of [".env.local", ".env.production.local", ".env.release.local"]) {
    const p = path.join(repoRoot, name);
    if (!fs.existsSync(p)) continue;
    try {
      Object.assign(merged, parseEnvFile(fs.readFileSync(p, "utf8")));
    } catch {
      // ignore unreadable local env file
    }
  }
  return merged;
}

function normalizeS3Endpoint(raw) {
  let s = String(raw || "").trim().replace(/\/+$/, "");
  if (!s) return "";
  s = s.replace(/\/rustfs\/console$/i, "");
  if (!/^https?:\/\//i.test(s)) s = `https://${s}`;
  return s;
}

function isLoopbackOrUnspecifiedHost(rawHostname) {
  const host = String(rawHostname || "")
    .trim()
    .toLowerCase()
    .replace(/^\[|\]$/g, "")
    .replace(/\.+$/, "");
  if (!host) return true;
  if (
    host === "localhost" ||
    host.endsWith(".localhost") ||
    host === "10.0.2.2" ||
    host === "0.0.0.0" ||
    host === "::1" ||
    host === "::" ||
    host === "0:0:0:0:0:0:0:1" ||
    host === "0:0:0:0:0:0:0:0"
  ) {
    return true;
  }
  if (/^127(?:\.\d{1,3}){3}$/.test(host)) return true;
  if (/^::ffff:(?:127(?:\.\d{1,3}){3}|7f[0-9a-f]{2}:[0-9a-f]{1,4}|0\.0\.0\.0|0:0)$/i.test(host)) {
    return true;
  }
  return false;
}

function validateHttpUrl(raw, label, { allowInsecureHttp = false, rejectLoopback = false } = {}) {
  const s = String(raw || "").trim();
  if (!s) throw new Error(`${label} 不能为空`);
  let parsed;
  try {
    parsed = new URL(s);
  } catch {
    throw new Error(`${label} 不是合法 URL: ${s}`);
  }
  if (parsed.protocol !== "https:" && !(allowInsecureHttp && parsed.protocol === "http:")) {
    throw new Error(`${label} 必须使用 https:// 协议（当前: ${parsed.protocol}）`);
  }
  if (rejectLoopback && !allowInsecureHttp && isLoopbackOrUnspecifiedHost(parsed.hostname)) {
    throw new Error(`${label} 不允许指向本地回环或未指定地址: ${parsed.hostname}`);
  }
  return parsed.href.replace(/\/+$/, "");
}

function validateReleaseConfig({ endpoint, publicBaseUrl, bucket, prefix, region, apiBase, skipBuild = false, allowInsecureHttp = false, dryRun = false }) {
  if (!dryRun || endpoint) {
    validateHttpUrl(endpoint, "RELEASE_S3_ENDPOINT", { allowInsecureHttp });
  }
  if (!dryRun || publicBaseUrl) {
    validateHttpUrl(publicBaseUrl, "RELEASE_PUBLIC_BASE_URL", { allowInsecureHttp });
  }
  if (!skipBuild) {
    // release_mobile_apk 始终执行 `flutter build apk --release`，而客户端在 Release 模式下无条件拒绝 HTTP 与回环地址；
    // 因此即使开启 --allow-insecure-http（仅用于内网 S3/OSS 演练），也绝不放开 MOBILE_API_BASE 的 HTTPS 与非回环校验。
    validateHttpUrl(apiBase, "MOBILE_API_BASE", { allowInsecureHttp: false, rejectLoopback: true });
  }
  if (!/^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/.test(String(bucket || ""))) {
    throw new Error(`非法的 S3 Bucket 名称: ${bucket}`);
  }
  if (prefix && (!/^[A-Za-z0-9._/-]{1,128}$/.test(prefix) || prefix.split("/").includes(".."))) {
    throw new Error(`非法的 S3 前缀: ${prefix}`);
  }
  if (!/^[a-z0-9-]{2,32}$/.test(String(region || ""))) {
    throw new Error(`非法的 S3 Region: ${region}`);
  }
}

function verifyApkCertOutput(stdout, { expectedCertSha256 = "", allowDebug = false } = {}) {
  const text = String(stdout || "");
  const dnMatches = [...text.matchAll(/Signer\s+#\d+\s+certificate\s+DN:\s*(.+)/gi)].map((m) => m[1].trim());
  const shaMatches = [...text.matchAll(/Signer\s+#\d+\s+certificate\s+SHA-256\s+digest:\s*([0-9a-f]{64})/gi)].map((m) =>
    m[1].toLowerCase(),
  );
  if (dnMatches.length === 0 || shaMatches.length === 0) {
    throw new Error("apksigner 未返回有效签名证书信息，拒绝发布未签名或损坏的 APK");
  }
  if (!allowDebug) {
    const debugHit = dnMatches.find((dn) => /CN\s*=\s*Android Debug\b/i.test(dn));
    if (debugHit) {
      throw new Error(`检测到 Android Debug 签名证书 (${debugHit})，拒绝发布到生产 OSS！请配置正式 Release Keystore 后重新打包。`);
    }
  }
  const want = String(expectedCertSha256 || "").trim().toLowerCase().replace(/:/g, "");
  if (want) {
    if (!/^[0-9a-f]{64}$/.test(want)) {
      throw new Error(`RELEASE_APK_CERT_SHA256 格式无效（需为 64 位十六进制 SHA-256）`);
    }
    if (!shaMatches.includes(want)) {
      throw new Error(`APK 签名指纹 (${shaMatches.join(", ")}) 与期望指纹 (${want}) 不匹配`);
    }
  }
  return { signerDNs: dnMatches, certSha256s: shaMatches };
}

function findApksigner() {
  const roots = [
    process.env.ANDROID_HOME,
    process.env.ANDROID_SDK_ROOT,
    process.env.LOCALAPPDATA ? path.join(process.env.LOCALAPPDATA, "Android", "Sdk") : "",
  ].filter(Boolean);
  const exeName = process.platform === "win32" ? "apksigner.bat" : "apksigner";
  for (const sdkRoot of roots) {
    const btDir = path.join(sdkRoot, "build-tools");
    if (!fs.existsSync(btDir)) continue;
    const versions = fs
      .readdirSync(btDir, { withFileTypes: true })
      .filter((d) => d.isDirectory())
      .map((d) => d.name)
      .sort()
      .reverse();
    for (const ver of versions) {
      const candidate = path.join(btDir, ver, exeName);
      if (fs.existsSync(candidate)) return candidate;
    }
  }
  return exeName;
}

async function verifyReleaseApkSignature(
  apkPath,
  { expectedCertSha256 = "", allowDebug = false, apksignerPath = "", timeoutMs = 30000 } = {},
) {
  const apksigner = apksignerPath || findApksigner();
  const cwd = path.dirname(path.resolve(apkPath));
  // 统一复用带 Windows Job Object / 进程树回收的有界执行器，防止 apksigner 超时留下孤儿 java/cmd 后代进程
  const res = await runBoundedFlutterCommand(apksigner, ["verify", "--print-certs", apkPath], cwd, {
    timeoutMs,
    stdio: "pipe",
    waitForDescendants: true,
    env: sanitizeBuildEnv(process.env),
  });
  if (res.error) {
    throw new Error(`无法调用 apksigner 校验 APK 签名 (${apksigner}): ${res.error.message}`);
  }
  if (res.timedOut) {
    throw new Error(`apksigner 验签超过 ${timeoutMs}ms 已强制回收子进程树`);
  }
  if (res.code !== 0) {
    throw new Error(`apksigner 验签失败 (exit=${res.code}): ${(res.stderr || res.stdout || "").trim()}`);
  }
  return verifyApkCertOutput(res.stdout, { expectedCertSha256, allowDebug });
}

function encodeRfc3986(str) {
  return encodeURIComponent(String(str)).replace(
    /[!'()*]/g,
    (ch) => `%${ch.charCodeAt(0).toString(16).toUpperCase()}`,
  );
}

function encodeS3KeyPath(rawPath) {
  return String(rawPath || "/")
    .split("/")
    .map((seg) => encodeRfc3986(seg))
    .join("/");
}

function joinPublicUrl(baseUrl, ...segments) {
  const cleanBase = String(baseUrl || "").trim().replace(/\/+$/, "");
  const parts = [];
  for (const seg of segments) {
    if (seg == null) continue;
    for (const part of String(seg).split("/")) {
      if (!part) continue;
      parts.push(encodeRfc3986(part));
    }
  }
  return parts.length > 0 ? `${cleanBase}/${parts.join("/")}` : cleanBase;
}

function sha256Hex(buf) {
  return crypto.createHash("sha256").update(buf).digest("hex");
}

function hmacSha256(key, data) {
  return crypto.createHmac("sha256", key).update(data).digest();
}

function signS3Request({
  method,
  endpoint,
  bucket,
  key,
  region,
  accessKey,
  secretKey,
  forcePathStyle = true,
  headers = {},
  body = Buffer.alloc(0),
  now = new Date(),
}) {
  const base = new URL(normalizeS3Endpoint(endpoint));
  const cleanKey = String(key || "").replace(/^\/+/, "");
  let targetUrl;
  let canonicalUri;
  if (forcePathStyle) {
    const rawPath = `/${bucket}/${cleanKey}`;
    canonicalUri = encodeS3KeyPath(rawPath);
    targetUrl = new URL(canonicalUri, base.origin);
  } else {
    canonicalUri = encodeS3KeyPath(`/${cleanKey}`);
    targetUrl = new URL(canonicalUri, `${base.protocol}//${bucket}.${base.host}`);
  }

  const amzDate = now.toISOString().replace(/[:-]|\.\d{3}/g, "");
  const dateStamp = amzDate.slice(0, 8);
  const payloadHash = sha256Hex(body);

  const lowerHeaders = {
    host: targetUrl.host,
    "x-amz-content-sha256": payloadHash,
    "x-amz-date": amzDate,
  };
  for (const [k, v] of Object.entries(headers)) {
    if (v !== undefined && v !== null) {
      const cleanVal = String(v).trim();
      if (/[\r\n]/.test(k) || /[\r\n]/.test(cleanVal)) {
        throw new Error(`HTTP Header 包含非法换行符: ${k}`);
      }
      lowerHeaders[k.toLowerCase()] = cleanVal;
    }
  }
  const sortedNames = Object.keys(lowerHeaders).sort();
  const canonicalHeaders = sortedNames.map((k) => `${k}:${lowerHeaders[k]}\n`).join("");
  const signedHeaders = sortedNames.join(";");
  const canonicalRequest = [
    method.toUpperCase(),
    canonicalUri,
    "",
    canonicalHeaders,
    signedHeaders,
    payloadHash,
  ].join("\n");

  const credentialScope = `${dateStamp}/${region}/s3/aws4_request`;
  const stringToSign = [
    "AWS4-HMAC-SHA256",
    amzDate,
    credentialScope,
    sha256Hex(Buffer.from(canonicalRequest, "utf8")),
  ].join("\n");

  const kDate = hmacSha256(`AWS4${secretKey}`, dateStamp);
  const kRegion = hmacSha256(kDate, region);
  const kService = hmacSha256(kRegion, "s3");
  const kSigning = hmacSha256(kService, "aws4_request");
  const signature = crypto.createHmac("sha256", kSigning).update(stringToSign).digest("hex");

  const reqHeaders = { ...lowerHeaders };
  reqHeaders.authorization = `AWS4-HMAC-SHA256 Credential=${accessKey}/${credentialScope}, SignedHeaders=${signedHeaders}, Signature=${signature}`;
  reqHeaders["content-length"] = String(body.length);

  return { url: targetUrl, headers: reqHeaders };
}

function putS3Object(params, timeoutMs = 120000) {
  const { url, headers } = signS3Request({ method: "PUT", ...params });
  const transport = url.protocol === "https:" ? https : http;
  return new Promise((resolve, reject) => {
    const req = transport.request(
      url,
      { method: "PUT", headers, timeout: timeoutMs },
      (res) => {
        const chunks = [];
        res.on("data", (c) => chunks.push(c));
        res.on("end", () => {
          const text = Buffer.concat(chunks).toString("utf8");
          if (res.statusCode >= 200 && res.statusCode < 300) {
            resolve({ statusCode: res.statusCode, etag: res.headers.etag || "", body: text });
          } else {
            reject(new Error(`S3 PUT ${params.key} failed (HTTP ${res.statusCode}): ${text.slice(0, 300)}`));
          }
        });
      },
    );
    req.on("timeout", () => {
      req.destroy(new Error(`S3 PUT ${params.key} timed out after ${timeoutMs}ms`));
    });
    req.on("error", reject);
    req.end(params.body);
  });
}

function parseReleaseCliArgs(argv) {
  const opts = {
    apiBase: "",
    targetPlatform: "android-arm64",
    skipBuild: false,
    dryRun: false,
    allowInsecureHttp: false,
    timeoutSec: 900,
    bucket: "",
    prefix: "",
    endpoint: "",
    publicBaseUrl: "",
  };
  let i = 0;
  if (argv[0] === "--") i = 1;
  for (; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--api-base" && argv[i + 1]) opts.apiBase = argv[++i].trim();
    else if (a.startsWith("--api-base=")) opts.apiBase = a.slice("--api-base=".length).trim();
    else if (a === "--target-platform" && argv[i + 1]) opts.targetPlatform = argv[++i].trim();
    else if (a.startsWith("--target-platform=")) opts.targetPlatform = a.slice("--target-platform=".length).trim();
    else if (a === "--bucket" && argv[i + 1]) opts.bucket = argv[++i].trim();
    else if (a === "--prefix" && argv[i + 1]) opts.prefix = argv[++i].trim();
    else if (a === "--endpoint" && argv[i + 1]) opts.endpoint = argv[++i].trim();
    else if (a === "--public-base-url" && argv[i + 1]) opts.publicBaseUrl = argv[++i].trim();
    else if (a === "--skip-build") opts.skipBuild = true;
    else if (a === "--dry-run") opts.dryRun = true;
    else if (a === "--allow-insecure-http") opts.allowInsecureHttp = true;
    else if (a === "--timeout-sec" && argv[i + 1]) {
      const n = Number(argv[++i]);
      if (Number.isFinite(n) && n >= 60) opts.timeoutSec = Math.floor(n);
    } else if (a === "--help" || a === "-h") {
      console.log(
        "用法: pnpm release:mobile [-- --api-base <URL> --target-platform android-arm64|universal --skip-build --dry-run]",
      );
      process.exit(0);
    }
  }
  return opts;
}

function resolveAbiLabel(targetPlatform) {
  const t = String(targetPlatform || "").trim().toLowerCase();
  if (!t || t === "universal") return "universal";
  if (t === "android-arm64") return "arm64_v8a";
  if (t === "android-arm") return "armeabi_v7a";
  if (t === "android-x64") return "x86_64";
  const normalized = t.replace(/^android-/, "").replace(/-/g, "_");
  if (!/^[a-z0-9_]{1,24}$/.test(normalized)) {
    throw new Error(`非法的 ABI 标识: ${targetPlatform}`);
  }
  return normalized;
}

function buildOssReleaseManifest({ versionInfo, apkBuffer, abiLabel, publicBaseUrl, bucket, prefix, now = new Date() }) {
  const sha256 = sha256Hex(apkBuffer);
  const safeVersion = String(versionInfo.version || "").trim();
  const safeBuild = String(versionInfo.buildNumber || "").trim();
  if (!/^[0-9]+(?:\.[0-9]+){1,3}$/.test(safeVersion) || !/^[0-9]+$/.test(safeBuild)) {
    throw new Error(`pubspec 版本格式非法: ${versionInfo.versionFull}`);
  }
  const safeAbi = String(abiLabel || "arm64_v8a").replace(/-/g, "_");
  if (!/^[a-z0-9_]{1,24}$/.test(safeAbi)) {
    throw new Error(`非法的 ABI 标签: ${abiLabel}`);
  }
  const versionedFileName = `terax_mobile_v${safeVersion}_b${safeBuild}_${safeAbi}.apk`;
  const latestFileName = "terax_mobile_latest.apk";
  const downloadUrl = joinPublicUrl(publicBaseUrl, bucket, prefix, versionedFileName);
  const latestDownloadUrl = joinPublicUrl(publicBaseUrl, bucket, prefix, latestFileName);

  return {
    appName: "TeraX Mobile",
    packageId: "com.terax.terax_mobile",
    platform: "android",
    version: safeVersion,
    buildNumber: safeBuild,
    versionFull: versionInfo.versionFull,
    fileName: versionedFileName,
    latestFileName,
    downloadUrl,
    latestDownloadUrl,
    sizeBytes: apkBuffer.length,
    sha256,
    builtAt: now.toISOString(),
    builtAtCST: formatBeijingTime(now),
    minSdk: 21,
    abi: safeAbi,
    notes: [
      "12 大硬件品类全量图谱与变体/魔改血统库掌上检索",
      "AI 算力评估 / 游戏帧率推演 / 装机兼容 / SN 验卡工具箱",
      "10 套日夜护眼主题色板 + 高对比度与字号本地持久化",
    ],
  };
}

async function main() {
  const opts = parseReleaseCliArgs(process.argv.slice(2));
  const localEnv = loadReleaseEnv(REPO_ROOT);
  const pick = (cliVal, envKey, fallback = "") =>
    (cliVal || process.env[envKey] || localEnv[envKey] || fallback).trim();

  const endpoint = normalizeS3Endpoint(pick(opts.endpoint, "RELEASE_S3_ENDPOINT", ""));
  const publicBaseUrl = pick(opts.publicBaseUrl, "RELEASE_PUBLIC_BASE_URL", endpoint).replace(/\/+$/, "");
  const bucket = pick(opts.bucket, "RELEASE_S3_BUCKET", "releases");
  const prefix = pick(opts.prefix, "RELEASE_S3_PREFIX", "terax").replace(/^\/+|\/+$/g, "");
  const region = pick("", "RELEASE_S3_REGION", "us-east-1");
  const forcePathStyle = pick("", "RELEASE_S3_FORCE_PATH_STYLE", "true").toLowerCase() !== "false";
  const accessKey = pick("", "RELEASE_S3_ACCESS_KEY", "");
  const secretKey = pick("", "RELEASE_S3_SECRET_KEY", "");
  const expectedCertSha256 = pick("", "RELEASE_APK_CERT_SHA256", "");
  const apiBase =
    opts.apiBase ||
    (process.env.MOBILE_API_BASE || "").trim() ||
    (process.env.TERAX_API_BASE || "").trim() ||
    (localEnv.MOBILE_API_BASE || "").trim();

  if (!opts.dryRun && (!endpoint || !accessKey || !secretKey)) {
    console.error("[MobileRelease] 缺少 S3/RustFS 上传凭据，请在根目录 .env.local（参考 .env.example）配置 RELEASE_S3_ENDPOINT / RELEASE_S3_ACCESS_KEY / RELEASE_S3_SECRET_KEY。");
    process.exit(1);
  }
  validateReleaseConfig({
    endpoint,
    publicBaseUrl,
    bucket,
    prefix,
    region,
    apiBase,
    skipBuild: opts.skipBuild,
    allowInsecureHttp: opts.allowInsecureHttp,
    dryRun: opts.dryRun,
  });

  const versionInfo = parseVersionFromPubspec(fs.readFileSync(PUBSPEC_PATH, "utf8"));
  const abiLabel = resolveAbiLabel(opts.targetPlatform);
  console.log(`[MobileRelease] 版本:      v${versionInfo.versionFull} (${abiLabel})`);
  console.log(`[MobileRelease] 目标 OSS:  ${endpoint || "(未配置)"} -> ${bucket}/${prefix}/`);
  console.log(`[MobileRelease] 公网加速:  ${joinPublicUrl(publicBaseUrl || "https://cdn.example.com", bucket, prefix)}`);

  if (!opts.skipBuild) {
    const flutterBin = findFlutter();
    if (!flutterBin) {
      console.error("[MobileRelease] 未找到 Flutter SDK。");
      process.exit(1);
    }
    const buildEnv = sanitizeBuildEnv(process.env);
    if (!hasWorkspacePackageConfig(MOBILE_ROOT)) {
      const pubRes = await runBoundedFlutterCommand(flutterBin, ["pub", "get"], MOBILE_ROOT, {
        timeoutMs: 180000,
        env: buildEnv,
      });
      if (pubRes.timedOut || pubRes.code !== 0) {
        console.error("[MobileRelease] flutter pub get 失败。");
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
    if (opts.targetPlatform && opts.targetPlatform.toLowerCase() !== "universal") {
      buildArgs.push(`--target-platform=${opts.targetPlatform}`);
    }
    console.log(`[MobileRelease] 开始编译 Android Release APK (${abiLabel})...`);
    const res = await runBoundedFlutterCommand(flutterBin, buildArgs, APP_DIR, {
      timeoutMs: opts.timeoutSec * 1000,
      waitForDescendants: false,
      env: buildEnv,
    });
    if (res.timedOut || res.code !== 0) {
      console.error(`[MobileRelease] flutter build apk 失败（timedOut=${res.timedOut}, exit=${res.code}）。`);
      process.exit(res.timedOut ? 124 : res.code || 1);
    }
  }

  if (!fs.existsSync(BUILT_APK_PATH)) {
    console.error(`[MobileRelease] 未找到构建产物: ${BUILT_APK_PATH}`);
    process.exit(1);
  }

  // 强制执行 apksigner 签名门禁（拒绝 Debug 证书与未签名包，防止把测试证书发到生产 OSS）
  const sigInfo = await verifyReleaseApkSignature(BUILT_APK_PATH, { expectedCertSha256 });
  console.log(`[MobileRelease] 签名核验通过: ${sigInfo.signerDNs.join("; ")} | Cert SHA-256: ${sigInfo.certSha256s[0]}`);

  const apkBuffer = fs.readFileSync(BUILT_APK_PATH);
  const manifest = buildOssReleaseManifest({
    versionInfo,
    apkBuffer,
    abiLabel,
    publicBaseUrl,
    bucket,
    prefix,
  });
  const manifestBuf = Buffer.from(JSON.stringify(manifest, null, 2) + "\n", "utf8");
  const sumsBuf = Buffer.from(
    `${manifest.sha256}  ${manifest.fileName}\n${manifest.sha256}  ${manifest.latestFileName}\n`,
    "utf8",
  );

  const sizeMB = (apkBuffer.length / (1024 * 1024)).toFixed(2);
  console.log(`[MobileRelease] 产物就绪: ${manifest.fileName} (${sizeMB} MB) | SHA-256: ${manifest.sha256}`);

  const uploads = [
    {
      key: `${prefix}/${manifest.fileName}`,
      body: apkBuffer,
      contentType: "application/vnd.android.package-archive",
      cacheControl: "public, max-age=31536000, immutable",
      contentDisposition: `attachment; filename="${manifest.fileName}"`,
    },
    {
      key: `${prefix}/${manifest.latestFileName}`,
      body: apkBuffer,
      contentType: "application/vnd.android.package-archive",
      cacheControl: "public, max-age=300",
      contentDisposition: `attachment; filename="${manifest.fileName}"`,
    },
    {
      key: `${prefix}/SHA256SUMS.txt`,
      body: sumsBuf,
      contentType: "text/plain; charset=utf-8",
      cacheControl: "no-cache, no-store, must-revalidate",
    },
    {
      key: `${prefix}/app_release.json`,
      body: manifestBuf,
      contentType: "application/json; charset=utf-8",
      cacheControl: "no-cache, no-store, must-revalidate",
    },
  ];

  if (opts.dryRun) {
    console.log("[MobileRelease] Dry-Run 模式：跳过远端上传，待上传对象列表：");
    for (const u of uploads) console.log(`  - ${bucket}/${u.key} (${u.body.length} bytes)`);
    return;
  }

  for (const u of uploads) {
    const hdrs = {
      "content-type": u.contentType,
      "cache-control": u.cacheControl,
    };
    if (u.contentDisposition) hdrs["content-disposition"] = u.contentDisposition;
    console.log(`[MobileRelease] 上传 ${bucket}/${u.key} (${(u.body.length / (1024 * 1024)).toFixed(2)} MB)...`);
    await putS3Object({
      endpoint,
      bucket,
      key: u.key,
      region,
      accessKey,
      secretKey,
      forcePathStyle,
      headers: hdrs,
      body: u.body,
    });
  }

  console.log("[MobileRelease] 上传全部完成！");
  console.log(`  清单地址: ${joinPublicUrl(publicBaseUrl, bucket, prefix, "app_release.json")}`);
  console.log(`  版本下载: ${manifest.downloadUrl}`);
  console.log(`  最新下载: ${manifest.latestDownloadUrl}`);
}

if (require.main === module) {
  main().catch((err) => {
    console.error("[MobileRelease] 失败:", err && err.message ? err.message : err);
    process.exit(1);
  });
}

module.exports = {
  normalizeS3Endpoint,
  validateHttpUrl,
  validateReleaseConfig,
  sanitizeBuildEnv,
  verifyApkCertOutput,
  verifyReleaseApkSignature,
  encodeRfc3986,
  encodeS3KeyPath,
  joinPublicUrl,
  signS3Request,
  parseReleaseCliArgs,
  resolveAbiLabel,
  buildOssReleaseManifest,
};
