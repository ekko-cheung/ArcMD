$ErrorActionPreference = 'Stop'
$installer = $env:ESSAYS_UPDATE_INSTALLER
$installation = $env:ESSAYS_UPDATE_INSTALLATION
$parentId = [int]$env:ESSAYS_UPDATE_PARENT
try {
    $parent = Get-Process -Id $parentId -ErrorAction SilentlyContinue
    if ($null -ne $parent -and !$parent.WaitForExit(30000)) {
        throw 'Essays did not close in time.'
    }
    $directoryArgument = '"/DIR=' + $installation + '"'
    $result = Start-Process -FilePath $installer -PassThru -Wait -ArgumentList @(
        '/SILENT', '/SP-', '/NORESTART', '/RESTARTEXITCODE=3010', '/NOCLOSEAPPLICATIONS', $directoryArgument
    )
    if ($result.ExitCode -ne 0) {
        throw "The installer exited with code $($result.ExitCode)."
    }
    Start-Process -FilePath (Join-Path $installation 'essays.exe') -WorkingDirectory $installation
} catch {
    $popup = New-Object -ComObject WScript.Shell
    $null = $popup.Popup("Could not update Essays. $($_.Exception.Message)", 0, 'Essays', 16)
} finally {
    Remove-Item -LiteralPath $installer -Force -ErrorAction SilentlyContinue
    try { [IO.Directory]::Delete([IO.Path]::GetDirectoryName($installer)) } catch {}
}
