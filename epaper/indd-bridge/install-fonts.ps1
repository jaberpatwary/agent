# Installs, for this Windows user, the fonts the e-paper's pages are set in,
# so a page downloaded as .indd opens in InDesign in its own type:
#   Denton Condensed Test - the headlines: the site's own web fonts
#     (epaper/frontend/static/fonts/*.woff), turned into TrueType;
#   Tinos - the text, and Fira Sans Extra Condensed - the front page's
#     teasers: both from Google Fonts.
# Run it once on each computer that makes or opens the pages, then restart
# InDesign:
#   powershell -ExecutionPolicy Bypass -File install-fonts.ps1
# -OutDir <folder> only writes the font files there, installing nothing.
# -Zip <file.zip> makes the font pack for computers that may run no script:
# the fonts and how to install them (Extract All, select, right-click >
# Install).
param(
  [string]$Woff = (Join-Path $PSScriptRoot '..\frontend\static\fonts'),
  [string]$OutDir = '',
  [string]$Zip = ''
)
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

function U16([byte[]]$b, [int]$o) { [int]$b[$o] * 256 + $b[$o + 1] }
function U32([byte[]]$b, [int]$o) { [uint32]((([uint32]$b[$o] * 256 + $b[$o + 1]) * 256 + $b[$o + 2]) * 256 + $b[$o + 3]) }
function W16($s, [int]$v) { $s.WriteByte([byte](($v -shr 8) -band 255)); $s.WriteByte([byte]($v -band 255)) }
function W32($s, [uint32]$v) { foreach ($sh in 24, 16, 8, 0) { $s.WriteByte([byte]([math]::Floor($v / [math]::Pow(2, $sh)) % 256)) } }

# A WOFF (1.0) font's tables, unpacked into the TrueType/OpenType file it wraps.
function Convert-Woff([byte[]]$w) {
  if ([Text.Encoding]::ASCII.GetString($w, 0, 4) -ne 'wOFF') { throw 'not a WOFF 1.0 file' }
  $flavor = U32 $w 4; $n = U16 $w 12
  $tags = New-Object string[] $n; $tables = New-Object object[] $n
  for ($i = 0; $i -lt $n; $i++) {
    $o = 44 + $i * 20
    $tag = [Text.Encoding]::ASCII.GetString($w, $o, 4)
    $off = U32 $w ($o + 4); $comp = U32 $w ($o + 8); $orig = U32 $w ($o + 12); $sum = U32 $w ($o + 16)
    $data = New-Object byte[] $comp
    [Array]::Copy($w, [long]$off, $data, 0, [long]$comp)
    if ($comp -lt $orig) { # zlib: a two-byte header, then deflate
      $in = New-Object IO.MemoryStream(, $data); $in.Position = 2
      $z = New-Object IO.Compression.DeflateStream($in, [IO.Compression.CompressionMode]::Decompress)
      $out = New-Object IO.MemoryStream; $z.CopyTo($out); $z.Dispose(); $data = $out.ToArray()
    }
    if ($data.Length -ne $orig) { throw "table $tag has the wrong size" }
    $tags[$i] = $tag; $tables[$i] = @{ Tag = $tag; Data = $data; Sum = $sum }
  }
  [Array]::Sort($tags, $tables, [StringComparer]::Ordinal)
  $pow = 1; $lg = 0; while ($pow * 2 -le $n) { $pow *= 2; $lg++ }
  $s = New-Object IO.MemoryStream
  W32 $s $flavor; W16 $s $n; W16 $s ($pow * 16); W16 $s $lg; W16 $s ($n * 16 - $pow * 16)
  $off = 12 + $n * 16; $headAt = -1
  foreach ($t in $tables) {
    $s.Write([Text.Encoding]::ASCII.GetBytes($t.Tag), 0, 4); W32 $s $t.Sum; W32 $s $off; W32 $s $t.Data.Length
    if ($t.Tag -eq 'head') { $headAt = $off }
    $off += $t.Data.Length + (4 - $t.Data.Length % 4) % 4
  }
  foreach ($t in $tables) {
    $s.Write($t.Data, 0, $t.Data.Length)
    for ($p = 0; $p -lt (4 - $t.Data.Length % 4) % 4; $p++) { $s.WriteByte(0) }
  }
  $f = $s.ToArray()
  if ($headAt -ge 0) { # head.checkSumAdjustment: 0xB1B0AFBA less the sum of the whole font
    for ($i = 0; $i -lt 4; $i++) { $f[$headAt + 8 + $i] = 0 }
    [uint64]$sum = 0
    for ($i = 0; $i -lt $f.Length; $i += 4) { $sum = ($sum + (U32 $f $i)) % 4294967296 }
    [uint32]$adj = (2981146554 - $sum + 4294967296) % 4294967296
    $m = New-Object IO.MemoryStream; W32 $m $adj; [Array]::Copy($m.ToArray(), 0, $f, $headAt + 8, 4)
  }
  return , $f
}

