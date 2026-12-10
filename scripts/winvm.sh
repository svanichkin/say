#!/usr/bin/env bash
# winvm.sh — Say in the Windows virtual machine (UTM, ssh host "saywin").
#   put        copy bin/windows-amd64/app/Say.exe to C:\Say
#   run [args] start Say.exe on the signed-in user's desktop (not ssh's session)
#   shot FILE  a picture of that desktop into FILE (.png)
#   front      Say's window on top (before clicks: no other window gets them)
#   click X Y  a left click at X, Y of the screen (its pixels, as a shot's)
#   keys K     keys typed (SendKeys' notation: {ENTER}, {TAB}, ^v)
#   stop       end Say.exe
#   log        the tail of Say's log in the guest
#   ps CMD     a PowerShell command on the user's desktop (its output printed)
set -euo pipefail
cd "$(dirname "$0")/.."
host=saywin

# desk runs a PowerShell script on the signed-in user's desktop through a one-shot task.
desk() {
	local name=$1 script=$2
	ssh "$host" "if not exist C:\\Say mkdir C:\\Say" >/dev/null
	printf '%s' "$script" | ssh "$host" "powershell -NoProfile -Command \"\$input | Set-Content -Encoding UTF8 C:\\Say\\$name.ps1\""
	ssh "$host" "schtasks /create /f /tn say-$name /sc once /st 00:00 /it /rl highest /ru Sergei /tr \"conhost.exe --headless powershell -NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File C:\\Say\\$name.ps1\" >nul 2>&1 && schtasks /run /tn say-$name >nul"
}

# wait_file waits until the guest has the file.
wait_file() {
	for _ in $(seq 1 40); do
		ssh "$host" "if exist $1 (exit 0) else (exit 1)" && return 0
		sleep 0.5
	done
	echo "нет $1" >&2
	return 1
}

case "${1:-}" in
put)
	ssh "$host" "taskkill /f /im Say.exe >nul 2>&1 & if not exist C:\\Say mkdir C:\\Say" || true
	for _ in 1 2 3 4 5 6 7 8 9 10; do # the file is let go a moment after (Defender reads it too)
		sleep 2
		scp -q bin/windows-amd64/app/Say.exe "$host":C:/Say/Say.exe 2>/dev/null && break
	done
	echo ok
	;;
run)
	shift
	args=""
	[ $# -gt 0 ] && args="-ArgumentList '$*'"
	desk run "Start-Process -FilePath C:\\Say\\Say.exe -WorkingDirectory C:\\Say -RedirectStandardError C:\\Say\\err.txt $args"
	echo ok
	;;
shot)
	out=${2:?файл}
	ssh "$host" "del /q C:\\Say\\shot.png 2>nul" || true
	desk shot '
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
Add-Type -Namespace W -Name D -MemberDefinition "[DllImport(\"user32.dll\")] public static extern bool SetProcessDPIAware();"
[W.D]::SetProcessDPIAware() | Out-Null
$b = [System.Windows.Forms.SystemInformation]::VirtualScreen
$img = New-Object System.Drawing.Bitmap $b.Width, $b.Height
$g = [System.Drawing.Graphics]::FromImage($img)
$g.CopyFromScreen($b.Left, $b.Top, 0, 0, $img.Size)
$img.Save("C:\Say\shot.tmp.png")
Move-Item -Force C:\Say\shot.tmp.png C:\Say\shot.png'
	wait_file 'C:\Say\shot.png'
	scp -q "$host":C:/Say/shot.png "$out"
	echo "$out"
	;;
front)
	desk front "(New-Object -ComObject WScript.Shell).AppActivate((Get-Process Say).Id) | Out-Null"
	sleep 1
	echo ok
	;;
click)
	desk click "
Add-Type -Namespace W -Name M -MemberDefinition '[DllImport(\"user32.dll\")] public static extern bool SetProcessDPIAware(); [DllImport(\"user32.dll\")] public static extern bool SetCursorPos(int x, int y); [DllImport(\"user32.dll\")] public static extern void mouse_event(int f, int x, int y, int d, int e);'
[W.M]::SetProcessDPIAware() | Out-Null
[W.M]::SetCursorPos(${2:?x}, ${3:?y}) | Out-Null
[W.M]::mouse_event(2, 0, 0, 0, 0); Start-Sleep -Milliseconds 60; [W.M]::mouse_event(4, 0, 0, 0, 0)"
	sleep 1
	echo ok
	;;
keys)
	shift
	desk keys "Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.SendKeys]::SendWait('$*')"
	sleep 1
	echo ok
	;;
stop)
	ssh "$host" "taskkill /f /im Say.exe" >/dev/null 2>&1 || true
	echo ok
	;;
err)
	ssh "$host" "type C:\\Say\\err.txt"
	;;
log)
	ssh "$host" "powershell -NoProfile -Command \"Get-ChildItem -Recurse \$env:APPDATA,\$env:LOCALAPPDATA,C:\\Say -Filter *.log -ErrorAction SilentlyContinue | sort LastWriteTime | select -Last 1 | % { \$_.FullName; Get-Content \$_.FullName -Tail ${2:-40} }\""
	;;
ps)
	shift
	ssh "$host" "del /q C:\\Say\\ps.out 2>nul" || true
	desk ps "& { $* } *>&1 | Out-String -Width 200 | Set-Content C:\\Say\\ps.tmp; Move-Item -Force C:\\Say\\ps.tmp C:\\Say\\ps.out"
	wait_file 'C:\Say\ps.out'
	ssh "$host" "type C:\\Say\\ps.out"
	;;
*)
	sed -n '2,12p' "$0"
	exit 2
	;;
esac
