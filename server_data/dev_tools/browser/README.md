# Windows 浏览器自动化托管

用现有 Windows Node LTS 运行浏览器脚本。Windows PowerShell 随系统提供, 无需安装包或注册计划任务。

```powershell
node server_data/dev_tools/browser/run.mjs -- tests/scripts/group_click_copy_browser.mjs
node server_data/dev_tools/browser/run.mjs --timeout-ms 600000 --verbose -- tests/scripts/display_preferences_browser.mjs .agent_tmp/20261027_display
```

从其他项目运行时明确工作目录, 脚本和脚本参数放在 `--` 后:

```powershell
node /path/to/terax/server_data/dev_tools/browser/run.mjs --cwd /path/to/target-project -- .agent_tmp/20261027_ui/shot.mjs
```

默认总时限为 5 分钟, 可通过 `--timeout-ms` 调整为 100ms 至 1 小时。时限从托管脚本开始执行时计算, 不包含 PowerShell 加载和 C# 编译时间。输出位于目标项目 `.agent_tmp/YYYYMMDD_browser_run_*/`, 包含完整日志、运行配置、进程回收结果和 README。默认显示简短摘要, `--verbose` 在完成后打印完整脚本日志。

入口在 Windows 10/Server 2016 及更新系统创建不可继承的 Job Object, 设置 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, 通过 `PROC_THREAD_ATTRIBUTE_JOB_LIST` 在创建 Node 时原子加入 Job, 再恢复挂起线程。Node 通过标准子进程接口启动的浏览器及其后代继承 Job, 不允许 breakaway。正常结束、异常退出、超时或取消均回收 Job 内的剩余进程, 并核验 ActiveProcesses 为 0。托管入口被强杀时由 supervisor 或 Windows 关闭 Job 句柄触发回收; supervisor 被强杀时由 Windows 回收。此机制不依赖脚本的 `finally` 能否执行, 不按进程名扫描或结束其他任务。强杀时状态文件可能停在 running, 不能仅凭文件宣称已退出; 故障测试独立核验本次 PID 已消失。

WSL 启动时直接调用 Windows `node.exe` 和 Windows 脚本路径, 不再增加 `cmd /c start`、WMI 或脱离托管的启动器。WSL 侧断连而 Windows 入口仍存活时, Windows 侧总时限继续生效; 这不代表能立即检测到每一种 WSL 中断。新截图脚本仍应在 `finally` 中有界调用 `Browser.close` 并关闭 CDP, 避免正常结束也依赖强制回收。

每次使用独立 `--user-data-dir` 和随机调试端口, profile 放本次任务目录。禁止连接真实浏览器后发送 `Browser.close`, 或连接外部 CDP 后宣称其进程已受本入口管理。不得启动持久服务、真实登录、生产操作或用户常驻浏览器来测试此工具。历史 profile 保留, 此入口不自动删除数据。

已有脚本通过本入口运行即可受到保护, 不必重写其断言。绕过入口直接运行旧脚本仍可能留下进程。

定向故障验证:

```powershell
node --test tests/scripts/browser_supervisor.test.mjs
```

实现依据: [Microsoft Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects), [CreateProcessW](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-createprocessw)。
