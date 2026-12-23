@echo off
setlocal EnableExtensions
pushd "%~dp0" || exit /b 1
set "result=1"
where pnpm >nul 2>&1
if errorlevel 1 (
  echo [ERROR] pnpm was not found. Install Node.js and pnpm first.
  goto :done
)
if not defined JAVA_HOME if exist "%ProgramFiles%\Android\Android Studio\jbr\bin\java.exe" set "JAVA_HOME=%ProgramFiles%\Android\Android Studio\jbr"
if defined JAVA_HOME if not exist "%JAVA_HOME%\bin\java.exe" (
  echo [ERROR] JAVA_HOME does not point to a valid JDK.
  goto :done
)
if not defined JAVA_HOME (
  where java >nul 2>&1
  if errorlevel 1 (
    echo [ERROR] Install the Android Studio JDK or set JAVA_HOME.
    goto :done
  )
)
echo [1/2] Installing dependencies...
call pnpm install --frozen-lockfile
if errorlevel 1 goto :done
echo [2/2] Building Android debug APK...
call pnpm android:build
if errorlevel 1 goto :done
if not exist "android\app\build\outputs\apk\debug\app-debug.apk" goto :done
echo [OK] "%CD%\android\app\build\outputs\apk\debug\app-debug.apk"
set "result=0"
:done
if not "%result%"=="0" echo [ERROR] Build failed. See the messages above.
popd
if /i not "%~1"=="--no-pause" pause
exit /b %result%
