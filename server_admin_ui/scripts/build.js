import { execFileSync, spawn } from 'child_process';
import path from 'path';
import fs from 'fs';
import { fileURLToPath } from 'url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

const mode = process.argv[2] || 'development';
const isServe = process.argv[3] === '--serve';

let buildHash = '';
try {
  const getHashScript = path.join(__dirname, 'get_build_hash.js');
  if (fs.existsSync(getHashScript)) {
    // 使用 execFileSync 直接以参数数组调用 node，避免路径含特殊字符时触发 shell 注入
    buildHash = execFileSync(process.execPath, [getHashScript], { encoding: 'utf8' }).trim();
  }
} catch (e) {
  console.log('Warning: Could not get build hash:', e.message);
}

const env = {
  ...process.env,
  NODE_OPTIONS: '--max-old-space-size=4096',
  VITE_BUILD_HASH: buildHash
};

// 构建命令参数（开发模式默认遵循 vite.config.js 的 127.0.0.1 绑定，不强行 --host 暴露局域网）
const args = isServe 
  ? ['--mode', mode]
  : ['build', '--mode', mode];

// 执行 vite 命令
const localVite = path.join(__dirname, '..', 'node_modules', 'vite', 'bin', 'vite.js');
const useLocalBin = fs.existsSync(localVite);
const npmBin = process.platform === 'win32' ? 'npx.cmd' : 'npx';
const viteCommand = useLocalBin ? process.execPath : npmBin;
const viteArgs = useLocalBin ? [localVite, ...args] : ['vite', ...args];
const vite = spawn(viteCommand, viteArgs, {
  env,
  stdio: 'inherit'
});

// 只结算一次:error 与 exit 可能都触发,spawn 失败后不再重复 exit
let settled = false;
const settle = (exitCode) => {
  if (settled) return;
  settled = true;
  process.exit(exitCode);
};

vite.on('error', (err) => {
  console.error('Failed to start vite:', err);
  settle(1);
});

// 子进程退出:被信号终止时 code=null,signal 非空,必须映射为非零失败;
// 否则包装器返回 0,Jenkins 会把残缺或旧 dist 当成功继续打包发布.
vite.on('exit', (code, signal) => {
  if (signal) {
    console.error(`vite killed by signal ${signal}`);
    settle(1);
    return;
  }
  if (code !== 0) {
    settle(code === null ? 1 : code);
  }
});
