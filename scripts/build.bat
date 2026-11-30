@echo off
setlocal
if not "%~2"=="" goto usage
if "%~1"=="" goto build
if /i "%~1"=="amd64" goto build
if /i "%~1"=="arm64" goto build

:usage
echo %~nx0 [amd64^|arm64]
exit /b 2

:build
set "builder=powershell.exe"
where /q pwsh.exe
if not errorlevel 1 set "builder=pwsh.exe"
set "archArg="
if not "%~1"=="" set "archArg=-Arch %~1"
%builder% -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "%~dp0package.ps1" -BinaryOnly %archArg%
exit /b %errorlevel%
