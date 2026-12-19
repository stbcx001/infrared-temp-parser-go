@echo off
cd /d "%~dp0"
if "%~1"=="" (
  echo 请将热成像图片拖拽到本bat文件上
  pause
  exit /b
)
start "" "%~dp0红外温度解析.exe" %1
exit
