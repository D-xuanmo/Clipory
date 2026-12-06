# Run in a disposable interactive Windows desktop with an empty clipboard.
param([Parameter(Mandatory)][string]$Clipory)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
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
$state = @{ probe = $null; matched = $false; reason = 'form closed'; exitCode = $null }
$form.Add_Shown({
    $form.Activate()
    [void]$box.Focus()
    $start = New-Object Diagnostics.ProcessStartInfo
    $start.FileName = $Clipory
    $start.Arguments = "-spike paste -target-pid $PID -marker $marker"
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $state.probe = [Diagnostics.Process]::Start($start)
    $timer.Start()
})
$timer.Add_Tick({
    if ($state.probe.HasExited) {
        $state.probe.WaitForExit()
        $state.exitCode = $state.probe.ExitCode
        if ($state.exitCode -ne 0) {
            $state.reason = 'injection process failed'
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
Write-Output 'PASS: receiver text matched marker'
