param(
    [string]$ProfileDir = "D:\go\src\github.com\mangenotwork\ChromeBot\_coverage\profiles",
    [string]$OutFile = "D:\go\src\github.com\mangenotwork\ChromeBot\_coverage\coverage_summary.md"
)

# Parse Go text coverage profiles and aggregate statement coverage per file / package.
$files = Get-ChildItem -Path $ProfileDir -Filter *.cover -ErrorAction SilentlyContinue
if (-not $files) { Write-Host "no .cover profiles found in $ProfileDir"; exit 1 }

$rows = @()
foreach ($f in $files) {
    $lines = Get-Content -LiteralPath $f.FullName
    foreach ($l in $lines) {
        if ($l -match '^mode:') { continue }
        $p = $l -split '\s+'
        if ($p.Count -ne 3) { continue }
        $loc = $p[0]
        $file = ($loc -split ':')[0]
        $file = $file -replace 'github\.com/mangenotwork/ChromeBot/', ''
        $file = $file -replace '^ChromeBot/', ''
        $file = $file -replace '\\\\', '/'
        $stmt = [int]$p[1]
        $cnt  = [int]$p[2]
        $rows += [PSCustomObject]@{ File = $file; Stmt = $stmt; Covered = $(if ($cnt -gt 0) { $stmt } else { 0 }) }
    }
}

$perFile = $rows | Group-Object File | ForEach-Object {
    $s = ($_.Group | Measure-Object Stmt -Sum).Sum
    $c = ($_.Group | Measure-Object Covered -Sum).Sum
    [PSCustomObject]@{ File = $_.Name; Stmt = $s; Covered = $c; Pct = $(if ($s -gt 0) { [math]::Round(100.0 * $c / $s, 1) } else { 0 }) }
} | Sort-Object File

$perPkg = $perFile | Group-Object {
    $seg = $_.File -split '/'
    if ($seg.Count -ge 3) { $seg[0] + '/' + $seg[1] }
    elseif ($seg.Count -eq 2) { $seg[0] }
    else { '(root)' }
} | ForEach-Object {
    $s = ($_.Group | Measure-Object Stmt -Sum).Sum
    $c = ($_.Group | Measure-Object Covered -Sum).Sum
    [PSCustomObject]@{ Package = $_.Name; Stmt = $s; Covered = $c; Pct = $(if ($s -gt 0) { [math]::Round(100.0 * $c / $s, 1) } else { 0 }) }
} | Sort-Object Package

$totalStmt = ($perFile | Measure-Object Stmt -Sum).Sum
$totalCov  = ($perFile | Measure-Object Covered -Sum).Sum
$totalPct  = if ($totalStmt -gt 0) { [math]::Round(100.0 * $totalCov / $totalStmt, 1) } else { 0 }

$md = @()
$md += "# ChromeBot coverage summary"
$md += ""
$md += "Generated: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')"
$md += ""
$md += "## Totals"
$md += ""
$md += "| Statements | Covered | Coverage |"
$md += "|---:|---:|---:|"
$md += "| $totalStmt | $totalCov | $totalPct% |"
$md += ""
$md += "## By package"
$md += ""
$md += "| Package | Statements | Covered | Coverage |"
$md += "|---|---:|---:|---:|"
foreach ($p in $perPkg) { $md += "| $($p.Package) | $($p.Stmt) | $($p.Covered) | $($p.Pct)% |" }
$md += ""
$md += "## By file (lowest coverage first)"
$md += ""
$md += "| File | Statements | Covered | Coverage |"
$md += "|---|---:|---:|---:|"
foreach ($p in ($perFile | Sort-Object Pct, -Descending | Sort-Object Pct)) { $md += "| $($p.File) | $($p.Stmt) | $($p.Covered) | $($p.Pct)% |" }
$md += ""

Set-Content -LiteralPath $OutFile -Value ($md -join "`n") -Encoding utf8
Write-Host "wrote $OutFile"
$perPkg | Format-Table -AutoSize
