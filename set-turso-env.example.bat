@echo off
rem ============================================================
rem  Turso credentials for Swiki - LOCAL ONLY, never commit this.
rem  If this file is missing, copy set-turso-env.example.bat and
rem  fill in your freshly rotated Turso token.
rem ============================================================

rem Paste your rotated Turso token here:
set "SWIKI_TURSO_TOKEN=PASTE_YOUR_NEW_TURSO_TOKEN_HERE"

rem Optional API settings (leave commented to use defaults):
rem set "SWIKI_AUTH_TOKEN=your-api-bearer-token"
rem set "SWIKI_CORS_ORIGINS=https://your-frontend.example"

if "%SWIKI_TURSO_TOKEN%"=="" goto :missing
if /I "%SWIKI_TURSO_TOKEN%"=="PASTE_YOUR_NEW_TURSO_TOKEN_HERE" goto :placeholder
exit /b 0

:missing
echo ERROR: SWIKI_TURSO_TOKEN is empty in set-turso-env.bat
exit /b 1

:placeholder
echo ERROR: Edit set-turso-env.bat and replace the placeholder with your real Turso token.
exit /b 1
