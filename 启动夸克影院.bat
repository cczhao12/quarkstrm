@echo off
cd /d "%~dp0"
set QSTRM_PORT=28090
echo.
echo   QuarkStrm - 夸克网盘 STRM 媒体库
echo   Local : http://localhost:28090/
echo   LAN   : http://THIS-PC-IP:28090/
echo.
echo   第一次打开网页后，先设置管理密码，再粘贴夸克 Cookie。
echo   Keep this window open while running. Press Ctrl+C to stop.
echo.
dist\quarkstrm.exe
pause
