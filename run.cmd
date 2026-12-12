@echo off
setlocal

rem Load Turso credentials into the environment first. The app only
rem reads SWIKI_TURSO_TOKEN, so this must run before the app starts.
call "%~dp0set-turso-env.bat"
if errorlevel 1 (
    echo.
    echo Startup aborted: Turso credentials are not configured.
    exit /b 1
)

if not defined SWIKI_TURSO_TOKEN (
    echo ERROR: SWIKI_TURSO_TOKEN is not set.
    echo Edit set-turso-env.bat and add your Turso token.
    exit /b 1
)

powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0run.ps1" %*
