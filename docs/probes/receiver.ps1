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
$script:matched = $false
$script:probe = $null
$form.Add_Shown({
    $form.Activate()
    $box.Focus()
    $script:probe = Start-Process -PassThru -NoNewWindow $Clipory -ArgumentList @('-spike','paste','-target-pid',$PID,'-marker',$marker)
    $timer.Start()
})
$timer.Add_Tick({
    if ($probe.HasExited -and $probe.ExitCode -eq 0 -and $box.Text -ceq $marker) {
        $script:matched = $true
        $form.Close()
    } elseif (($probe.HasExited -and $probe.ExitCode -ne 0) -or [DateTime]::UtcNow -gt $deadline) {
        $form.Close()
    }
})
try { [void]$form.ShowDialog() } finally {
    $timer.Dispose()
    if ($probe -and !$probe.HasExited) { $probe.Kill() }
    if ([Windows.Forms.Clipboard]::GetText() -ceq $marker) { [Windows.Forms.Clipboard]::Clear() }
    $form.Dispose()
}
if (!$matched) { throw 'Paste was not received in the foreground test textbox' }
Write-Output 'PASS: receiver text matched marker'
