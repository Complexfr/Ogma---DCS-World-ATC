# Fabrique Ogma.msix pour le Microsoft Store, sous Windows avec Go et le SDK Windows.
# Name, Publisher et PublisherName viennent de l'espace partenaires, page « Identité du produit ».
param(
  [Parameter(Mandatory)][string]$Name,
  [Parameter(Mandatory)][string]$Publisher,
  [Parameter(Mandatory)][string]$PublisherName,
  [string]$Display = 'Ogma',
  [string]$Out = 'Ogma.msix'
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$tmp = Join-Path ([IO.Path]::GetTempPath()) ('ogma-msix-' + [guid]::NewGuid())
$pkg = Join-Path $tmp 'paquet'
New-Item -ItemType Directory "$pkg\lib" | Out-Null

$v = [regex]::Match((Get-Content "$root\main.go" -Raw), 'version = "(\d+)\.(\d+)\.(\d+)"').Groups
# Le Store refuse un numéro qui commence par 0 : 0.34.5 devient 1.34.5.0.
$version = '{0}.{1}.{2}.0' -f ([int]$v[1].Value + 1), $v[2].Value, $v[3].Value

$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
Push-Location $root
go build -trimpath -ldflags '-s -w -H windowsgui' -o "$pkg\Ogma.exe" .
if ($LASTEXITCODE) { throw 'compilation' }
Pop-Location

# Bibliothèques de reconnaissance et de voix : livrées dans le paquet, comme le demande le Store.
$lib = (Get-Content "$root\assets\paquets.json" -Raw | ConvertFrom-Json).lib
Invoke-WebRequest $lib.url -OutFile "$tmp\lib.tar.bz2"
if ((Get-FileHash "$tmp\lib.tar.bz2" -Algorithm SHA256).Hash -ne $lib.sha256) { throw 'empreinte des bibliothèques' }
New-Item -ItemType Directory "$tmp\x" | Out-Null
& "$env:SystemRoot\System32\tar.exe" -xf "$tmp\lib.tar.bz2" -C "$tmp\x"
if ($LASTEXITCODE) { throw 'décompression' }
foreach ($n in 'onnxruntime.dll', 'sherpa-onnx-c-api.dll') {
  Copy-Item (Get-ChildItem "$tmp\x" -Recurse -Filter $n | Select-Object -First 1).FullName "$pkg\lib\"
}
Set-Content "$pkg\lib\ok" $lib.sha256 -NoNewline

Copy-Item "$PSScriptRoot\images" $pkg -Recurse
$e = { param($s) [Security.SecurityElement]::Escape($s) }
$m = [IO.File]::ReadAllText("$PSScriptRoot\AppxManifest.xml")
$m = $m.Replace('@NAME@', (& $e $Name)).Replace('@PUBLISHER@', (& $e $Publisher)).Replace('@PUBLISHERNAME@', (& $e $PublisherName)).Replace('@DISPLAY@', (& $e $Display)).Replace('@VERSION@', $version)
[IO.File]::WriteAllText("$pkg\AppxManifest.xml", $m)

$sdk = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\makeappx.exe" | Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1
# Les images « targetsize » demandent un index de ressources.
$pri = Join-Path $sdk.DirectoryName 'makepri.exe'
& $pri createconfig /cf "$tmp\pri.xml" /dq fr-FR /o | Out-Null
& $pri new /pr $pkg /cf "$tmp\pri.xml" /of "$pkg\resources.pri" /o | Out-Null
if ($LASTEXITCODE) { throw 'makepri' }
& $sdk.FullName pack /o /d $pkg /p $Out
if ($LASTEXITCODE) { throw 'makeappx' }
Remove-Item $tmp -Recurse -Force
Write-Host "$Out : version $version"
