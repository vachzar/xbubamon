@echo off
setlocal
echo ========================================
echo   XBubamon - Build Script
echo   Copyright (C) 2026 by JARxAI
echo ========================================
echo.

cd /d "%~dp0"

where go >nul 2>&1
if errorlevel 1 (
    echo [ERROR] Go not found in PATH!
    echo Please install Go 1.22+ from https://go.dev/dl/
    pause
    exit /b 1
)

set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0

REM The comctl32 v6 manifest is required: without it the tray icon fails to
REM initialise. rsrc.syso is committed, so an offline build still works.
echo [1/3] Generating resource section (icon + manifest)...
go run github.com/akavel/rsrc@latest -manifest app.manifest -ico icon.ico -o rsrc.syso -arch amd64
if errorlevel 1 (
    if exist rsrc.syso (
        echo       [WARN] Could not refresh rsrc.syso, keeping the committed copy.
    ) else (
        echo [ERROR] Failed to generate rsrc.syso!
        pause
        exit /b 1
    )
)
echo       Done!

echo [2/3] Building XBubamon.exe...
if not exist dist mkdir dist
go build -trimpath -ldflags "-H windowsgui -s -w" -o dist\XBubamon.exe .
if errorlevel 1 (
    echo [ERROR] Build failed!
    pause
    exit /b 1
)
echo       Done!

echo [3/3] Build complete!
echo.
echo ========================================
echo   EXE location: dist\XBubamon.exe
echo ========================================
echo.
pause
