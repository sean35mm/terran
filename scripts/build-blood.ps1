#Requires -Version 7.0
# Run in an x64 Native Tools shell with Blood, Clang and lld-link on PATH.
$ErrorActionPreference = 'Stop'

Push-Location (Join-Path $PSScriptRoot '../blood')
try {
    New-Item -ItemType Directory -Force ../bin | Out-Null
    blood check
    if ($LASTEXITCODE) { throw 'Blood check failed' }
    blood lint
    if ($LASTEXITCODE) { throw 'Blood lint failed' }
    # The workspace test fixtures are Unix-only. CI runs tests/windows.ps1 instead.
    blood build native.main --release -o ../bin/terran.exe
    if ($LASTEXITCODE) { throw 'CLI build failed' }
    blood build native.server.main --release -o ../bin/terran-mcp.exe
    if ($LASTEXITCODE) { throw 'MCP build failed' }
} finally {
    Pop-Location
}
