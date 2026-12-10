const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { setTimeout: delay } = require("node:timers/promises");

const {
  parseArgs,
  pickLDDeviceSerial,
  isLDPlayerDevice,
  quoteWindowsBatchToken,
  buildWindowsBatchCommandLine,
  spawnFlutterCommand,
  killProcessTree,
  hasWorkspacePackageConfig,
  runBoundedFlutterCommand,
} = require("./run_ldplayer_dev");

function isPidAlive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err && err.code === "EPERM";
  }
}

test("#2 parseArgs supports pnpm leading -- and secondary passthrough --", () => {
  const r1 = parseArgs(["--", "--index", "1"], {});
  assert.equal(r1.index, 1);
  assert.deepEqual(r1.flutterArgs, []);

  const r2 = parseArgs(["--", "--check"], {});
  assert.equal(r2.checkOnly, true);
  assert.deepEqual(r2.flutterArgs, []);

  const r3 = parseArgs(["--", "--index", "1", "--", "--flavor", "dev"], {});
  assert.equal(r3.index, 1);
  assert.deepEqual(r3.flutterArgs, ["--flavor", "dev"]);

  const r4 = parseArgs(["--", "--", "--check"], {});
  assert.equal(r4.checkOnly, false);
  assert.deepEqual(r4.flutterArgs, ["--check"]);

  const r5 = parseArgs(["--", "--no-enable-impeller"], {});
  assert.deepEqual(r5.flutterArgs, ["--no-enable-impeller"]);
});

test("#3 & #2(recheck) pickLDDeviceSerial never hijacks another emulator or third-party AVD", () => {
  const devices = [{ serial: "emulator-5554", state: "device" }];
  assert.equal(pickLDDeviceSerial(devices, 1), null);
  assert.equal(pickLDDeviceSerial(devices, 0), "emulator-5554");

  // Single LD instance #0 offline while Android Studio AVD on emulator-5556 is online -> must NEVER pick emulator-5556!
  const avdOnly = [{ serial: "emulator-5556", state: "device" }];
  assert.equal(pickLDDeviceSerial(avdOnly, 0), null);

  const multi = [
    { serial: "emulator-5554", state: "device" },
    { serial: "emulator-5556", state: "device" },
  ];
  assert.equal(pickLDDeviceSerial(multi, 1), "emulator-5556");
  assert.equal(pickLDDeviceSerial(multi, 2), null);
});

