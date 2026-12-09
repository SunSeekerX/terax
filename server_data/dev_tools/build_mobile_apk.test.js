"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const {
  parseEnvFile,
  parseVersionFromPubspec,
  formatBeijingTime,
  parseCliArgs,
  buildReleaseManifest,
} = require("./build_mobile_apk.js");

test("parseVersionFromPubspec extracts semver and build number", () => {
  assert.deepEqual(parseVersionFromPubspec("name: terax_mobile\nversion: 1.2.3+45\n"), {
    version: "1.2.3",
    buildNumber: "45",
    versionFull: "1.2.3+45",
  });
  assert.deepEqual(parseVersionFromPubspec("name: terax_mobile\n"), {
    version: "1.0.0",
    buildNumber: "1",
    versionFull: "1.0.0+1",
  });
});

test("parseCliArgs handles pnpm leading -- and flags", () => {
  const opts = parseCliArgs([
    "--",
    "--api-base",
    "https://terax.example.com/api/terax",
    "--target-platform=android-arm64",
    "--timeout-sec",
    "600",
    "--skip-pub-get",
  ]);
  assert.equal(opts.apiBase, "https://terax.example.com/api/terax");
  assert.equal(opts.targetPlatform, "android-arm64");
  assert.equal(opts.timeoutSec, 600);
  assert.equal(opts.skipPubGet, true);
});

test("buildReleaseManifest produces clean metadata with SHA-256 and zero private paths", () => {
  const buf = Buffer.from("terax-apk-fixture-bytes");
  const now = new Date("2026-12-09T02:30:00.000Z");
  const m = buildReleaseManifest({
    versionInfo: { version: "1.0.0", buildNumber: "1", versionFull: "1.0.0+1" },
    apkBuffer: buf,
    abiLabel: "arm64",
    now,
  });
  assert.equal(m.versionFull, "1.0.0+1");
  assert.equal(m.latestFileName, "terax_mobile_latest.apk");
  assert.equal(m.fileName, "terax_mobile_v1.0.0_b1.apk");
  assert.equal(m.downloadUrl, "/downloads/terax_mobile_latest.apk");
  assert.equal(m.sizeBytes, buf.length);
  assert.equal(m.sha256.length, 64);
  assert.equal(m.builtAtCST, "2026-12-09 10:30:00 北京时间");
  assert.equal(m.abi, "arm64");
  assert.equal("apiBase" in m, false);
});

test("parseEnvFile ignores comments and strips quotes", () => {
  const parsed = parseEnvFile('# comment\nMOBILE_API_BASE="https://terax.example.com/api/terax"\nEMPTY=\n');
  assert.equal(parsed.MOBILE_API_BASE, "https://terax.example.com/api/terax");
  assert.equal(parsed.EMPTY, "");
});

test("formatBeijingTime converts UTC to UTC+8 with 北京时间 suffix", () => {
  assert.equal(formatBeijingTime(new Date("2026-12-09T00:05:09Z")), "2026-12-09 08:05:09 北京时间");
});
