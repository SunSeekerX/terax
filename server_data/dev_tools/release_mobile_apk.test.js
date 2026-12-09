"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { execFileSync, spawnSync } = require("node:child_process");
const {
  normalizeS3Endpoint,
  validateHttpUrl,
  validateReleaseConfig,
  sanitizeBuildEnv,
  verifyApkCertOutput,
  verifyReleaseApkSignature,
  joinPublicUrl,
  signS3Request,
  parseReleaseCliArgs,
  resolveAbiLabel,
  buildOssReleaseManifest,
} = require("./release_mobile_apk.js");

test("normalizeS3Endpoint strips console suffix and adds https scheme", () => {
  assert.equal(normalizeS3Endpoint("oss.example.com/rustfs/console/"), "https://oss.example.com");
  assert.equal(normalizeS3Endpoint("https://oss.example.com///"), "https://oss.example.com");
});

test("parseReleaseCliArgs defaults to android-arm64 and parses overrides", () => {
  const def = parseReleaseCliArgs([]);
  assert.equal(def.targetPlatform, "android-arm64");
  assert.equal(def.skipBuild, false);
  assert.equal(def.dryRun, false);

  const custom = parseReleaseCliArgs([
    "--",
    "--api-base=https://terax.example.com/api/terax",
    "--target-platform",
    "universal",
    "--skip-build",
    "--dry-run",
  ]);
  assert.equal(custom.apiBase, "https://terax.example.com/api/terax");
  assert.equal(custom.targetPlatform, "universal");
  assert.equal(custom.skipBuild, true);
  assert.equal(custom.dryRun, true);
});

test("buildOssReleaseManifest builds encoded CDN URLs and arm64 metadata", () => {
  const buf = Buffer.from("arm64-apk-fixture");
  const now = new Date("2026-12-09T02:35:00.000Z");
  const m = buildOssReleaseManifest({
    versionInfo: { version: "1.0.0", buildNumber: "1", versionFull: "1.0.0+1" },
    apkBuffer: buf,
    abiLabel: resolveAbiLabel("android-arm64"),
    publicBaseUrl: "https://cdn.example.com/",
    bucket: "releases",
    prefix: "terax",
    now,
  });
  assert.equal(m.abi, "arm64_v8a");
  assert.equal(m.fileName, "terax_mobile_v1.0.0_b1_arm64_v8a.apk");
  assert.equal(m.downloadUrl, "https://cdn.example.com/releases/terax/terax_mobile_v1.0.0_b1_arm64_v8a.apk");
  assert.equal(m.latestDownloadUrl, "https://cdn.example.com/releases/terax/terax_mobile_latest.apk");
  assert.equal(m.sizeBytes, buf.length);
  assert.equal(m.sha256.length, 64);
  assert.equal(m.builtAtCST, "2026-12-09 10:35:00 北京时间");
  assert.equal("apiBase" in m, false);
});

test("signS3Request generates valid AWS4-HMAC-SHA256 headers with RFC 3986 path encoding", () => {
  const signed = signS3Request({
    method: "PUT",
    endpoint: "https://oss.example.com",
    bucket: "releases",
    key: "terax/terax_mobile_v1.0.0_b1_arm64_v8a.apk",
    region: "us-east-1",
    accessKey: "AKIAEXAMPLE",
    secretKey: "SECRETEXAMPLE",
    body: Buffer.from("hello"),
    now: new Date("2026-12-09T02:35:00.000Z"),
  });
  assert.equal(signed.url.pathname, "/releases/terax/terax_mobile_v1.0.0_b1_arm64_v8a.apk");
  assert.match(
    signed.headers.authorization,
    /^AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE\/20261209\/us-east-1\/s3\/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=[0-9a-f]{64}$/,
  );
  assert.equal(joinPublicUrl("https://cdn.example.com/", "releases", "terax", "app_release.json"), "https://cdn.example.com/releases/terax/app_release.json");
});

