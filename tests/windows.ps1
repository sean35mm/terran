#Requires -Version 7.0
# Run in a separate pwsh process. Never point either program at the real profile.
$ErrorActionPreference = 'Stop'
if (!$IsWindows) { throw 'Run this check in native Windows PowerShell 7' }
$cli = (Resolve-Path "$PSScriptRoot/../bin/terran.exe").Path
$mcp = (Resolve-Path "$PSScriptRoot/../bin/terran-mcp.exe").Path
$root = Join-Path ([IO.Path]::GetTempPath()) "Terran $([guid]::NewGuid())"
$saved = @{}
foreach ($key in 'USERPROFILE','HOME','XDG_CONFIG_HOME','XDG_STATE_HOME','CODEX_HOME') {
    $saved[$key] = [Environment]::GetEnvironmentVariable($key)
}
function Invoke-Terran([int]$expected, [string[]]$arguments) {
    $output = & $cli @arguments --json 2>$null
    if ($LASTEXITCODE -ne $expected) { throw "$arguments exited $LASTEXITCODE instead of $expected`: $output" }
    $output | ConvertFrom-Json
}
try {
    New-Item -Type Directory $root | Out-Null
    $sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    # Elevated runners can create files owned by Administrators. Give this
    # test process and its children the default owner of a normal user session.
    if ((Get-Acl $root).GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $sid) {
        Write-Host 'Test directory is group-owned; using the runner account for new files'
        Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Security.Principal;
public static class TestOwner {
    [DllImport("advapi32.dll", SetLastError = true)]
    static extern bool SetTokenInformation(IntPtr token, int kind, ref IntPtr owner, int size);
    public static void UseCurrentUser() {
        using var id = WindowsIdentity.GetCurrent(TokenAccessLevels.Query | TokenAccessLevels.AdjustDefault);
        var bytes = new byte[id.User.BinaryLength];
        id.User.GetBinaryForm(bytes, 0);
        var pin = GCHandle.Alloc(bytes, GCHandleType.Pinned);
        try {
            var owner = pin.AddrOfPinnedObject();
            if (!SetTokenInformation(id.Token, 4 /* TokenOwner */, ref owner, IntPtr.Size))
                throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
        } finally { pin.Free(); }
    }
}
'@
        [TestOwner]::UseCurrentUser()
    }
    icacls $root /inheritance:r /grant:r "*${sid}:(OI)(CI)F" | Out-Null
    if ($LASTEXITCODE) { throw 'Cannot isolate the test directory' }
    $env:USERPROFILE = "$root\test profile"
    $env:HOME = "$root\wrong home"
    $env:XDG_CONFIG_HOME = $env:XDG_STATE_HOME = $env:CODEX_HOME = $null
    $repo = "$root\test catalog"
    New-Item -Type Directory -Path $env:USERPROFILE,"$repo\skills\demo" | Out-Null
    if ((Get-Acl $repo).GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $sid) {
        throw 'The test catalog must belong to the current user'
    }
    Set-Content "$repo\skills\demo\SKILL.md" "---`nname: demo`ndescription: fixture`n---`nexample"
    Set-Content "$repo\doc" 'first'
    Set-Content "$repo\terran.json" @'
{"schema_version":2,"id":"test","version":"1",
 "instructions":[{"target":"claude-global","source":"doc"},{"target":"codex-global","source":"doc"}],
 "projections":[{"skill":"demo","source":"skills/demo","targets":["agents"],"platforms":["windows"]}]}
'@
    $null = Invoke-Terran 0 @('enroll','--repo',$repo,'--name','pc')
    $plan = Invoke-Terran 0 @('plan')
    if ($plan.actions.Count -ne 3 -or $plan.digest -notmatch '^[a-f0-9]{64}$') { throw 'Invalid first plan' }
    $claude = "$env:USERPROFILE\.claude\CLAUDE.md"
    $codex = "$env:USERPROFILE\.codex\AGENTS.md"
    $receipt = "$env:USERPROFILE\.local\state\terran\receipt.json"
    New-Item -Type Directory "$env:USERPROFILE\.claude" | Out-Null
    Set-Content $claude 'original'
    $stale = Invoke-Terran 1 @('apply','--expect',$plan.digest)
    if ($stale.error.code -ne 'plan_changed' -or (Test-Path $receipt)) { throw 'Accepted stale plan' }
    $collision = Invoke-Terran 3 @('plan')
    $null = Invoke-Terran 0 @('apply','--expect',$collision.digest,'--decide','instruction/claude-global=replace')
    if ((Get-Content $claude) -ne 'first' -or (Get-Content $codex) -ne 'first' -or (Test-Path $env:HOME) -or
        !(Test-Path "$env:USERPROFILE\.agents\skills\demo\SKILL.md")) { throw 'Incorrect Windows targets' }
    $previous = (Get-FileHash $receipt).Hash
    Set-Content "$repo\doc" 'second'
    $update = Invoke-Terran 0 @('plan')
    $busy = [IO.File]::Open($codex, 'Open', 'Read', 'Read')
    try { $null = Invoke-Terran 1 @('apply','--expect',$update.digest) } finally { $busy.Dispose() }
    if ((Get-Content $claude) -ne 'first' -or (Get-FileHash $receipt).Hash -ne $previous) { throw 'Rollback failed' }
    $null = Invoke-Terran 0 @('apply','--expect',$update.digest)
    $summary = Invoke-Terran 0 @('status','--summary')
    if (!$summary.clean -or !$summary.healthy -or $summary.platform -ne 'windows' -or (Get-Content $codex) -ne 'second') {
        throw 'Unhealthy Windows status after retry'
    }
    $responses = @(
        '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{}}}'
        '{"jsonrpc":"2.0","method":"notifications/initialized"}'
        '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"fleet_status","arguments":{"refresh":true}}}'
    ) | & $mcp | ForEach-Object { $_ | ConvertFrom-Json }
    if ($LASTEXITCODE -or $responses[1].result.structuredContent.devices[0].platform -ne 'windows' -or
        !(Test-Path "$env:USERPROFILE\.local\state\terran\observations.json")) { throw 'Windows MCP refresh failed' }
    $env:CODEX_HOME = "$root\junction"
    New-Item -Type Junction -Path $env:CODEX_HOME -Target $repo | Out-Null
    try { $null = Invoke-Terran 1 @('plan') } finally { [IO.Directory]::Delete($env:CODEX_HOME) }
    $env:CODEX_HOME = $null
    icacls $receipt /grant '*S-1-1-0:R' | Out-Null
    if ($LASTEXITCODE) { throw 'Cannot exercise receipt ACL check' }
    if ((Invoke-Terran 1 @('plan')).error.code -ne 'receipt_invalid') { throw 'Accepted a public receipt' }
    'Windows CLI and MCP checks passed'
} finally {
    foreach ($key in $saved.Keys) { [Environment]::SetEnvironmentVariable($key, $saved[$key]) }
    if (Test-Path -LiteralPath $root) { Remove-Item -LiteralPath $root -Recurse -Force }
}
