# Installe le paquet sur une machine de test jetable et vérifie qu'Ogma y marche.
# Ne pas lancer sur un PC personnel : le script ajoute un certificat d'essai.
param([string]$Msix = 'Ogma.msix')
$ErrorActionPreference = 'Stop'
if (-not $env:GITHUB_ACTIONS) { throw 'réservé à la machine de test' }
$script:bad = 0
function Check($name, $ok, $more = '') { if ($ok) { "OK    $name $more" } else { $script:bad++; "ECHEC $name $more" } }
function Get-Json($p) { Invoke-RestMethod "http://127.0.0.1:47810$p" }
function Send($h) { Invoke-RestMethod 'http://127.0.0.1:47810/api/cmd' -Method Post -ContentType 'application/json' -Body ($h | ConvertTo-Json -Depth 5) }

# Le PC d'un joueur : DCS avec un Export.lua à lui, SRS, et un Ogma téléchargé avant.
$dcs = "$env:USERPROFILE\Saved Games\DCS"
New-Item -ItemType Directory "$dcs\Scripts", "$dcs\Config" -Force | Out-Null
Set-Content "$dcs\Scripts\Export.lua" '-- script du joueur'
$srs = "$env:RUNNER_TEMP\SRS"
New-Item -ItemType Directory "$srs\Client" -Force | Out-Null
Set-Content "$srs\Client\global.cfg" "[Client Settings]`r`nSettingsProfiles={default}`r`n"
Set-Content "$srs\Client\default.cfg" "[Ptt]`r`nname=Keyboard`r`nbutton=57`r`nguid=6f1d2b61-d5a0-11cf-bfc7-444553540000`r`n"
New-Item 'HKCU:\SOFTWARE\DCS-SR-Standalone' -Force | Out-Null
Set-ItemProperty 'HKCU:\SOFTWARE\DCS-SR-Standalone' SRPathStandalone $srs
$old = "$env:LOCALAPPDATA\Ogma"
New-Item -ItemType Directory "$old\vols" -Force | Out-Null
Set-Content "$old\config.json" '{"callsign":"Viper 2-1","model":"leger"}'
Set-Content "$old\vols\ancien.json" '{}'

# Certificat jetable : sur le Store, c'est Microsoft qui signe.
$c = New-SelfSignedCertificate -Type Custom -Subject 'CN=Ogma-Essai' -KeyUsage DigitalSignature -CertStoreLocation Cert:\CurrentUser\My -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}')
Export-Certificate -Cert $c -FilePath "$env:RUNNER_TEMP\e.cer" | Out-Null
Import-Certificate "$env:RUNNER_TEMP\e.cer" -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null
$st = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" | Select-Object -Last 1
Copy-Item $Msix "$env:RUNNER_TEMP\essai.msix"
& $st.FullName sign /fd SHA256 /sha1 $c.Thumbprint "$env:RUNNER_TEMP\essai.msix"
Add-AppxPackage "$env:RUNNER_TEMP\essai.msix"
$p = Get-AppxPackage OgmaEssai
Check 'paquet installé' $p $p.PackageFullName
$data = "$env:LOCALAPPDATA\Packages\$($p.PackageFamilyName)\LocalState"

Start-Process "shell:AppsFolder\$($p.PackageFamilyName)!Ogma"
$s = $null
for ($i = 0; $i -lt 40 -and -not $s; $i++) { Start-Sleep 1; try { $s = Get-Json '/api/state' } catch {} }
Check 'Ogma répond' $s
$u = Get-Json '/api/setup'
Check 'dossier de données du paquet' ($u.dir -eq $data) $u.dir
Check 'réglages repris' ($u.config.callsign -eq 'Viper 2-1') $u.config.callsign
Check 'vols repris' (Test-Path "$data\vols\ancien.json")
Check 'ancien dossier intact' (Test-Path "$old\config.json")
Check 'journal écrit au vrai endroit' (Test-Path "$data\ogma.log")
Check 'mise à jour laissée au Store' (-not $s.online.on)
Check 'profil DCS trouvé' ($u.profiles.Count -ge 1) ($u.profiles.path -join ' ; ')

