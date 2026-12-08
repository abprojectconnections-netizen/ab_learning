<#
  Runs the whole app locally against the LOCAL MySQL database (Go API + MySQL
  in Docker). The Flutter app talks to the API through API_BASE_URL.

  Sign-in (-Auth):
    firebase (default)  Firebase Authentication of -FirebaseProject, then the ID
                        token is exchanged for an API session. Roles stay in MySQL.
    api                 email + password checked by the API itself.

    powershell -ExecutionPolicy Bypass -File scripts/dev-mysql.ps1
    powershell -ExecutionPolicy Bypass -File scripts/dev-mysql.ps1 -SeedFirebaseAccounts -ServiceAccountKey C:\keys\absmart-sa.json
    powershell -ExecutionPolicy Bypass -File scripts/dev-mysql.ps1 -Auth api
    powershell -ExecutionPolicy Bypass -File scripts/dev-mysql.ps1 -NoApp      # backend only

  -SeedFirebaseAccounts creates (or resets) Firebase users for the MySQL demo
  accounts (*@ablearning.co, password Password123!, email verified) in
  -FirebaseProject. That password is public: anyone with it can sign in to
  those accounts on that project.

  Requires: Docker Desktop (running), Flutter SDK; for -Auth firebase also the
  Firebase CLI (firebase login) and Email/Password sign-in enabled in the console.
  Data stays in the Docker volume `mysql_data`; this script never deletes it.
