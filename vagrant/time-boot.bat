@echo off
setlocal EnableDelayedExpansion

echo ==================================================
echo LabOps Vagrant Boot Timer ^& E2E Test Runner
echo ==================================================
echo Usage:
echo   time-boot.bat             ^(default: bare-VM prod curl^|bash^)
echo   set LABOPS_MODE=local     ^(compile local core + next-app^)
echo ==================================================
echo.

pushd "%~dp0"

set "t_start=%time: =0%"
for /F "tokens=1-4 delims=:.," %%a in ("!t_start!") do (
    set /a "start_time=(((%%a*60)+1%%b-100)*60+1%%c-100)*100+1%%d-100"
)

call vagrant up
if errorlevel 1 (
    echo.
    echo [ERROR] Vagrant startup or provisioning failed.
    popd
    pause
    exit /b 1
)

curl.exe --fail --silent http://localhost:3000/health >nul
if errorlevel 1 (
    echo.
    echo [ERROR] LabOps Core did not respond at http://localhost:3000/health.
    popd
    pause
    exit /b 1
)

echo.
echo Running in-VM E2E verification suite...
call vagrant ssh -c "bash /vagrant/provisioning/test-e2e.sh"
if errorlevel 1 (
    echo.
    echo [ERROR] In-VM E2E verification failed.
    popd
    pause
    exit /b 1
)

set "t_end=%time: =0%"
for /F "tokens=1-4 delims=:.," %%a in ("!t_end!") do (
    set /a "end_time=(((%%a*60)+1%%b-100)*60+1%%c-100)*100+1%%d-100"
)

set /a "elapsed=end_time-start_time"
if !elapsed! LSS 0 set /a "elapsed+=8640000"

set /a "seconds=elapsed/100"
set /a "hundredths=elapsed%%100"
set /a "minutes=seconds/60"
set /a "seconds=seconds%%60"

if !hundredths! LSS 10 set "hundredths=0!hundredths!"
if !seconds! LSS 10 set "seconds=0!seconds!"

echo.
echo ==================================================
echo SUCCESS: LabOps is online and E2E tests passed!
echo Total Boot + Test Time: !minutes!m !seconds!.!hundredths!s
echo ==================================================
popd
pause
