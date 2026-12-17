@echo off
setlocal
rem Prefer the native OS architecture when a 32-bit Agent runs under WOW64.
rem Only select known filenames; the caller's working directory stays intact.
set "arch=%PROCESSOR_ARCHITECTURE%"
if defined PROCESSOR_ARCHITEW6432 set "arch=%PROCESSOR_ARCHITEW6432%"
set "exe="
if /I "%arch%"=="ARM64" set "exe=qiushi-windows-arm64.exe"
if /I "%arch%"=="AMD64" set "exe=qiushi-windows-amd64.exe"
if not defined exe (
  echo Unsupported Windows architecture. 1>&2
  exit /b 1
)
rem Keep the CLI's JSON on stdout and preserve its exit code for the Agent.
"%~dp0%exe%" %*
exit /b %errorlevel%
