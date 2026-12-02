@echo off
setlocal enabledelayedexpansion

rem Always run from the directory of this script (cli folder)
cd /d "%~dp0"

rem Usage:
rem   build.bat               - build labops.exe for current Windows host
rem   build.bat all           - cross-compile all platform binaries (labops-linux-amd64, labops-darwin-amd64, labops-windows-amd64.exe)
rem   build.bat clean         - remove built binaries

set "ARG=%~1"
set "TARGET_ENV=dev"

if /I "%ARG%"=="clean" (
    echo Cleaning built binaries...
    del /f /q labops labops.exe labops-linux-amd64 labops-darwin-amd64 labops-windows-amd64.exe 2>nul
    goto :end
)

if exist "..\next-app\package.json" (
    where npm.cmd >nul 2>&1
    if not errorlevel 1 (
        echo Building static UI ^(next-app\out^)...
        pushd "..\next-app"
        if not exist "node_modules" call npm.cmd ci
        call npm.cmd run build
        if errorlevel 1 (
            popd
            exit /b 1
        )
        popd
    )
    if exist "..\next-app\out" (
        rmdir /s /q "internal\ui\dist" 2>nul
        mkdir "internal\ui\dist"
        xcopy /e /i /y /q "..\next-app\out\*" "internal\ui\dist\" >nul
    )
)

if /I "%ARG%"=="all" (
    set "ALL_ENV=%~2"
    if "!ALL_ENV!"=="" set "ALL_ENV=dev"
    echo Building all target architectures for channel [!ALL_ENV!]...
    call :build_one linux amd64 labops-linux-amd64 !ALL_ENV!
    call :build_one darwin amd64 labops-darwin-amd64 !ALL_ENV!
    call :build_one windows amd64 labops-windows-amd64.exe !ALL_ENV!
    goto :end
)

if /I "%ARG%"=="linux" (
    set "LIN_ENV=%~2"
    if "!LIN_ENV!"=="" set "LIN_ENV=dev"
    echo Building labops for Linux amd64 [channel: !LIN_ENV!]...
    call :build_one linux amd64 labops-linux !LIN_ENV!
    copy /y labops-linux labops >nul 2>&1
    goto :end
)

if not "%ARG%"=="" (
    set "TARGET_ENV=%ARG%"
)

echo Building labops.exe for Windows host [channel: %TARGET_ENV%]...
call :build_one windows amd64 labops.exe %TARGET_ENV%
copy /y labops.exe labops-windows-amd64.exe >nul 2>&1
goto :end

rem ------------------------------------------------------------
rem Subroutine to compile for GOOS/GOARCH with injected build ldflags
rem ------------------------------------------------------------
:build_one
set "GOOS=%1"
set "GOARCH=%2"
set "OUT=%3"
set "ENV_NAME=%4"

set "BUILD_CDN=https://d3rqfqpemi0u1s.cloudfront.net"
if not "%CONTENT_PUBLIC_BASE_URL%"=="" (
    set "BUILD_CDN=%CONTENT_PUBLIC_BASE_URL%"
)
if not "%CDN_URL%"=="" (
    set "BUILD_CDN=%CDN_URL%"
)

set "BUILD_REGISTRY=public.ecr.aws/i9t1l0m7"
if not "%ECR_PUBLIC_REGISTRY%"=="" (
    set "BUILD_REGISTRY=%ECR_PUBLIC_REGISTRY%"
)

echo Building %OUT% for %GOOS%/%GOARCH% [channel: %ENV_NAME%, registry: %BUILD_REGISTRY%, cdn: %BUILD_CDN%]...
set "CGO_ENABLED=0"
go build -ldflags="-s -w -X main.defaultChannel=%ENV_NAME% -X main.defaultRegistry=%BUILD_REGISTRY% -X main.defaultCDNURL=%BUILD_CDN%" -trimpath -o "%OUT%" .
if errorlevel 1 (
    echo [ERROR] Failed to build %OUT%
    exit /b 1
)
exit /b 0

:end
echo Build complete.
exit /b 0