# A font's full name (name table, Windows, English): "Tinos Bold".
function Get-FontName([byte[]]$f) {
  $n = U16 $f 4; $at = -1
  for ($i = 0; $i -lt $n; $i++) { if ([Text.Encoding]::ASCII.GetString($f, 12 + $i * 16, 4) -eq 'name') { $at = U32 $f (12 + $i * 16 + 8) } }
  $count = U16 $f ($at + 2); $str = $at + (U16 $f ($at + 4))
  for ($i = 0; $i -lt $count; $i++) {
    $r = $at + 6 + $i * 12
    if ((U16 $f $r) -eq 3 -and (U16 $f ($r + 4)) -eq 0x409 -and (U16 $f ($r + 6)) -eq 4) {
      return [Text.Encoding]::BigEndianUnicode.GetString($f, $str + (U16 $f ($r + 10)), (U16 $f ($r + 8)))
    }
  }
  throw 'the font has no name'
}

$dest = Join-Path $env:LOCALAPPDATA 'Microsoft\Windows\Fonts'
$reg = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\Fonts'
$work = if ($OutDir) { $OutDir } elseif ($Zip) { Join-Path $env:TEMP 'dailystar-fontpack\DailyStar e-paper fonts' } else { Join-Path $env:TEMP 'dailystar-fonts' }
if ($Zip -and (Test-Path $work)) { Remove-Item -Recurse -Force $work }
New-Item -ItemType Directory -Force $work | Out-Null

$files = @()
foreach ($w in Get-ChildItem (Join-Path $Woff 'DentonCondensed-*.woff')) {
  $ttf = Join-Path $work ($w.BaseName + '.ttf')
  [IO.File]::WriteAllBytes($ttf, (Convert-Woff ([IO.File]::ReadAllBytes($w.FullName))))
  $files += $ttf
}
if (-not $files) { "No Denton web fonts in $Woff (run this from the portal's epaper\indd-bridge folder)." }
$google = 'https://raw.githubusercontent.com/google/fonts/main/ofl/'
foreach ($g in 'tinos/Tinos-Regular.ttf', 'tinos/Tinos-Bold.ttf', 'tinos/Tinos-Italic.ttf', 'tinos/Tinos-BoldItalic.ttf',
  'firasansextracondensed/FiraSansExtraCondensed-Regular.ttf', 'firasansextracondensed/FiraSansExtraCondensed-Medium.ttf',
  'firasansextracondensed/FiraSansExtraCondensed-SemiBold.ttf', 'firasansextracondensed/FiraSansExtraCondensed-Bold.ttf') {
  $ttf = Join-Path $work (Split-Path $g -Leaf)
  Invoke-WebRequest -UseBasicParsing -Uri ($google + $g) -OutFile $ttf
  $files += $ttf
}
if ($OutDir) { foreach ($f in $files) { '{0}: {1}' -f (Split-Path $f -Leaf), (Get-FontName ([IO.File]::ReadAllBytes($f))) }; return }
if ($Zip) {
  $how = @(
    'The Daily Star e-paper - fonts for the InDesign pages (.indd)',
    '=============================================================',
    '',
    'Install these 16 fonts once on a computer that opens the e-paper''s .indd',
    'pages. Then every page opens exactly as on the e-paper.',
    '',
    '1. Copy this zip to the computer and right-click it > Extract All.',
    '2. Open the folder, select all the fonts (Ctrl+A), right-click > Install.',
    '   (No administrator needed.)',
    '3. Close InDesign if it is open, start it again, open the .indd.',
    '',
    'Bangla: zip-e right-click > Extract All. Folder khule sob font select kore',
    '(Ctrl+A) right-click > Install. InDesign bondho kore abar khulun, tarpor',
    '.indd khulun. Page e-paper-er motoi thakbe.',
    '',
    'Fonts: Denton Condensed Test (headlines), Tinos (text), Fira Sans Extra',
    'Condensed (front page teasers). Georgia and Times New Roman come with',
    'Windows.')
  [IO.File]::WriteAllText((Join-Path $work 'How to install.txt'), (($how -join "`r`n") + "`r`n"), (New-Object Text.UTF8Encoding $false))
  Compress-Archive -Path $work -DestinationPath $Zip -Force
  "Font pack: $Zip"
  return
}

New-Item -ItemType Directory -Force $dest | Out-Null
if (-not (Test-Path $reg)) { New-Item -Path $reg -Force | Out-Null }
foreach ($f in $files) {
  $name = Get-FontName ([IO.File]::ReadAllBytes($f))
  $target = Join-Path $dest (Split-Path $f -Leaf)
  if (-not ((Test-Path $target) -and (Get-Item $target).Length -eq (Get-Item $f).Length)) { Copy-Item $f $target -Force }
  New-ItemProperty -Path $reg -Name "$name (TrueType)" -Value $target -PropertyType String -Force | Out-Null
  "installed: $name"
}
'Done. Restart InDesign so it finds the fonts.'
