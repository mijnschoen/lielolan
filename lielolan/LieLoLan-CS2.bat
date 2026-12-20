<# : LieLoLan CS2-tool. Dubbelklik dit bestand. Het eerste deel is batch, de rest PowerShell.
@echo off
setlocal
set "LIELO_SELF=%~f0"
title LieLoLan CS2
powershell -NoProfile -ExecutionPolicy Bypass -Command "Invoke-Expression ([System.IO.File]::ReadAllText($env:LIELO_SELF))"
if errorlevel 1 pause
endlocal
goto :eof
#>

# ============================================================================
#  LieLoLan CS2-tool
#  - Start een CS2-server op de host-pc (geen extra installatie nodig)
#  - Bedient die server vanaf ELKE pc in het netwerk via RCON
#  Instellingen worden bewaard in lielo-cs2.ini naast dit bestand.
# ============================================================================

$ErrorActionPreference = 'Stop'
try { $Host.UI.RawUI.WindowTitle = 'LieLoLan CS2' } catch {}
$Self = if ($env:LIELO_SELF) { $env:LIELO_SELF } else { $PSCommandPath }
$Dir  = Split-Path -Parent $Self
$Ini  = Join-Path $Dir 'lielo-cs2.ini'

# ---------- Kaarten ----------------------------------------------------------
# Aanraders voor 4v4 staan bovenaan (zie het handboek, Mapadvies).
$MapsComp = @('de_dust2','de_inferno','de_mirage','de_cache','de_ancient','cs_office','cs_italy','de_nuke','de_anubis','de_vertigo','de_overpass','de_train','de_cbble')
$RecComp  = 7
$MapsAR   = @('ar_shoots','ar_baggage','ar_pool_day','ar_shoots_night')
$MapsWing = @('de_inferno','de_nuke','de_vertigo','de_overpass','de_cbble','de_debris','de_eldorado','de_poseidon')
$MapsRetake = @('de_inferno','de_mirage','de_dust2','de_cache','de_ancient','de_nuke','de_anubis','de_vertigo','de_overpass','de_train','de_cbble','de_ancient_night')

# ---------- Presets (zelfde als op de webpagina) ----------------------------
# Stap 1 (voor de mapwissel): fun-instellingen terug naar standaard.
$Reset = 'sv_gravity 800; sv_enablebunnyhopping 0; sv_autobunnyhopping 0; mp_damage_headshot_only 0; mp_buy_allow_guns 255; mp_buy_allow_grenades 1; mp_ct_default_primary ""; mp_t_default_primary ""; mp_ct_default_secondary weapon_hkp2000; mp_t_default_secondary weapon_glock; mp_ct_default_melee weapon_knife; mp_t_default_melee weapon_knife; mp_weapons_allow_zeus 1; mp_death_drop_gun 1; mp_give_player_c4 1; mp_afterroundmoney 0; mp_maxmoney 16000; mp_free_armor 0; mp_teammates_are_enemies 0; mp_dm_teammode 0; cash_team_bonus_shorthanded 0; bot_quota_mode normal'
# Altijd na het laden van de map: geen bots, vrije teamkeuze, en na de laatste
# ronde dezelfde map herstarten i.p.v. een nieuwe laden (anders zijn de regels weg
# en komen de bots terug). Stemming over de volgende map staat daarom uit.
$Base  = 'bot_kick; bot_quota 0; mp_autoteambalance 0; mp_limitteams 0; mp_autokick 0; sv_hibernate_when_empty 0; mp_spectators_max 4; mp_match_end_restart 1; mp_match_end_changelevel 0; mp_endmatch_votenextmap 0'
# Anti-ghosting: doden praten niet met levenden en kijken alleen bij eigen team mee.
$AntiGhost = 'sv_deadtalk 0; sv_talk_after_dying_time 0; sv_alltalk 0; sv_full_alltalk 0; sv_talk_enemy_dead 0; sv_talk_enemy_living 0; sv_spec_hear 0; mp_forcecamera 1'
# Oneven teams (bijv. 4v3). Wordt na [A] opnieuw meegestuurd; een mapwissel zet het uit.
$Uneven = [ordered]@{
  '1' = @{ Name = 'Extra geld voor het kleinere team ($1000 per ronde, test thuis)'; Cmd = 'bot_quota_mode normal; bot_kick; bot_quota 0; cash_team_bonus_shorthanded 1000' }
  '2' = @{ Name = '1 bot vult het kleinere team aan';                              Cmd = 'cash_team_bonus_shorthanded 0; bot_difficulty 1; bot_join_team any; bot_quota_mode fill; bot_quota 8' }
  '0' = @{ Name = 'Uit (gelijke teams)';                                            Cmd = 'cash_team_bonus_shorthanded 0; bot_quota_mode normal; bot_kick; bot_quota 0' }
}

