@echo off
rem Double-click this on Windows to build and start TradeCraft. Needs Go 1.27+ (https://go.dev/dl/).
cd /d "%~dp0"
go generate ./internal/webapp && go build -o bin\tradecraft.exe .\cmd\tradecraft && bin\tradecraft.exe -open
pause
