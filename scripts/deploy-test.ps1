<#
  Builds the Flutter web app, deploys it with rules/indexes/storage (and,
  optionally, Cloud Functions) to a Firebase TEST project, then seeds about
  40 demo records per menu for every role.

  Approved by the project owner for absmart-350e5 (2026-12-03). The demo
  accounts use the public password Demo#12345, so anyone with it can sign in
  to them on this project. Production use needs a separate approval.

  Prerequisites (once):
    - firebase login            (Firebase CLI, same account as the console)
    - Flutter SDK on PATH, Node 22, npm ci in functions/
    - Firebase console > Authentication > Sign-in method: enable Email/Password
    - A Web app registered in the project (the script reads its config)
    - For -Seed: a service account key, Firebase console > Project settings >
      Service accounts > Generate new private key. Keep it OUTSIDE the repo.

  Usage:
    powershell -ExecutionPolicy Bypass -File scripts/deploy-test.ps1 -Project absmart-350e5 -Seed -ServiceAccountKey C:\keys\absmart-sa.json
    ... -SkipFunctions   # Spark plan, or deploy without Cloud Functions
    ... -MockFunctions   # no Cloud Functions: function-backed screens are simulated
                         # (implies -SkipFunctions; shows a banner on those screens)
    ... -SkipStorage     # project without Cloud Storage (new projects on Spark)
    ... -SeedOnly        # only (re)seed data, no build or deploy
#>
param(
  [Parameter(Mandatory = $true)][string]$Project,
  [switch]$Seed,
  [switch]$SeedOnly,
  [switch]$SkipFunctions,
  [switch]$MockFunctions,
  [switch]$SkipStorage,
  [string]$ServiceAccountKey = '',
  [string]$WebAppId = ''   # needed only when the project has more than one Web app
)
$ErrorActionPreference = 'Stop'
if ($MockFunctions) { $SkipFunctions = $true }
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Step($text) { Write-Host "`n==> $text" -ForegroundColor Cyan }
function Need($cmd) { if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) { throw "'$cmd' is not on PATH." } }

Need firebase
if (-not $SeedOnly) { Need flutter }
if ($Seed -or $SeedOnly) {
  Need node
  if (-not $ServiceAccountKey -or -not (Test-Path $ServiceAccountKey)) {
    throw "-ServiceAccountKey <path to the project's service account JSON> is required to seed."
  }
  $full = (Resolve-Path $ServiceAccountKey).Path
  if ($full.StartsWith((Resolve-Path $root).Path, [StringComparison]::OrdinalIgnoreCase)) {
    throw "Keep the service account key outside the repository (it must never be committed)."
  }
}

Write-Host "This will update Firebase project '$Project':" -ForegroundColor Yellow
if (-not $SeedOnly) {
  Write-Host "  - Hosting (web app), Firestore rules + indexes$(if (-not $SkipStorage) { ', Storage rules' })$(if (-not $SkipFunctions) { ', Cloud Functions' })"
  Write-Host "    (rules apply to EVERY app that uses this project)"
}
if ($Seed -or $SeedOnly) { Write-Host "  - Demo accounts (password Demo#12345) and ~2,000 demo-* documents (merge, nothing deleted)" }
$answer = Read-Host "Type the project id to continue"
if ($answer -ne $Project) { throw "Cancelled." }

if (-not $SeedOnly) {
  Step "Reading the web app config of $Project"
  $sdkArgs = @('apps:sdkconfig', 'WEB')
  if ($WebAppId) { $sdkArgs += $WebAppId }
  $raw = firebase @sdkArgs --project $Project --json | Out-String
  $cfg = ($raw | ConvertFrom-Json).result.sdkConfig
  if (-not $cfg -or -not $cfg.apiKey) {
    throw "No Web app config found. List apps with 'firebase apps:list WEB --project $Project' and pass -WebAppId, or register one: firebase apps:create WEB ""AB Learning Web"" --project $Project"
  }
  $envFile = "env/deploy-$Project.json"   # git-ignored (env/*.json)
  @{
    ENV                          = 'beta'
    FIREBASE_API_KEY             = $cfg.apiKey
    FIREBASE_PROJECT_ID          = $cfg.projectId
    FIREBASE_MESSAGING_SENDER_ID = $cfg.messagingSenderId
    FIREBASE_APP_ID_WEB          = $cfg.appId
    FIREBASE_AUTH_DOMAIN         = $cfg.authDomain
    FIREBASE_STORAGE_BUCKET      = $cfg.storageBucket
    MOCK_CLOUD_FUNCTIONS         = $(if ($MockFunctions) { 'true' } else { 'false' })
  } | ConvertTo-Json | Set-Content -Encoding utf8 $envFile

  Step "Building the web app"
  flutter pub get
  flutter build web --release --dart-define-from-file=$envFile

  Step "Deploying"
  $only = 'hosting,firestore:rules,firestore:indexes'
  if (-not $SkipStorage) { $only += ',storage' }
  if (-not $SkipFunctions) {
    Push-Location functions; npm ci; Pop-Location
    $only += ',functions'
    Write-Host "Cloud Functions need the Blaze plan. If asked for STRIPE_SECRET_KEY / STRIPE_WEBHOOK_SECRET," -ForegroundColor Yellow
    Write-Host "enter Stripe TEST values only (sk_test_..., whsec_...), never live keys." -ForegroundColor Yellow
  }
  firebase deploy --only $only --project $Project
}

if ($Seed -or $SeedOnly) {
  Step "Seeding demo data"
  Push-Location functions
  if (-not (Test-Path node_modules)) { npm ci }
  $env:GOOGLE_APPLICATION_CREDENTIALS = $full
  $env:GCLOUD_PROJECT = $Project
  $env:DEMO_SEED_PROJECT = $Project
  $env:DEMO_SEED_CONFIRM = "create-public-demo-accounts-in-$Project"
  try { node seed_dev_demo.js } finally {
    Remove-Item Env:GOOGLE_APPLICATION_CREDENTIALS, Env:DEMO_SEED_PROJECT, Env:DEMO_SEED_CONFIRM -ErrorAction SilentlyContinue
    Pop-Location
  }
}

Write-Host "`nDone. Open https://$Project.web.app" -ForegroundColor Green
Write-Host "Accounts (password Demo#12345): learner@, instructor@, corpadmin@, corpmanager@, employer@, admin@, superadmin@demo.test"