test("validateReleaseConfig enforces HTTPS, rejects loopback API, and checks bucket/prefix", () => {
  assert.throws(
    () =>
      validateReleaseConfig({
        endpoint: "http://oss.example.com",
        publicBaseUrl: "https://cdn.example.com",
        bucket: "releases",
        prefix: "terax",
        region: "us-east-1",
        apiBase: "https://terax.example.com/api/terax",
      }),
    /https:\/\//,
  );
  assert.throws(
    () =>
      validateReleaseConfig({
        endpoint: "https://oss.example.com",
        publicBaseUrl: "https://cdn.example.com",
        bucket: "releases",
        prefix: "terax",
        region: "us-east-1",
        apiBase: "https://127.0.0.1:9811/api/terax",
      }),
    /回环/,
  );
  assert.throws(
    () =>
      validateReleaseConfig({
        endpoint: "https://oss.example.com",
        publicBaseUrl: "https://cdn.example.com",
        bucket: "BAD_BUCKET!",
        prefix: "terax",
        region: "us-east-1",
        apiBase: "https://terax.example.com/api/terax",
      }),
    /Bucket/,
  );
  assert.doesNotThrow(() =>
    validateReleaseConfig({
      endpoint: "https://oss.example.com",
      publicBaseUrl: "https://cdn.example.com",
      bucket: "releases",
      prefix: "terax",
      region: "us-east-1",
      apiBase: "https://terax.example.com/api/terax",
    }),
  );

  // R3-#6: --allow-insecure-http only relaxes OSS endpoints and MUST NEVER relax Release APK MOBILE_API_BASE
  for (const badApi of [
    "http://127.0.0.1:9811/api/terax",
    "https://127.0.0.1:9811/api/terax",
    "http://terax.example.com/api/terax",
    "https://[::1]/api/terax",
  ]) {
    assert.throws(
      () =>
        validateReleaseConfig({
          endpoint: "http://127.0.0.1:9000",
          publicBaseUrl: "http://127.0.0.1:9000",
          bucket: "releases",
          prefix: "terax",
          region: "us-east-1",
          apiBase: badApi,
          allowInsecureHttp: true,
          skipBuild: false,
        }),
      /https:\/\/|回环/,
      `allowInsecureHttp must not relax Release APK MOBILE_API_BASE=${badApi}`,
    );
  }
  assert.doesNotThrow(() =>
    validateReleaseConfig({
      endpoint: "http://127.0.0.1:9000",
      publicBaseUrl: "http://127.0.0.1:9000",
      bucket: "releases",
      prefix: "terax",
      region: "us-east-1",
      apiBase: "https://terax.example.com/api/terax",
      allowInsecureHttp: true,
      skipBuild: false,
    }),
  );
  assert.doesNotThrow(() =>
    validateReleaseConfig({
      endpoint: "http://127.0.0.1:9000",
      publicBaseUrl: "http://127.0.0.1:9000",
      bucket: "releases",
      prefix: "terax",
      region: "us-east-1",
      apiBase: "",
      allowInsecureHttp: true,
      skipBuild: true,
    }),
  );
});

test("sanitizeBuildEnv strips ALL backend/media/snapshot/audit/turnstile secrets while preserving Android signing vars", () => {
  const clean = sanitizeBuildEnv({
    PATH: "/usr/bin",
    RELEASE_S3_SECRET_KEY: "super-secret",
    APP_JWT_SECRET: "jwt-secret",
    DB_PASSWORD: "db-password",
    SSHPASS: "ssh-pass",
    MEDIA_ACCESS_KEY: "media-ak",
    MEDIA_SECRET_KEY: "media-sk",
    SNAPSHOT_CLIENT_TOKEN: "snap-tok",
    SNAPSHOT_SIGNING_SECRET: "snap-sign",
    SEC_AUDIT_HMAC_KEY: "audit-hmac",
    TURNSTILE_SECRET_KEY: "ts-secret",
    CUSTOM_SERVICE_API_KEY: "custom-api-key",
    TERAX_KEYSTORE_FILE: "/safe/keystore.jks",
    TERAX_KEYSTORE_PASSWORD: "ks-password-needed-by-gradle",
  });
  assert.equal(clean.PATH, "/usr/bin");
  assert.equal(clean.TERAX_KEYSTORE_FILE, "/safe/keystore.jks");
  assert.equal(clean.TERAX_KEYSTORE_PASSWORD, "ks-password-needed-by-gradle");
  for (const secretKey of [
    "RELEASE_S3_SECRET_KEY",
    "APP_JWT_SECRET",
    "DB_PASSWORD",
    "SSHPASS",
    "MEDIA_ACCESS_KEY",
    "MEDIA_SECRET_KEY",
    "SNAPSHOT_CLIENT_TOKEN",
    "SNAPSHOT_SIGNING_SECRET",
    "SEC_AUDIT_HMAC_KEY",
    "TURNSTILE_SECRET_KEY",
    "CUSTOM_SERVICE_API_KEY",
  ]) {
    assert.equal(secretKey in clean, false, `${secretKey} must be stripped from build env`);
  }
  assert.match(clean.GRADLE_OPTS, /-Dorg\.gradle\.daemon=false/);
});