test("#6 hasWorkspacePackageConfig detects mobile_app workspace root package_config.json", () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "terax-ld-pkgcfg-"));
  const appDir = path.join(root, "apps", "terax_mobile");
  try {
    fs.mkdirSync(appDir, { recursive: true });
    assert.equal(hasWorkspacePackageConfig(root, appDir), false);

    fs.mkdirSync(path.join(root, ".dart_tool"), { recursive: true });
    fs.writeFileSync(path.join(root, ".dart_tool", "package_config.json"), "{}");
    assert.equal(hasWorkspacePackageConfig(root, appDir), true);

    fs.rmSync(path.join(root, ".dart_tool"), { recursive: true, force: true });
    fs.mkdirSync(path.join(appDir, ".dart_tool"), { recursive: true });
    fs.writeFileSync(path.join(appDir, ".dart_tool", "package_config.json"), "{}");
    assert.equal(hasWorkspacePackageConfig(root, appDir), true);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test("Automatic LDPlayer selection requires successful positive identity evidence", () => {
  const probe = (result) => isLDPlayerDevice("unused-adb", "emulator-5554", () => result);
  assert.equal(probe({ status: 1, stdout: "LD=running\nPROD=dnplayer\n" }), false);
  assert.equal(probe({ status: null, stdout: "" }), false);
  assert.equal(probe({ status: 0, stdout: "" }), false);
  assert.equal(probe({ status: 0, stdout: "LD=\r\nPROD=\r\nAVD=Pixel_9\r\n" }), false);
  assert.equal(probe({ status: 0, stdout: "LD=\nPROD=\nAVD=\n" }), false);
  assert.equal(probe({ status: 0, stdout: "LD=running\r\nPROD=\r\nAVD=\r\n" }), true);
  assert.equal(probe({ status: 0, stdout: "LD=\nPROD=dnplayer\nAVD=\n" }), true);

  const devices = [
    { serial: "emulator-5554", state: "device" },
    { serial: "127.0.0.1:5555", state: "device" },
  ];
  const failed = () => probe({ status: 1, stdout: "" });
  assert.equal(pickLDDeviceSerial(devices, 0, failed), null);
  const verified = (serial) => probe(serial.startsWith("127.")
    ? { status: 0, stdout: "PROD=dnplayer\n" }
    : { status: 1, stdout: "" });
  assert.equal(pickLDDeviceSerial(devices, 0, verified), "127.0.0.1:5555");
});

test("#1 quoteWindowsBatchToken rejects control chars and raw double quotes", () => {
  assert.throws(() => quoteWindowsBatchToken('a"&ver'), /双引号/);
  assert.throws(() => quoteWindowsBatchToken("a\r\nver"), /控制字符/);
  const line = buildWindowsBatchCommandLine("C:\\My Tools\\fake flutter.cmd", ["--dart-define=A=1&ver", "x %OS% y"]);
  assert.ok(line.startsWith('"') && line.endsWith('"'));
  assert.ok(line.includes('^%'));
});

test("#1 Windows batch stub with spaces passes &ver / | / ^ / %OS% / spaces without CMD injection", { skip: process.platform !== "win32" }, async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "tx bat space "));
  try {
    const dumpJs = path.join(dir, "dump args.js");
    const bat = path.join(dir, "fake flutter.cmd");
    fs.writeFileSync(dumpJs, "console.log(JSON.stringify(process.argv.slice(2)));\n");
    fs.writeFileSync(bat, `@echo off\r\n"${process.execPath}" "${dumpJs}" %*\r\n`);

    const expected = [
      "--dart-define=FOO=a&ver",
      "arg with spaces & ver",
      "pipe|less<more>hat^semi;comma",
      "percent_%OS%_end",
      "C:\\path\\with\\trailing\\",
    ];

    const output = await new Promise((resolve, reject) => {
      const child = spawnFlutterCommand(bat, expected, dir, { stdio: ["ignore", "pipe", "pipe"], windowsHide: true });
      let stdout = "";
      let stderr = "";
      child.stdout.on("data", (d) => (stdout += d.toString()));
      child.stderr.on("data", (d) => (stderr += d.toString()));
      child.on("error", reject);
      child.on("close", (code) => resolve({ code, stdout, stderr }));
    });

    assert.equal(output.code, 0, `stderr=${output.stderr}`);
    assert.ok(!/Microsoft Windows/i.test(output.stdout), `CMD executed ver! stdout=${output.stdout}`);
    assert.deepEqual(JSON.parse(output.stdout.trim()), expected);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("#4 & #5 killProcessTree and runBoundedFlutterCommand terminate Windows grandchild processes", { skip: process.platform !== "win32" }, async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "tx tree kill "));
  try {
    const pidFile = path.join(dir, "grandchild.pid");
    const sleeperJs = path.join(dir, "sleeper.js");
    const bat = path.join(dir, "hang flutter.cmd");
    fs.writeFileSync(
      sleeperJs,
      `const fs = require("node:fs"); fs.writeFileSync(${JSON.stringify(pidFile)}, String(process.pid)); setInterval(() => {}, 10000);\n`,
    );
    fs.writeFileSync(bat, `@echo off\r\n"${process.execPath}" "${sleeperJs}"\r\n`);

    // Part A: manual abort via killProcessTree
    const child = spawnFlutterCommand(bat, [], dir, { stdio: "ignore", windowsHide: true });
    let grandchildPid = 0;
    for (let i = 0; i < 40 && !grandchildPid; i++) {
      if (fs.existsSync(pidFile)) {
        grandchildPid = Number(fs.readFileSync(pidFile, "utf8").trim());
      }
      if (!grandchildPid) await delay(100);
    }
    assert.ok(grandchildPid > 0 && isPidAlive(grandchildPid), "grandchild process should be running");
    killProcessTree(child, "SIGTERM");
    await delay(300);
    assert.equal(isPidAlive(grandchildPid), false, "grandchild process must be terminated with parent CMD");

    // Part B: bounded pub get timeout kills grandchild process tree
    fs.rmSync(pidFile, { force: true });
    const res = await runBoundedFlutterCommand(bat, [], dir, { timeoutMs: 900, stdio: "ignore" });
    assert.equal(res.timedOut, true);
    assert.equal(res.code, 124);
    await delay(300);
    if (fs.existsSync(pidFile)) {
      const timedOutGrandchild = Number(fs.readFileSync(pidFile, "utf8").trim());
      assert.equal(isPidAlive(timedOutGrandchild), false, "timed-out grandchild must be terminated");
    }

    // Part C (#1 recheck): parent CMD exits IMMEDIATELY after spawning detached `start /b` background grandchild (5s)
    // Win32 Job Object must STILL enforce 1000ms timeout promptly and kill the orphaned grandchild!
    const detachPidFile = path.join(dir, "detached.pid");
    const detachJs = path.join(dir, "detached.js");
    const detachBat = path.join(dir, "detach_parent_exit.cmd");
    fs.writeFileSync(
      detachJs,
      `const fs = require("node:fs"); fs.writeFileSync(${JSON.stringify(detachPidFile)}, String(process.pid)); setTimeout(() => {}, 5000);\n`,
    );
    fs.writeFileSync(detachBat, `@echo off\r\nstart "" /b "${process.execPath}" "${detachJs}"\r\nexit /b 0\r\n`);

    const t0 = Date.now();
    const detachRes = await runBoundedFlutterCommand(detachBat, [], dir, { timeoutMs: 1000, stdio: "ignore" });
    const elapsed = Date.now() - t0;
    assert.equal(detachRes.timedOut, true);
    assert.equal(detachRes.code, 124);
    assert.ok(elapsed < 3200, `Expected prompt Job Object timeout (~1s), got ${elapsed}ms`);
    assert.ok(fs.existsSync(detachPidFile), "detached grandchild should have started");
    const detachPid = Number(fs.readFileSync(detachPidFile, "utf8").trim());
    assert.ok(detachPid > 0);
    await delay(250);
    assert.equal(isPidAlive(detachPid), false, "orphaned detached grandchild must be terminated after parent exit");
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

function waitForChild(child, timeoutMs = 8000) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      killProcessTree(child);
      reject(new Error("Managed command did not exit within test deadline"));
    }, timeoutMs);
    child.once("error", (err) => { clearTimeout(timer); reject(err); });
    child.once("close", (code) => { clearTimeout(timer); resolve(code); });
  });
}