$Fun = [ordered]@{
  '1' = @{ Name = 'Alleen messen';               Cmd = 'mp_ct_default_secondary ""; mp_t_default_secondary ""; mp_buy_allow_guns 0; mp_buy_allow_grenades 0; mp_weapons_allow_zeus 0; mp_free_armor 2; mp_give_player_c4 0' }
  '2' = @{ Name = 'Deagle, alleen headshots';    Cmd = 'mp_ct_default_secondary weapon_deagle; mp_t_default_secondary weapon_deagle; mp_buy_allow_guns 0; mp_buy_allow_grenades 0; mp_death_drop_gun 0; mp_damage_headshot_only 1; mp_give_player_c4 0; mp_free_armor 2' }
  '3' = @{ Name = 'Alleen pistolen, veel geld';  Cmd = 'mp_buy_allow_guns 1; mp_startmoney 16000; mp_afterroundmoney 16000' }
  '4' = @{ Name = 'Zeus-feest';                  Cmd = 'mp_ct_default_melee "weapon_knife weapon_taser"; mp_t_default_melee "weapon_knife weapon_taser"; mp_weapons_allow_zeus -1; mp_taser_recharge_time 2; mp_ct_default_secondary ""; mp_t_default_secondary ""; mp_buy_allow_guns 0; mp_buy_allow_grenades 0; mp_give_player_c4 0; mp_free_armor 2' }
  '5' = @{ Name = 'Maanlanding (lage zwaartekracht, AWP en scout)'; Cmd = 'sv_gravity 250; mp_buy_allow_guns 16; mp_startmoney 16000; mp_afterroundmoney 16000' }
  '6' = @{ Name = 'Bunnyhop, volle buy';         Cmd = 'sv_enablebunnyhopping 1; sv_autobunnyhopping 1; mp_startmoney 16000; mp_afterroundmoney 16000' }
}

function Get-CompRules([int]$Rounds) {
  "$Base; mp_maxrounds $Rounds; mp_overtime_enable 1; mp_overtime_maxrounds 6; mp_overtime_startmoney 12500; mp_halftime 1; mp_match_can_clinch 1; mp_freezetime 15; mp_roundtime_defuse 1.92; mp_buytime 20; mp_startmoney 800; mp_friendlyfire 1; $AntiGhost; mp_team_timeout_max 2; mp_teamname_1 `"$($Cfg.Team1)`"; mp_teamname_2 `"$($Cfg.Team2)`"; mp_warmup_pausetimer 1; mp_warmup_start"
}

