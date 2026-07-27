@echo off
setlocal
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\test-local.ps1" %*
if errorlevel 1 (
  echo.
  echo Local release test failed. Review the error above.
  pause
  exit /b 1
)
endlocal