Send @{ cmd = 'installall'; arg = '' } | ConvertTo-Json -Compress
Start-Sleep 1
$lua = Get-Content "$dcs\Scripts\Export.lua" -Raw
Check 'Export.lua : ligne ajoutée, script du joueur gardé' ($lua -match 'script du joueur' -and $lua -match 'Ogma')
Check 'OgmaExport.lua visible par DCS' (Test-Path "$dcs\Scripts\Ogma\OgmaExport.lua")
Check 'OgmaHook.lua visible par DCS' (Test-Path "$dcs\Scripts\Hooks\OgmaHook.lua")

Check 'port UDP local 47811 (liaison DCS)' (Get-NetUDPEndpoint -LocalPort 47811 -ErrorAction SilentlyContinue)
$e = Get-CimInstance Win32_Process -Filter "Name='msedge.exe'" | Where-Object CommandLine -Match '--app=http://127.0.0.1:47810' | Select-Object -First 1
Check 'fenêtre Edge ouverte' $e
Check 'profil de la fenêtre écrit au bon endroit' (Test-Path "$data\fenetre\Local State")
'--- état : ' + ($s | ConvertTo-Json -Depth 3 -Compress).Substring(0, 600)

# Voix : bibliothèques lues dans le paquet, modèles téléchargés.
Send @{ cmd = 'download'; arg = '' } | ConvertTo-Json -Compress
for ($i = 0; $i -lt 100; $i++) { Start-Sleep 3; $s = Get-Json '/api/state'; if ($s.voice -like 'pr*te' -or $s.voice -like 'erreur*') { break } }
Check 'voix et reconnaissance chargées' ($s.voice -like 'pr*te') $s.voice
Check 'bibliothèques non téléchargées' (-not (Get-ChildItem "$data\modeles" -Filter 'lib-*'))
$dll = (Get-Process Ogma).Modules | Where-Object ModuleName -In 'onnxruntime.dll', 'sherpa-onnx-c-api.dll'
Check 'bibliothèques prises dans le paquet' (@($dll | Where-Object FileName -Like '*WindowsApps*').Count -eq 2) ($dll.FileName -join ' ; ')

Send @{ cmd = 'uninstall'; arg = $dcs } | ConvertTo-Json -Compress
Start-Sleep 1
$lua = Get-Content "$dcs\Scripts\Export.lua" -Raw
Check 'désinstallation de la liaison' ($lua -match 'script du joueur' -and $lua -notmatch 'Ogma')
$log = Get-Content "$data\ogma.log" -Encoding UTF8 -Raw
Check 'réglages de SRS lus' ($log -match 'SRS, profil default')
Send @{ cmd = 'config'; config = @{ phone = $true } } | ConvertTo-Json -Compress
Start-Sleep 1
Check 'accès téléphone, port 47813' (Get-NetTCPConnection -LocalPort 47813 -State Listen -ErrorAction SilentlyContinue)

# Même contrôle automatique que celui de Microsoft.
Get-Process Ogma | Stop-Process
$kit = "${env:ProgramFiles(x86)}\Windows Kits\10\App Certification Kit\appcert.exe"
if (Test-Path $kit) {
  & $kit reset | Out-Null
  & $kit test -appxpackagepath "$env:RUNNER_TEMP\essai.msix" -reportoutputpath "$env:RUNNER_TEMP\kit.xml" | Select-Object -Last 5
  if (Test-Path "$env:RUNNER_TEMP\kit.xml") {
    [xml]$x = Get-Content "$env:RUNNER_TEMP\kit.xml"
    '--- kit de certification : ' + $x.REPORT.OVERALL_RESULT
    foreach ($t in $x.SelectNodes('//TEST')) { if ($t.RESULT.InnerText -ne 'PASS') { "$($t.RESULT.InnerText) (facultatif : $($t.OPTIONAL)) $($t.NAME)"; $t.SelectNodes('.//MESSAGE') | ForEach-Object { '    ' + $_.TEXT } } }
  }
} else { '--- kit de certification absent' }
'--- ogma.log'
Get-Content "$data\ogma.log" -Encoding UTF8
"$script:bad échec(s)"
exit $script:bad
