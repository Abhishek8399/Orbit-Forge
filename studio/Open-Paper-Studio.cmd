@echo off
setlocal
title Orbit Forge Paper Studio
set "APP=%~dp0orbitforge-paper.exe"
if not exist "%~dp0orbitforge-studio.exe" goto run
set "APP=%~dp0orbitforge-studio.exe"
rem an older copy of this app would hold the same address
taskkill /f /im orbitforge-paper.exe >nul 2>nul
:run
"%APP%" paper
if errorlevel 1 pause