# Workshop-aanraders (ID's gecontroleerd op de Workshop-pagina, 18-12-2026; zie het handboek).
$Workshop = @(
  @{ Name = 'AIM Map'; Id = '3084291314'; Kind = 'casual'; Cmd = '' }
  @{ Name = 'aim_redline'; Id = '3199551320'; Kind = 'casual'; Cmd = '' }
  @{ Name = 'aim_multigame'; Id = '3245740485'; Kind = 'casual'; Cmd = '' }
  @{ Name = 'awp_lego_2'; Id = '3367343580'; Kind = 'casual'; Cmd = 'mp_ct_default_primary weapon_awp; mp_t_default_primary weapon_awp' }
  @{ Name = 'Pool Day (Classic)'; Id = '3070923343'; Kind = 'casual'; Cmd = '' }
  @{ Name = 'Pool Day (Arms Race)'; Id = '3263935964'; Kind = 'ar'; Cmd = '' }
  @{ Name = 'Fy Snow'; Id = '3592238209'; Kind = 'casual'; Cmd = '' }
  @{ Name = 'Lego Multigames'; Id = '3097973183'; Kind = 'casual'; Cmd = '' }
  @{ Name = 'Prophunt Mirage'; Id = '3615968422'; Kind = 'casual'; Cmd = '' }
  @{ Name = 'Aztec'; Id = '3079692971'; Kind = 'comp'; Cmd = '' }
  @{ Name = 'Assault'; Id = '3694043544'; Kind = 'comp'; Cmd = '' }
  @{ Name = 'de_cbble (CS:GO-versie)'; Id = '3070293560'; Kind = 'comp'; Cmd = '' }
)
function Select-Workshop {
  Write-Host 'Iedereen moet de map al hebben of hem bij het joinen downloaden (zie handboek, Workshop).'
  for ($i = 0; $i -lt $Workshop.Count; $i++) { $w = $Workshop[$i]; Write-Host ("  [{0,2}] {1}  ({2}, {3})" -f ($i + 1), $w.Name, $w.Id, $w.Kind) }
  $a = (Read-Host 'Keuze').Trim()
  if (-not ($a -match '^\d+$' -and [int]$a -ge 1 -and [int]$a -le $Workshop.Count)) { Write-Host 'Geen geldige keuze.' -ForegroundColor Yellow; return }
  $w = $Workshop[[int]$a - 1]
  $x = if ($w.Cmd) { "; $($w.Cmd)" } else { '' }
  switch ($w.Kind) {
    'comp'   { Switch-Mode 0 1 $w.Id ((Get-CompRules 16) + $x) }
    'ar'     { Switch-Mode 1 0 $w.Id "$Base$x; mp_warmup_end" }
    default  { Switch-Mode 0 0 $w.Id "$Base; $AntiGhost; mp_maxrounds 16; mp_halftime 1; mp_freezetime 5; mp_friendlyfire 0$x; mp_warmup_end" }
  }
}

function Get-WingRules {
  "$Base; $AntiGhost; mp_teamname_1 `"$($Cfg.Team1)`"; mp_teamname_2 `"$($Cfg.Team2)`"; mp_warmup_pausetimer 1; mp_warmup_start"
}
# Retakes: standaard 3 T tegen 4 CT; hier verdeeld naar het aantal spelers.
function Get-RetakeRules([int]$N) {
  $t = [math]::Floor($N / 2)
  "$Base; $AntiGhost; mp_retake_t_count $t; mp_retake_ct_count $($N - $t); mp_warmup_end"
}

