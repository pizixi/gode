@echo off
setlocal
set "GOROOT="
set "GOOS=windows"
set "CGO_ENABLED=0"
if not "%~2"=="" goto usage
set "targetArch=%~1"
set "GOARCH="
for /f %%A in ('go env GOHOSTARCH') do set "GOARCH=%%A"
if not defined GOARCH exit /b 1
if not defined targetArch set "targetArch=%GOARCH%"
if "%targetArch%"=="amd64" goto build
if "%targetArch%"=="arm64" goto build

:usage
echo %~nx0 [amd64^|arm64]
exit /b 2

:build
pushd "%~dp0..\mygo" || exit /b 1
go tool mygo build -platform "windows/%targetArch%" -skip-installer -o "../target/build"
set "result=%errorlevel%"
popd
exit /b %result%
