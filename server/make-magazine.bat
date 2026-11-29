@echo off
rem make-magazine.bat: drag scanned magazines (CBR, CBZ, CB7, CBT, PDF, a ZIP
rem of pictures, or a ZIP of several magazines) onto this file. Each one is
rem made for the SNES here on the PC, with all its cores, into a .npmag file
rem next to it; upload those on the server's admin page (Magazines, Add a
rem magazine). netplay-server.exe must be in the same folder as this file.
chcp 65001 >nul
if "%~1"=="" (
	echo Drag magazines onto make-magazine.bat: each one becomes a .npmag file
	echo next to it, to upload on the admin page ^(Magazines^).
	pause
	exit /b 1
)
if not exist "%~dp0netplay-server.exe" (
	echo netplay-server.exe is not next to make-magazine.bat: put them in one folder.
	pause
	exit /b 1
)
"%~dp0netplay-server.exe" -make-magazine %*
echo.
pause