# ---------- Configuratie -----------------------------------------------------
function Get-Cfg {
  $c = [ordered]@{ Server = '127.0.0.1'; Port = '27015'; Password = ''; Team1 = 'Team A'; Team2 = 'Team B' }
  if (Test-Path -LiteralPath $Ini) {
    foreach ($line in Get-Content -LiteralPath $Ini -Encoding UTF8) {
      if ($line -match '^\s*(\w+)\s*=\s*(.*)$') { $c[$matches[1]] = $matches[2].Trim() }
    }
  }
  if (-not $c['Password']) { $c['Password'] = 'lielo' + (Get-Random -Minimum 1000 -Maximum 9999) }
  $c
}
function Save-Cfg {
  ($Cfg.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" }) | Set-Content -LiteralPath $Ini -Encoding UTF8
}
$Cfg = Get-Cfg
$LastRules = $null
$Extra = ''

# ---------- RCON (Source RCON-protocol over TCP) -----------------------------
function New-RconPacket([int]$Id, [int]$Type, [string]$Body) {
  $b  = [Text.Encoding]::UTF8.GetBytes($Body)
  $ms = New-Object IO.MemoryStream
  $w  = New-Object IO.BinaryWriter($ms)
  $w.Write([int](10 + $b.Length)); $w.Write([int]$Id); $w.Write([int]$Type)
  $w.Write($b); $w.Write([byte]0); $w.Write([byte]0); $w.Flush()
  , $ms.ToArray()
}
function Read-Exact($Stream, [int]$N) {
  $buf = New-Object byte[] $N; $off = 0
  while ($off -lt $N) {
    $r = $Stream.Read($buf, $off, $N - $off)
    if ($r -le 0) { throw 'Verbinding gesloten door de server.' }
    $off += $r
  }
  , $buf
}
function Read-RconPacket($Stream) {
  $len  = [BitConverter]::ToInt32((Read-Exact $Stream 4), 0)
  if ($len -lt 10 -or $len -gt 1048576) { throw "Ongeldig RCON-pakket ($len bytes)." }
  $data = Read-Exact $Stream $len
  [pscustomobject]@{
    Id   = [BitConverter]::ToInt32($data, 0)
    Type = [BitConverter]::ToInt32($data, 4)
    Body = [Text.Encoding]::UTF8.GetString($data, 8, $len - 10)
  }
}
# CS2 voert maar 511 tekens van een rcon-regel uit; de rest (bijv. de changelevel
# aan het eind) valt stil weg. Daarom lange regels in delen van max. 480 tekens,
# alleen gesplitst op ';' tussen commando's (niet binnen aanhalingstekens).
function Split-Cmd([string]$Line, [int]$Max = 480) {
  if ($Line.Length -le $Max) { return ,@($Line) }
  $cmds = New-Object System.Collections.Generic.List[string]
  $q = $false; $start = 0
  for ($i = 0; $i -lt $Line.Length; $i++) {
    $ch = $Line[$i]
    if ($ch -eq [char]34) { $q = -not $q }
    elseif ($ch -eq [char]59 -and -not $q) { $cmds.Add($Line.Substring($start, $i - $start)); $start = $i + 1 }
  }
  $cmds.Add($Line.Substring($start))
  $out = New-Object System.Collections.Generic.List[string]; $cur = ''
  foreach ($c in $cmds) {
    $c = $c.Trim(); if (-not $c) { continue }
    if (-not $cur) { $cur = $c }
    elseif ($cur.Length + 2 + $c.Length -le $Max) { $cur += '; ' + $c }
    else { $out.Add($cur); $cur = $c }
  }
  if ($cur) { $out.Add($cur) }
  , $out.ToArray()
}
function Invoke-RconOne([string]$Command) {
  $client = New-Object Net.Sockets.TcpClient
  try {
    $iar = $client.BeginConnect($Cfg.Server, [int]$Cfg.Port, $null, $null)
    if (-not $iar.AsyncWaitHandle.WaitOne(3000)) { throw "Geen verbinding met $($Cfg.Server):$($Cfg.Port). Draait de server, klopt het IP en staat de firewall open?" }
    $client.EndConnect($iar)
    $s = $client.GetStream(); $s.ReadTimeout = 5000
    $p = New-RconPacket 1 3 $Cfg.Password; $s.Write($p, 0, $p.Length)
    $auth = $null
    for ($i = 0; $i -lt 4 -and -not $auth; $i++) { $pk = Read-RconPacket $s; if ($pk.Type -eq 2) { $auth = $pk } }
    if (-not $auth -or $auth.Id -eq -1) { throw 'RCON-wachtwoord klopt niet.' }
    $p = New-RconPacket 2 2 $Command; $s.Write($p, 0, $p.Length)
    $out = New-Object Text.StringBuilder
    $s.ReadTimeout = 2500
    try { while ($true) { $pk = Read-RconPacket $s; [void]$out.Append($pk.Body); $s.ReadTimeout = 400 } } catch {}
    $out.ToString().Trim()
  } finally { $client.Close() }
}
function Invoke-Rcon([string]$Command, [switch]$Quiet) {
  $texts = @()
  foreach ($part in (Split-Cmd $Command)) {
    $t = Invoke-RconOne $part
    if ($t) { $texts += $t }
  }
  $text = $texts -join "`n"
  if (-not $Quiet) {
    Write-Host "> verstuurd naar $($Cfg.Server):$($Cfg.Port)" -ForegroundColor DarkGray
    if ($text) { Write-Host $text }
  }
  $true
}
function Send([string]$Command) {
  try { [void](Invoke-Rcon $Command) } catch { Write-Host "Mislukt: $($_.Exception.Message)" -ForegroundColor Red }
}

# Mode wisselen: stap 1 (reset + modus + map), wachten, stap 2 (regels).
function Switch-Mode([int]$Type, [int]$Mode, [string]$Map, [string]$Rules) {
  $script:LastRules = $Rules
  $script:Extra = ''
  $mapCmd = if ($Map -match '^\d+$') { "host_workshop_map $Map" } else { "changelevel $Map" }
  Write-Host "Modus en map laden: $Map ..." -ForegroundColor Cyan
  try { [void](Invoke-Rcon "$Reset; game_type $Type; game_mode $Mode; $mapCmd" -Quiet) }
  catch { Write-Host "Mislukt: $($_.Exception.Message)" -ForegroundColor Red; return }
  [void](Wait-Server 15)
  Write-Host 'Regels toepassen ...' -ForegroundColor Cyan
  Send $Rules
  Write-Host 'Klaar. Klopt iets niet (bots, rondes)? Kies [A] om de regels opnieuw te sturen.' -ForegroundColor Green
}
function Wait-Server([int]$MinSeconds, [int]$MaxSeconds = 120) {
  Start-Sleep -Seconds $MinSeconds
  $t = [Diagnostics.Stopwatch]::StartNew()
  while ($t.Elapsed.TotalSeconds -lt $MaxSeconds) {
    try { if (Invoke-Rcon 'status' -Quiet) { Start-Sleep -Seconds 3; return $true } } catch { Start-Sleep -Seconds 3 }
    Write-Host '.' -NoNewline
  }
  Write-Host ''
  Write-Host 'Server reageert (nog) niet.' -ForegroundColor Yellow
  $false
}

# ---------- Host: server starten ---------------------------------------------
function Find-CS2 {
  $libs = New-Object System.Collections.Generic.List[string]
  foreach ($k in 'HKCU:\Software\Valve\Steam', 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam') {
    try {
      $p = Get-ItemProperty -Path $k -ErrorAction Stop
      foreach ($v in $p.SteamPath, $p.InstallPath) { if ($v) { $libs.Add(($v -replace '/', '\')) } }
    } catch {}
  }
  foreach ($root in @($libs)) {
    $vdf = Join-Path $root 'steamapps\libraryfolders.vdf'
    if (Test-Path -LiteralPath $vdf) {
      foreach ($m in [regex]::Matches((Get-Content -LiteralPath $vdf -Raw), '"path"\s+"([^"]+)"')) { $libs.Add(($m.Groups[1].Value -replace '\\\\', '\')) }
    }
  }
  $libs.Add('C:\Program Files (x86)\Steam')
  foreach ($lib in ($libs | Select-Object -Unique)) {
    $exe = Join-Path $lib 'steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe'
    if (Test-Path -LiteralPath $exe) { return $exe }
  }
  $null
}
function Get-LanIP {
  try {
    @(Get-NetIPConfiguration | Where-Object { $_.IPv4DefaultGateway -and $_.NetAdapter.Status -eq 'Up' } | ForEach-Object { $_.IPv4Address.IPAddress })
  } catch { @() }
}
function Start-Server {
  $exe = Find-CS2
  if (-not $exe) { Write-Host 'CS2 niet gevonden. Staat het spel via Steam op deze pc?' -ForegroundColor Red; return }
  $map = Select-Map $MapsComp 'Met welke map start de server?' $RecComp
  if (-not $map) { return }
  $argLine = "-dedicated -console -usercon -port $($Cfg.Port) -maxplayers 12 +sv_lan 1 +game_type 0 +game_mode 1 +map $map +rcon_password $($Cfg.Password) +hostname LieLoLan +log on +sv_logfile 1 +mp_logdetail 3"
  Write-Host "Server starten: $exe" -ForegroundColor Cyan
  Start-Process -FilePath $exe -ArgumentList $argLine -WorkingDirectory (Split-Path -Parent $exe)
  $Cfg['Server'] = '127.0.0.1'; Save-Cfg
  Write-Host 'Wachten tot de server klaar is (dit kan een minuut duren)' -NoNewline
  if (Wait-Server 20) {
    $script:LastRules = Get-CompRules 24
    Send $LastRules
    Write-Host ''
    Write-Host 'Server draait. Sluit het zwarte servervenster NIET: dan stopt de server.' -ForegroundColor Green
  }
  Show-Info
  Write-Host 'Zelf meespelen: start CS2 gewoon via Steam en typ in de console:  connect localhost:27015' -ForegroundColor Yellow
}
function Show-Info {
  Write-Host ''
  Write-Host '--- Vertel dit aan de rest ---' -ForegroundColor Cyan
  $ips = @(Get-LanIP)
  if ($ips.Count -eq 0) { $ips = @('<ip van de host>') }
  foreach ($ip in $ips) { Write-Host "  Meedoen (CS2-console):  connect ${ip}:$($Cfg.Port)" }
  Write-Host "  Bedienen met deze tool: server-IP $($ips[0]), RCON-wachtwoord $($Cfg.Password)"
}
function Fix-Firewall {
  $exe = Find-CS2
  if (-not $exe) { Write-Host 'CS2 niet gevonden.' -ForegroundColor Red; return }
  $ps = "New-NetFirewallRule -DisplayName 'LieLoLan CS2' -Direction Inbound -Program '$exe' -Action Allow -Profile Any | Out-Null; Get-NetConnectionProfile -ErrorAction SilentlyContinue | Set-NetConnectionProfile -NetworkCategory Private; Write-Host 'Gereed.'; Start-Sleep 3"
  $enc = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($ps))
  try {
    Start-Process powershell -Verb RunAs -ArgumentList "-NoProfile -ExecutionPolicy Bypass -EncodedCommand $enc" -Wait
    Write-Host 'Firewallregel toegevoegd en netwerk op Prive gezet.' -ForegroundColor Green
  } catch { Write-Host 'Geannuleerd of geen beheerdersrechten.' -ForegroundColor Yellow }
}

# ---------- Menu-hulpjes -----------------------------------------------------
function Select-Map([string[]]$Maps, [string]$Question, [int]$Rec = 0) {
  Write-Host $Question
  for ($i = 0; $i -lt $Maps.Count; $i++) { Write-Host ("  [{0,2}] {1}{2}" -f ($i + 1), $Maps[$i], $(if ($i -lt $Rec) { '   (aanrader)' } else { '' })) }
  Write-Host '  of typ een Workshop-ID (alleen cijfers)'
  $a = (Read-Host 'Keuze').Trim()
  if ($a -match '^\d{6,}$') { return $a }
  if ($a -match '^\d+$' -and [int]$a -ge 1 -and [int]$a -le $Maps.Count) { return $Maps[[int]$a - 1] }
  Write-Host 'Geen geldige keuze.' -ForegroundColor Yellow
  $null
}
function Set-Connection {
  $v = Read-Host "Server-IP [$($Cfg.Server)]";     if ($v) { $Cfg['Server'] = $v.Trim() }
  $v = Read-Host "Poort [$($Cfg.Port)]";           if ($v) { $Cfg['Port'] = $v.Trim() }
  $v = Read-Host "RCON-wachtwoord [$($Cfg.Password)]"; if ($v) { $Cfg['Password'] = $v.Trim() }
  $v = Read-Host "Naam team 1, begint als CT [$($Cfg.Team1)]"; if ($v) { $Cfg['Team1'] = ($v -replace '[";]', '').Trim() }
  $v = Read-Host "Naam team 2, begint als T [$($Cfg.Team2)]";  if ($v) { $Cfg['Team2'] = ($v -replace '[";]', '').Trim() }
  Save-Cfg
  try { [void](Invoke-Rcon 'status' -Quiet); Write-Host 'Verbinding werkt.' -ForegroundColor Green }
  catch { Write-Host "Nog geen verbinding: $($_.Exception.Message)" -ForegroundColor Yellow }
}
function Invoke-Custom {
  Write-Host 'Plak een regel van de LieLoLan-webpagina (doel: deze tool) of typ zelf een commando.'
  $line = Read-Host '>'
  if (-not $line) { return }
  # "lielo_wait N" splitst de regel: eerst stap 1, dan wachten, dan stap 2.
  $parts = [regex]::Split($line, ';\s*lielo_wait\s+(\d+)\s*;?')
  if ($parts.Count -ge 3) {
    try { [void](Invoke-Rcon $parts[0] -Quiet) } catch { Write-Host "Mislukt: $($_.Exception.Message)" -ForegroundColor Red; return }
    Write-Host 'Map laden' -NoNewline
    [void](Wait-Server ([int]$parts[1]))
    $script:LastRules = $parts[2]
    Send $parts[2]
    Write-Host 'Klaar.' -ForegroundColor Green
  } else { Send $line }
}

function Show-Menu {
  Write-Host ''
  Write-Host '==================  LieLoLan CS2  ==================' -ForegroundColor Cyan
  Write-Host "  Server: $($Cfg.Server):$($Cfg.Port)   RCON-wachtwoord: $($Cfg.Password)"
  Write-Host "  Teams:  $($Cfg.Team1) (CT)  vs  $($Cfg.Team2) (T)"
  Write-Host ' HOST'
  Write-Host '   [H] Server starten op DEZE pc      [F] Firewall + netwerk goedzetten (admin)'
  Write-Host '   [I] IP-adres en meedoen-info tonen'
  Write-Host ' VERBINDING'
  Write-Host '   [V] Server-IP, wachtwoord en teamnamen instellen'
  Write-Host ' SPELMODUS (wisselt de map)'
  Write-Host '   [1] 4v4 Competitive, 24 rondes (MR12) + overtime'
  Write-Host '   [2] 4v4 Kort, 16 rondes (MR8) + overtime'
  Write-Host '   [3] Arms Race (gungame)          [4] Deathmatch (10 min)'
  Write-Host '   [5] Fun-ronde (messen, deagle, zeus, maanlanding ...)'
  Write-Host '   [6] Wingman 2v2 (max. 4 spelers)    [7] Retakes (4 tot 8 spelers)'
  Write-Host '   [8] Workshop-map (aanraders)'
  Write-Host ' TIJDENS HET SPEL'
  Write-Host '   [W] Warmup stoppen = wedstrijd start   [P] Pauze   [U] Verder'
  Write-Host '   [R] Herstart wedstrijd   [S] Teams wisselen   [B] Bots eruit'
  Write-Host '   [O] Oneven teams (4v3): extra geld of 1 bot'
  Write-Host '   [A] Regels opnieuw toepassen   [C] Eigen commando / plakken'
  Write-Host '   [Q] Afsluiten (de server blijft draaien)'
}

# ---------- Hoofdlus ---------------------------------------------------------
$running = $true
while ($running) {
  Show-Menu
  $k = (Read-Host 'Keuze').Trim().ToUpper()
  switch ($k) {
    'H' { Start-Server }
    'F' { Fix-Firewall }
    'I' { Show-Info }
    'V' { Set-Connection }
    '1' { $m = Select-Map $MapsComp 'Welke map?' $RecComp; if ($m) { Switch-Mode 0 1 $m (Get-CompRules 24) } }
    '2' { $m = Select-Map $MapsComp 'Welke map?' $RecComp; if ($m) { Switch-Mode 0 1 $m (Get-CompRules 16) } }
    '3' { $m = Select-Map $MapsAR 'Welke Arms Race-map?' 3; if ($m) { Switch-Mode 1 0 $m "$Base; mp_warmup_end" } }
    '4' { $m = Select-Map $MapsComp 'Welke map?' $RecComp; if ($m) { Switch-Mode 1 2 $m "$Base; mp_timelimit 10; mp_teammates_are_enemies 1; mp_warmup_end" } }
    '5' {
      foreach ($f in $Fun.GetEnumerator()) { Write-Host ("  [{0}] {1}" -f $f.Key, $f.Value.Name) }
      $f = $Fun[(Read-Host 'Welke fun-ronde?').Trim()]
      if ($f) {
        $m = Select-Map $MapsComp 'Welke map?' $RecComp
        if ($m) { Switch-Mode 0 0 $m "$Base; $AntiGhost; mp_maxrounds 16; mp_halftime 1; mp_freezetime 5; mp_friendlyfire 0; $($f.Cmd); mp_warmup_end" }
      }
    }
    '6' { $m = Select-Map $MapsWing 'Welke Wingman-map?' 3; if ($m) { Switch-Mode 0 2 $m (Get-WingRules) } }
    '7' {
      $n = (Read-Host 'Met hoeveel spelers (4-8)?').Trim()
      if ($n -match '^[4-8]$') {
        $m = Select-Map $MapsRetake 'Welke Retakes-map?' 5
        if ($m) { Switch-Mode 0 5 $m (Get-RetakeRules ([int]$n)) }
      } else { Write-Host 'Kies 4 tot en met 8.' -ForegroundColor Yellow }
    }
    '8' { Select-Workshop }
    'O' {
      foreach ($u in $Uneven.GetEnumerator()) { Write-Host ("  [{0}] {1}" -f $u.Key, $u.Value.Name) }
      $uk = (Read-Host 'Keuze').Trim(); $u = $Uneven[$uk]
      if ($u) { $script:Extra = $(if ($uk -eq '0') { '' } else { $u.Cmd }); Send $u.Cmd }
    }
    'W' { Send 'mp_warmup_pausetimer 0; mp_warmup_end' }
    'P' { Send 'mp_pause_match' }
    'U' { Send 'mp_unpause_match' }
    'R' { Send 'mp_restartgame 3' }
    'S' { Send 'mp_swapteams' }
    'B' { Send 'bot_kick; bot_quota 0' }
    'A' { if ($LastRules) { Send $(if ($Extra) { "$LastRules; $Extra" } else { $LastRules }) } else { Write-Host 'Nog geen regels verstuurd in deze sessie.' } }
    'C' { Invoke-Custom }
    'Q' { $running = $false }
    default { }
  }
}
