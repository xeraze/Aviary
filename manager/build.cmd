@echo off
rem Builds the Aviary manager (WebView2 window + tray icon).
setlocal
set "ROOT=%~dp0"
set "CSC=%WINDIR%\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
if not exist "%CSC%" set "CSC=%WINDIR%\Microsoft.NET\Framework\v4.0.30319\csc.exe"
if not exist "%CSC%" (
    echo [!] csc.exe not found - .NET Framework 4.x required.
    exit /b 1
)
if not exist "%ROOT%lib\Microsoft.Web.WebView2.Core.dll" (
    echo [!] WebView2 SDK missing in manager\lib
    exit /b 1
)

copy /y "%ROOT%lib\Microsoft.Web.WebView2.Core.dll" "%ROOT%" >nul
copy /y "%ROOT%lib\Microsoft.Web.WebView2.WinForms.dll" "%ROOT%" >nul
if not exist "%ROOT%WebView2Loader.dll" (
    echo [!] WebView2Loader.dll missing next to build.cmd
    exit /b 1
)

echo Building Aviary.exe ...
"%CSC%" /nologo /target:winexe /optimize+ /codepage:65001 /win32icon:"%ROOT%..\app.ico" /out:"%ROOT%Aviary.exe" ^
    /r:System.dll /r:System.Core.dll /r:System.Drawing.dll /r:System.Windows.Forms.dll ^
    /r:System.Web.Extensions.dll /r:System.Net.dll ^
    /r:"%ROOT%lib\Microsoft.Web.WebView2.Core.dll" ^
    /r:"%ROOT%lib\Microsoft.Web.WebView2.WinForms.dll" ^
    "%ROOT%Program.cs" "%ROOT%AssemblyInfo.cs"
if errorlevel 1 (
    echo [!] Build failed.
    exit /b 1
)
echo OK: %ROOT%Aviary.exe
