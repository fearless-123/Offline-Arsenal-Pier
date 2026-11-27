@echo off
title Pier Build
color 0A
setlocal

set "ROOT=%~dp0"
set "FRONT=%ROOT%frontend"
set "BACK=%ROOT%backend"
set "OUT=%ROOT%dist"

echo ============================================
echo    Pier Build
echo ============================================
echo.

where npm >nul 2>nul
if errorlevel 1 (
    echo [ERROR] npm not found. Install Node.js first.
    pause
    exit /b 1
)
where go >nul 2>nul
if errorlevel 1 (
    echo [ERROR] go not found.
    pause
    exit /b 1
)

echo [0/5] Prepare embedded opencode.exe ...
if exist "%BACK%\embedded\opencode.exe" (
    echo   found backend\embedded\opencode.exe
) else (
    if exist "%OUT%\agent\opencode.exe" (
        copy /Y "%OUT%\agent\opencode.exe" "%BACK%\embedded\opencode.exe" >nul
        echo   copied from dist\agent\opencode.exe
    ) else (
        echo   [WARN] opencode.exe not found.
        echo   Put opencode.exe into backend\embedded\opencode.exe
        echo   or into dist\agent\opencode.exe, then re-run.
        pause
        exit /b 1
    )
)

echo [1/5] Install frontend deps ...
if not exist "%FRONT%\node_modules" (
    pushd "%FRONT%"
    call npm install
    if errorlevel 1 (
        echo [ERROR] npm install failed
        popd
        pause
        exit /b 1
    )
    popd
) else (
    echo   node_modules exists, skip
)

echo [2/5] Build frontend ...
pushd "%FRONT%"
call npm run build
if errorlevel 1 (
    echo [ERROR] frontend build failed
    popd
    pause
    exit /b 1
)
popd

echo [3/5] Embed frontend into backend ...
if not exist "%BACK%\web\dist" mkdir "%BACK%\web\dist"
robocopy "%FRONT%\dist" "%BACK%\web\dist" /MIR /NFL /NDL /NJH /NJS /NP >nul
if errorlevel 8 (
    echo [ERROR] copy frontend failed
    pause
    exit /b 1
)

echo [4/5] Compile pier.exe (frontend + opencode + icon embedded) ...
if not exist "%OUT%" mkdir "%OUT%"
pushd "%BACK%"
set "CGO_ENABLED=0"
set "GOOS=windows"
set "GOARCH=amd64"
go build -trimpath -ldflags "-s -w" -o "%OUT%\pier.exe" .
if errorlevel 1 (
    echo [ERROR] build failed
    popd
    pause
    exit /b 1
)
popd

if not exist "%OUT%\config" mkdir "%OUT%\config"
if not exist "%OUT%\data" mkdir "%OUT%\data"
if not exist "%OUT%\knowledge" mkdir "%OUT%\knowledge"

echo.
echo ============================================
echo Build OK: %OUT%\pier.exe
echo.
echo NOTE: pier.exe is self-contained.
echo   First run: choose a working directory in the browser.
echo ============================================
pause
