@echo off
setlocal EnableExtensions
pushd "%~dp0" || exit /b 1
set "result=1"
where pnpm >nul 2>&1
if errorlevel 1 (
  echo [ERROR] pnpm was not found. Install Node.js and pnpm first.
  goto :done
)
echo [1/2] Installing dependencies...
call pnpm install --frozen-lockfile
if errorlevel 1 goto :done
echo [2/2] Building Windows x64 installer and portable EXE...
call pnpm desktop:build
if errorlevel 1 goto :done
echo [OK] Installer and portable EXE: "%CD%\release"
set "result=0"
:done
if not "%result%"=="0" echo [ERROR] Build failed. See the messages above.
popd
if /i not "%~1"=="--no-pause" pause
exit /b %result%
