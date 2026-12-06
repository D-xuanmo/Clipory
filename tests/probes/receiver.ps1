# Run in a disposable interactive Windows desktop with an empty clipboard.
param([Parameter(Mandatory)][string]$Clipory, [switch]$DoubleClick)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class PanelInput {
    [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
    [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr hwnd, out uint pid);
    [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr hwnd, out Rect rect);
    [DllImport("user32.dll",EntryPoint="GetWindowLongPtrW")] public static extern IntPtr GetWindowLongPtr(IntPtr hwnd, int index);
    [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
    [DllImport("user32.dll")] public static extern void mouse_event(uint flags, uint x, uint y, uint data, UIntPtr extra);
    public struct Rect { public int Left, Top, Right, Bottom; }
}
'@
$initial = [Windows.Forms.Clipboard]::GetDataObject()
if ($initial -and $initial.GetFormats().Count -gt 0) {
    throw 'Clipboard in use; run on a fresh test desktop'
}
$form = New-Object Windows.Forms.Form
$form.Text = 'Clipory M0 receiver'
$box = New-Object Windows.Forms.TextBox
$box.Dock = 'Fill'
$form.Controls.Add($box)
$marker = [Guid]::NewGuid().ToString()
$timer = New-Object Windows.Forms.Timer
$timer.Interval = 100
$deadline = [DateTime]::UtcNow.AddSeconds(25)
$state = @{ probe = $null; matched = $false; sent = $false; reason = 'form closed'; exitCode = $null }
$form.Add_Shown({
    $form.Activate()
    [void]$box.Focus()
    $start = New-Object Diagnostics.ProcessStartInfo
    $start.FileName = $Clipory
    $action = if ($DoubleClick) { 'copy' } else { 'paste' }
    $start.Arguments = "-spike $action -target-pid $PID -marker $marker"
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $state.probe = [Diagnostics.Process]::Start($start)
    $state.ready = $state.probe.StandardOutput.ReadLineAsync()
    $timer.Start()
})
$timer.Add_Tick({
    if (!$state.sent -and $state.ready.IsCompleted) {
        $state.sent = $true
        $line = $state.ready.Result
        Write-Output $line
        $hwnd = [PanelInput]::GetForegroundWindow()
        [uint32]$owner = 0
        [void][PanelInput]::GetWindowThreadProcessId($hwnd, [ref]$owner)
        if (!$line -or !$line.StartsWith('M2 ready:') -or $owner -ne $state.probe.Id) {
            $state.reason = "panel failed to take keyboard focus: $line owner=$owner"
            $form.Close()
            return
        }
        $style = [PanelInput]::GetWindowLongPtr($hwnd, -20).ToInt64()
        if (($style -band 0x88) -ne 0x88) { $state.reason = "topmost/toolwindow style missing: $style"; $form.Close(); return }
        if ($DoubleClick) {
            $rect = New-Object PanelInput+Rect
            [void][PanelInput]::GetWindowRect($hwnd,[ref]$rect)
            [void][PanelInput]::SetCursorPos($rect.Left+115,$rect.Top+145)
            foreach ($i in 1..2) {
                [PanelInput]::mouse_event(2,0,0,0,[UIntPtr]::Zero)
                [PanelInput]::mouse_event(4,0,0,0,[UIntPtr]::Zero)
                Start-Sleep -Milliseconds 45
            }
        } else { [Windows.Forms.SendKeys]::SendWait('{ENTER}') }
    }
    if ($state.probe.HasExited) {
        $state.probe.WaitForExit()
        $state.exitCode = $state.probe.ExitCode
        if ($state.exitCode -ne 0) {
            $state.reason = 'injection process failed'
            $form.Close()
        } elseif ($DoubleClick) {
            $state.matched = !$box.Text -and ([Windows.Forms.Clipboard]::GetText() -ceq $marker)
            $state.reason = 'panel closed without a copy or pasted into the receiver'
            $form.Close()
        } elseif ($box.Text -ceq $marker) {
            $state.matched = $true
            $form.Close()
        }
    }
    if ([DateTime]::UtcNow -gt $deadline) {
        $state.reason = 'receiver timeout'
        $form.Close()
    }
})
try { [void]$form.ShowDialog() } finally {
    $timer.Dispose()
    if ($state.probe) {
        if (!$state.probe.HasExited) { $state.probe.Kill() }
        $state.probe.Dispose()
    }
    $length = $box.Text.Length
    if ([Windows.Forms.Clipboard]::GetText() -ceq $marker) { [Windows.Forms.Clipboard]::Clear() }
    $form.Dispose()
}
if (!$state.matched) {
    throw "Paste failed: $($state.reason); process exit=$($state.exitCode); received length=$length"
}
if ($DoubleClick) { Write-Output 'PASS: double click copied the marker and closed the panel without pasting' }
else { Write-Output 'PASS: receiver text matched marker' }
