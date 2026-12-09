param([Parameter(Mandatory = $true)][string]$ConfigPath)
$ErrorActionPreference = 'Stop'
try {
    $config = Get-Content -LiteralPath $ConfigPath -Raw -Encoding UTF8 | ConvertFrom-Json
    Add-Type -Path (Join-Path $PSScriptRoot 'windows_job.cs')
    $exitCode = [OwnedBrowserJob]::Run($config.executable, [string[]]$config.arguments, $config.cwd, $config.timeoutMs, $config.ownerPid, $config.directory, $config.statePath, $config.cancelPath)
    exit $exitCode
} catch {
    [Console]::Error.WriteLine($_.Exception.ToString())
    [Console]::Error.WriteLine($_.ScriptStackTrace)
    exit 1
}
