@echo off
rem Double-click this on Windows to build and start TradeCraft. Needs Go 1.27.5+ (https://go.dev/dl/).
cd /d "%~dp0"
go generate ./internal/webapp
if errorlevel 1 (
  echo The page for /app couldn't be built. To start TradeCraft without it, run this in this folder:
  echo   go build -o bin\tradecraft.exe .\cmd\tradecraft ^&^& bin\tradecraft.exe -open
) else (
  go build -o bin\tradecraft.exe .\cmd\tradecraft && bin\tradecraft.exe -open
)
pause
