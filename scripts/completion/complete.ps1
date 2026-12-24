# Completes each line of cases.txt (the cursor at its end) with bp's
# PowerShell completion, and prints "line|value|description" for each
# candidate. The script must be named bp.ps1: it takes the command name from
# its file name.
$ErrorActionPreference = 'Stop'
$script = Join-Path ([System.IO.Path]::GetTempPath()) 'bp.ps1'
bp completion pwsh | Out-File -FilePath $script
. $script
foreach ($line in Get-Content (Join-Path $PSScriptRoot 'cases.txt')) {
    $result = TabExpansion2 -inputScript $line -cursorColumn $line.Length
    foreach ($match in $result.CompletionMatches) {
        # File names, PowerShell's fallback when bp gives nothing.
        if ($match.ResultType -in 'ProviderItem', 'ProviderContainer') { continue }
        $description = if ($match.ToolTip -eq $match.CompletionText) { '' } else { $match.ToolTip }
        "$line|$($match.CompletionText)|$description"
    }
}