#>
param(
  [ValidateSet('firebase', 'api')][string]$Auth = 'firebase',
  [string]$FirebaseProject = 'absmart-350e5',
  [string]$WebAppId = '',
  [switch]$SeedFirebaseAccounts,
  [string]$ServiceAccountKey = '',
  [string]$Device = 'chrome',
  [switch]$NoApp
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$backend = Join-Path $root 'backend'

function Step($text) { Write-Host "`n==> $text" -ForegroundColor Cyan }
function Require([string]$cmd, [string]$hint) {
  if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { throw "'$cmd' was not found. $hint" }
}
function Check($what) { if ($LASTEXITCODE -ne 0) { throw "$what failed (exit code $LASTEXITCODE)." } }
function EnvValue($file, $key) {
  $line = Get-Content $file | Where-Object { $_ -match "^$key=" } | Select-Object -First 1
  if ($line) { return ($line -replace "^$key=", '').Trim() }
  return $null
}

Require 'docker' 'Install Docker Desktop and start it.'
if (-not $NoApp) { Require 'flutter' 'Install the Flutter SDK and add it to PATH.' }
if ($Auth -eq 'firebase' -or $SeedFirebaseAccounts) { Require 'firebase' 'Run: npm install -g firebase-tools, then firebase login' }
if ($SeedFirebaseAccounts) {
  Require 'node' 'Install Node 22.'
  if (-not $ServiceAccountKey -or -not (Test-Path $ServiceAccountKey)) {
    throw '-SeedFirebaseAccounts needs -ServiceAccountKey <path to the project service account JSON>.'
  }
  $keyPath = (Resolve-Path $ServiceAccountKey).Path
  if ($keyPath.StartsWith((Resolve-Path $root).Path, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Keep the service account key outside the repository (it must never be committed).'
  }
}
# Is the Docker engine up? (stderr must not become a terminating error
# under ErrorActionPreference=Stop in Windows PowerShell 5.1.)
function Test-DockerEngine {
  $old = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try { docker info *> $null; return ($LASTEXITCODE -eq 0) } catch { return $false } finally { $ErrorActionPreference = $old }
}
if (-not (Test-DockerEngine)) {
  $desktop = Join-Path $env:ProgramFiles 'Docker\Docker\Docker Desktop.exe'
  if (-not (Test-Path $desktop)) { throw 'Docker is not running. Start Docker Desktop and try again.' }
  Write-Host 'Docker Desktop is not running - starting it (this can take a minute)...'
  Start-Process -FilePath $desktop | Out-Null
  $deadline = (Get-Date).AddMinutes(3)
  while (-not (Test-DockerEngine)) {
    if ((Get-Date) -gt $deadline) { throw 'Docker Desktop did not become ready within 3 minutes. Open it, wait until it says "Engine running", then run this script again.' }
    Start-Sleep -Seconds 5
  }
  Write-Host 'Docker is ready.'
}

# ---- backend/.env (git-ignored). Created once with random local secrets. ----
$envFile = Join-Path $backend '.env'
if (Test-Path $envFile) {
  if (-not (EnvValue $envFile 'MYSQL_ROOT_PASSWORD')) {
    throw "backend/.env is in an old format (no MYSQL_ROOT_PASSWORD). Rename it (e.g. to .env.backup) and run again."
  }
  Write-Host 'backend/.env exists; keeping its secrets.' -ForegroundColor Yellow
} else {
  Step 'Creating backend/.env with generated local secrets'
  $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
  function RandHex([int]$bytes) {
    $b = New-Object byte[] $bytes; $rng.GetBytes($b)
    return -join ($b | ForEach-Object { $_.ToString('x2') })
  }
  $lines = Get-Content (Join-Path $backend 'env/local.env.example') | ForEach-Object {
    if ($_ -like '*__GENERATE_LONG__*') { $_.Replace('__GENERATE_LONG__', (RandHex 32)) }
    elseif ($_ -like '*__GENERATE__*') { $_.Replace('__GENERATE__', (RandHex 16)) }
    else { $_ }
  }
  # LF line endings, no BOM, so Docker Compose reads the values exactly.
  [IO.File]::WriteAllText($envFile, (($lines -join "`n") + "`n"), (New-Object Text.UTF8Encoding $false))
}

# The API accepts Firebase tokens of exactly this project.
$apiFirebase = if ($Auth -eq 'firebase') { $FirebaseProject } else { '' }
$text = [IO.File]::ReadAllText($envFile) -replace "`r`n", "`n"
if ($text -match '(?m)^FIREBASE_PROJECT_ID=.*$') {
  $text = $text -replace '(?m)^FIREBASE_PROJECT_ID=.*$', "FIREBASE_PROJECT_ID=$apiFirebase"
} else {
  $text = $text.TrimEnd("`n") + "`nFIREBASE_PROJECT_ID=$apiFirebase`n"
}
[IO.File]::WriteAllText($envFile, $text, (New-Object Text.UTF8Encoding $false))

# ---- Free the host ports (MySQL, API) before docker compose ---------------
# Our own containers are fine. Containers of the older compose project
# "backend" (from before COMPOSE_PROJECT_NAME) are stopped, never removed, so
# their volumes stay. Anything else keeps its port and we move to a free one.
function Set-EnvValue($file, $key, $value) {
  $t = [IO.File]::ReadAllText($file) -replace "`r`n", "`n"
  if ($t -match "(?m)^$key=.*$") { $t = $t -replace "(?m)^$key=.*$", "$key=$value" }
  else { $t = $t.TrimEnd("`n") + "`n$key=$value`n" }
  [IO.File]::WriteAllText($file, $t, (New-Object Text.UTF8Encoding $false))
}
function Test-PortFree([int]$port) {
  $l = New-Object Net.Sockets.TcpListener([Net.IPAddress]::Parse('127.0.0.1'), $port)
  try { $l.Start(); $l.Stop(); return $true } catch { return $false }
}
$project = EnvValue $envFile 'COMPOSE_PROJECT_NAME'
if (-not $project) { $project = 'backend' }
foreach ($spec in @(@{ Key = 'MYSQL_HOST_PORT'; Default = 3307 }, @{ Key = 'API_HOST_PORT'; Default = 8080 })) {
  $port = [int]$(if (EnvValue $envFile $spec.Key) { EnvValue $envFile $spec.Key } else { $spec.Default })
  $holders = docker ps --filter "publish=$port" --format '{{.Names}}|{{.Label "com.docker.compose.project"}}'
  $ours = $false
  foreach ($h in @($holders | Where-Object { $_ })) {
    $name, $owner = $h -split '\|', 2
    if ($owner -eq $project) { $ours = $true; continue }
    if ($owner -eq 'backend') {
      Write-Host "Stopping old container $name (port $port; its data is kept)." -ForegroundColor Yellow
      docker update --restart=no $name *> $null
      docker stop $name | Out-Null
      for ($i = 0; $i -lt 10 -and -not (Test-PortFree $port); $i++) { Start-Sleep -Milliseconds 500 }
    } else {
      Write-Host "Port $port is used by container '$name' (project '$owner'); it is left running." -ForegroundColor Yellow
    }
  }
  if (-not $ours -and -not (Test-PortFree $port)) {
    $new = $port + 1
    while (-not (Test-PortFree $new)) { $new++ }
    Write-Host "Port $port is busy; using $new for $($spec.Key) (saved in backend/.env)." -ForegroundColor Yellow
    Set-EnvValue $envFile $spec.Key $new
  }
}

$origin = EnvValue $envFile 'CORS_ALLOW_ORIGIN'
$webPort = if ($origin -match ':(\d+)$') { $Matches[1] } else { '56901' }
$apiPort = EnvValue $envFile 'API_HOST_PORT'
if (-not $apiPort) { $apiPort = '8080' }

# ---- Start MySQL + API -----------------------------------------------------
Step 'Starting MySQL and the API (docker compose)'
Push-Location $backend
try {
  docker compose up --build -d
  Check 'docker compose up'

  Step "Waiting for the API on http://127.0.0.1:$apiPort"
  $deadline = (Get-Date).AddMinutes(5)
  while ($true) {
    try {
      $r = Invoke-WebRequest -UseBasicParsing -TimeoutSec 3 "http://127.0.0.1:$apiPort/api/v1/health"
      if ($r.StatusCode -eq 200) { break }
    } catch { }
    if ((Get-Date) -gt $deadline) {
      docker compose logs --tail 60 api
      throw 'The API did not become healthy within 5 minutes (logs above).'
    }
    Start-Sleep -Seconds 3
  }

  Step 'Loading demo data into the local MySQL (only the first time)'
  docker compose exec -T api ab-seed
  Check 'Demo seed'
} finally { Pop-Location }

# ---- Firebase users for the MySQL demo accounts (optional) ----------------
if ($SeedFirebaseAccounts) {
  Write-Host "This creates/resets Firebase users *@ablearning.co (password Password123!, verified) in '$FirebaseProject'." -ForegroundColor Yellow
  $answer = Read-Host 'Type the project id to continue'
  if ($answer -ne $FirebaseProject) { throw 'Cancelled.' }
  Push-Location (Join-Path $root 'functions')
  try {
    if (-not (Test-Path node_modules)) { npm ci; Check 'npm ci' }
    $env:GOOGLE_APPLICATION_CREDENTIALS = $keyPath
    $env:GCLOUD_PROJECT = $FirebaseProject
    $env:API_LOGIN_SEED_PROJECT = $FirebaseProject
    $env:API_LOGIN_SEED_CONFIRM = "create-public-api-login-accounts-in-$FirebaseProject"
    node seed_api_login_accounts.js
    Check 'Firebase account seed'
  } finally {
    Remove-Item Env:GOOGLE_APPLICATION_CREDENTIALS, Env:API_LOGIN_SEED_PROJECT, Env:API_LOGIN_SEED_CONFIRM -ErrorAction SilentlyContinue
    Pop-Location
  }
}

Write-Host "`nAPI:   http://127.0.0.1:$apiPort/api/v1/health" -ForegroundColor Green
Write-Host "MySQL: 127.0.0.1:$(EnvValue $envFile 'MYSQL_HOST_PORT') (user/password in backend/.env)" -ForegroundColor Green
Write-Host "Sign-in: $Auth$(if ($Auth -eq 'firebase') { " (Firebase project $FirebaseProject)" })" -ForegroundColor Green
Write-Host 'Accounts (password Password123!): learner@ / instructor@ / corpadmin@ / corpmanager@ / employer@ / admin@ / superadmin@ablearning.co' -ForegroundColor Green
if ($Auth -eq 'firebase' -and -not $SeedFirebaseAccounts) {
  Write-Host 'With -Auth firebase those accounts must also exist in Firebase: run once with -SeedFirebaseAccounts -ServiceAccountKey <key>.' -ForegroundColor Yellow
}

if ($NoApp) { return }

# ---- Flutter app against the local API ------------------------------------
# absmart-350e5 has several Web apps; "ablearnning" is AB Learning's (public client config).
if (-not $WebAppId -and $FirebaseProject -eq 'absmart-350e5') { $WebAppId = '1:50456096346:web:4d2430b8117a5b64bf3263' }
$defines = [ordered]@{ ENV = 'dev'; API_BASE_URL = "http://localhost:$apiPort"; AUTH_PROVIDER = $Auth }
if ($Auth -eq 'firebase') {
  Step "Reading the web app config of $FirebaseProject"
  $sdkArgs = @('apps:sdkconfig', 'WEB')
  if ($WebAppId) { $sdkArgs += $WebAppId }
  $raw = firebase @sdkArgs --project $FirebaseProject --json | Out-String
  $cfg = ($raw | ConvertFrom-Json).result.sdkConfig
  if (-not $cfg -or -not $cfg.apiKey) {
    throw "No Web app config found. If the project has several Web apps, pass -WebAppId (firebase apps:list WEB --project $FirebaseProject)."
  }
  $defines.FIREBASE_API_KEY = $cfg.apiKey
  $defines.FIREBASE_PROJECT_ID = $cfg.projectId
  $defines.FIREBASE_MESSAGING_SENDER_ID = $cfg.messagingSenderId
  $defines.FIREBASE_APP_ID_WEB = $cfg.appId
  $defines.FIREBASE_AUTH_DOMAIN = $cfg.authDomain
  $defines.FIREBASE_STORAGE_BUCKET = $cfg.storageBucket
}
$defineFile = Join-Path $root 'env/local-api.json'   # git-ignored (env/*.json)
[IO.File]::WriteAllText($defineFile, ($defines | ConvertTo-Json), (New-Object Text.UTF8Encoding $false))

Step "Running the app on http://localhost:$webPort (API + MySQL, sign-in: $Auth)"
Set-Location $root
flutter pub get
Check 'flutter pub get'
flutter run -d $Device --web-port $webPort --dart-define-from-file=env/local-api.json