test("verifyReleaseApkSignature uses bounded process tree and reaps hanging child processes on timeout", async () => {
  if (process.platform !== "win32") return;
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), "terax-apksigner-test-"));
  const pidFile = path.join(tmpDir, "grandchild.pid");
  const fakeApk = path.join(tmpDir, "dummy.apk");
  const helperJs = path.join(tmpDir, "hang_helper.js");
  const stubBat = path.join(tmpDir, "apksigner.bat");
  fs.writeFileSync(fakeApk, "dummy");
  fs.writeFileSync(
    helperJs,
    [
      'const fs = require("node:fs");',
      'const { spawn } = require("node:child_process");',
      'const child = spawn(process.execPath, ["-e", "setTimeout(() => {}, 30000)"], { stdio: "ignore", windowsHide: true });',
      'fs.writeFileSync(process.argv[2], String(child.pid), "utf8");',
      "setTimeout(() => {}, 30000);",
    ].join("\n"),
    "utf8",
  );
  fs.writeFileSync(stubBat, `@echo off\r\n"${process.execPath}" "${helperJs}" "${pidFile}"\r\n`, "utf8");
  try {
    await assert.rejects(
      () => verifyReleaseApkSignature(fakeApk, { apksignerPath: stubBat, timeoutMs: 1200 }),
      /超过 1200ms/,
    );
    await new Promise((r) => setTimeout(r, 400));
    assert.equal(fs.existsSync(pidFile), true, "grandchild PID file must have been written");
    const grandchildPid = Number(fs.readFileSync(pidFile, "utf8").trim());
    assert.ok(Number.isInteger(grandchildPid) && grandchildPid > 0);
    let alive = false;
    try {
      process.kill(grandchildPid, 0);
      alive = true;
    } catch {
      alive = false;
    }
    assert.equal(alive, false, `grandchild PID ${grandchildPid} leaked after apksigner timeout`);
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
  }
});

test("build_mobile_apk.js fails closed when MOBILE_API_BASE is missing, HTTP, or any IPv4/IPv6 loopback host", () => {
  for (const badUrl of [
    "http://127.0.0.1:9811/api/terax",
    "https://[::1]/api/terax",
    "https://127.0.0.2/api/terax",
    "https://localhost./api/terax",
    "https://[::ffff:127.0.0.1]/api/terax",
    "https://0.0.0.0/api/terax",
    "https://[::]/api/terax",
  ]) {
    const res = spawnSync(process.execPath, [path.join(__dirname, "build_mobile_apk.js"), "--api-base", badUrl], {
      encoding: "utf8",
      env: { ...process.env, MOBILE_API_BASE: "", TERAX_API_BASE: "" },
      timeout: 10000,
    });
    assert.notEqual(res.status, 0, `${badUrl} must be rejected by build_mobile_apk.js`);
    assert.throws(
      () => validateHttpUrl(badUrl, "MOBILE_API_BASE", { rejectLoopback: true }),
      /https:\/\/|回环/,
      `${badUrl} must be rejected by validateHttpUrl`,
    );
  }
});

test("verifyApkCertOutput rejects Android Debug keystore and enforces pinned SHA-256", () => {
  const debugOut = [
    "Signer #1 certificate DN: C=US, O=Android, CN=Android Debug",
    "Signer #1 certificate SHA-256 digest: " + "a".repeat(64),
  ].join("\n");
  assert.throws(() => verifyApkCertOutput(debugOut), /Android Debug/);

  const prodHash = "1".repeat(64);
  const prodOut = [
    "Signer #1 certificate DN: CN=TeraX Release, O=TeraX",
    "Signer #1 certificate SHA-256 digest: " + prodHash,
  ].join("\n");
  const parsed = verifyApkCertOutput(prodOut, { expectedCertSha256: prodHash });
  assert.deepEqual(parsed.certSha256s, [prodHash]);
  assert.throws(() => verifyApkCertOutput(prodOut, { expectedCertSha256: "2".repeat(64) }), /不匹配/);
});
