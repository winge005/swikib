param(
    [string]$TursoToken = $env:SWIKI_TURSO_TOKEN,
    [string]$AuthToken = $env:SWIKI_AUTH_TOKEN,
    [string]$CorsOrigins = $env:SWIKI_CORS_ORIGINS,
    [switch]$SkipRun
)

$ErrorActionPreference = 'Stop'

if (-not [string]::IsNullOrWhiteSpace($TursoToken)) {
    $env:SWIKI_TURSO_TOKEN = $TursoToken
}

if ([string]::IsNullOrWhiteSpace($env:SWIKI_TURSO_TOKEN)) {
    throw 'SWIKI_TURSO_TOKEN is not set. Start via run.cmd (which calls set-turso-env.bat) or pass -TursoToken.'
}

if (-not [string]::IsNullOrWhiteSpace($AuthToken)) {
    $env:SWIKI_AUTH_TOKEN = $AuthToken
}

if (-not [string]::IsNullOrWhiteSpace($CorsOrigins)) {
    $env:SWIKI_CORS_ORIGINS = $CorsOrigins
}

if ($SkipRun) {
    return
}

Push-Location -LiteralPath $PSScriptRoot
try {
    & go run .
}
finally {
    Pop-Location
}
