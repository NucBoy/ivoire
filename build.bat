@echo off
setlocal
cd /d "%~dp0" || exit /b 1
if not exist build mkdir build
if not defined TRAME set "TRAME=../trame"
formula build --emit obj --target windows --collection "trame=%TRAME%/src" --collection "vendor=%TRAME%/vendor" tools/ivoiretool -o build/ivoiretool.obj
if errorlevel 1 exit /b 1
lld-link build/ivoiretool.obj kernel32.lib user32.lib advapi32.lib shell32.lib ws2_32.lib bcrypt.lib ole32.lib winhttp.lib psapi.lib /SUBSYSTEM:CONSOLE /OUT:build/ivoiretool.exe
if errorlevel 1 exit /b 1
del /q build\ivoiretool.obj
build\ivoiretool.exe %*