test("Interactive command exit reaps background descendants and preserves root exit code", { skip: process.platform !== "win32" }, async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "tx command lifetime "));
  let child;
  try {
    const pidFile = path.join(dir, "worker.pid");
    const worker = path.join(dir, "worker.js");
    const parent = path.join(dir, "parent.js");
    const bat = path.join(dir, "interactive.cmd");
    fs.writeFileSync(worker, `require('node:fs').writeFileSync(${JSON.stringify(pidFile)},String(process.pid));setInterval(()=>{},1000);`);
    fs.writeFileSync(parent, `
      const fs=require('node:fs');
      const child=require('node:child_process').spawn(process.execPath,[${JSON.stringify(worker)}],{detached:true,stdio:'ignore'});
      child.unref();
      const poll=setInterval(()=>{if(fs.existsSync(${JSON.stringify(pidFile)})){clearInterval(poll);process.exit(Number(process.argv[2]));}},10);
    `);
    fs.writeFileSync(bat, `@echo off\r\n"${process.execPath}" "${parent}" %*\r\n`);
    for (const exitCode of [0, 17]) {
      fs.rmSync(pidFile, { force: true });
      const start = Date.now();
      child = spawnFlutterCommand(bat, [String(exitCode)], dir, { stdio: "ignore", windowsHide: true });
      assert.equal(await waitForChild(child), exitCode);
      assert.ok(Date.now() - start < 7000, "Normal exit must not wait for the persistent worker");
      assert.ok(fs.existsSync(pidFile), "Background worker must actually have started");
      const pid = Number(fs.readFileSync(pidFile, "utf8"));
      assert.equal(isPidAlive(pid), false, "No worker survives a completed interactive command");
    }
  } finally {
    if (child) killProcessTree(child);
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test("Managed interactive command preserves hot reload input and output", { skip: process.platform !== "win32" }, async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "tx hot reload "));
  let child;
  try {
    const echo = path.join(dir, "echo.js");
    const bat = path.join(dir, "flutter.cmd");
    fs.writeFileSync(echo, "let s='';process.stdin.setEncoding('utf8');process.stdin.on('data',c=>s+=c);process.stdin.on('end',()=>process.stdout.write(JSON.stringify(s)));");
    fs.writeFileSync(bat, `@echo off\r\n"${process.execPath}" "${echo}"\r\n`);
    child = spawnFlutterCommand(bat, [], dir, { stdio: ["pipe", "pipe", "pipe"], windowsHide: true });
    let output = "";
    child.stdout.on("data", (chunk) => { output += chunk; });
    child.stderr.resume();
    const done = waitForChild(child);
    child.stdin.end("rRq\n");
    assert.equal(await done, 0);
    assert.equal(JSON.parse(output.trim()), "rRq\n");
  } finally {
    if (child) killProcessTree(child);
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
