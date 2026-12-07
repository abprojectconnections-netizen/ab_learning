<#
  Sets up a Firebase project used ONLY for testing AB Learning, so demo
  accounts with public passwords never live in a project shared with other
  apps. Safe to re-run: every step checks first and skips what exists.

    powershell -ExecutionPolicy Bypass -File scripts/setup-test-project.ps1 -Project ab-learning-test
    # after the two console steps it prints:
    powershell -ExecutionPolicy Bypass -File scripts/setup-test-project.ps1 -Project ab-learning-test -ServiceAccountKey C:\keys\ab-learning-test.json

  Steps
    1. creates the project (firebase projects:create) if it does not exist
    2. registers one Web app if the project has none
    3. creates the Firestore database (default) in -Location if missing
    4. CONSOLE (manual): enable Email/Password sign-in; download a service
       account key OUTSIDE the repository
    5. with -ServiceAccountKey: deploy-test.ps1 -MockFunctions -SkipStorage -Seed
       (Spark plan: no Cloud Functions, no Cloud Storage; the app runs in
       simulation mode with a banner)

  Requires the Firebase CLI logged in (firebase login). Nothing is deleted.
  The location of a Firestore database cannot be changed later.
#>
param(
  [Parameter(Mandatory = $true)]
  [ValidatePattern('^[a-z][a-z0-9-]{4,28}[a-z0-9]$')]
  [string]$Project,
  [string]$DisplayName = 'AB Learning Test',
  [string]$Location = 'asia-southeast1',
  [string]$ServiceAccountKey = ''
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot

function Step($text) { Write-Host "`n==> $text" -ForegroundColor Cyan }
function Check($what) { if ($LASTEXITCODE -ne 0) { throw "$what failed (exit code $LASTEXITCODE)." } }
function FirebaseJson([string[]]$cliArgs) {
  $raw = firebase @cliArgs --json 2>$null | Out-String
  if ($LASTEXITCODE -ne 0) { return $null }
  try { return ($raw | ConvertFrom-Json).result } catch { return $null }
}

if (-not (Get-Command firebase -ErrorAction SilentlyContinue)) {
  throw "'firebase' was not found. Run: npm install -g firebase-tools, then firebase login"
}
if ($Project -eq 'absmart-350e5') {
  throw 'absmart-350e5 is shared with other apps; choose a new project id for testing.'
}

# ---- 1. Project ------------------------------------------------------------
Step "Project $Project"
$projects = FirebaseJson @('projects:list')
if ($null -eq $projects) { throw 'Could not list your Firebase projects. Run firebase login and try again.' }
if ($projects | Where-Object { $_.projectId -eq $Project }) {
  Write-Host 'exists; keeping it.'
} else {
  Write-Host "This creates a new Google Cloud + Firebase project '$Project' ($DisplayName) on the free Spark plan." -ForegroundColor Yellow
  if ((Read-Host 'Type the project id to create it') -ne $Project) { throw 'Cancelled.' }
  firebase projects:create $Project --display-name $DisplayName
  Check 'firebase projects:create'
}

# ---- 2. Web app --------------------------------------------------------------
Step 'Web app'
$apps = @(FirebaseJson @('apps:list', 'WEB', '--project', $Project))
if ($apps.Count -gt 0 -and $apps[0]) {
  Write-Host "exists: $($apps[0].displayName) ($($apps[0].appId))"
  if ($apps.Count -gt 1) { Write-Host 'Several Web apps: pass -WebAppId to deploy-test.ps1.' -ForegroundColor Yellow }
} else {
  firebase apps:create WEB 'AB Learning Web' --project $Project
  Check 'firebase apps:create'
}

# ---- 3. Firestore database -------------------------------------------------
Step "Firestore database (default) in $Location"
$dbs = @(FirebaseJson @('firestore:databases:list', '--project', $Project))
if ($dbs | Where-Object { "$($_.name)" -like '*/databases/(default)' }) {
  Write-Host 'exists; keeping it.'
} else {
  Write-Host "The location cannot be changed later." -ForegroundColor Yellow
  firebase firestore:databases:create '(default)' --location $Location --project $Project
  Check 'firebase firestore:databases:create'
}

# ---- 4. Console steps ---------------------------------------------------------
Step 'Two steps in the Firebase console (once)'
Write-Host "  a. Enable Email/Password sign-in:"
Write-Host "     https://console.firebase.google.com/project/$Project/authentication/providers"
Write-Host "  b. Generate a service account key and save it OUTSIDE this folder, e.g. C:\keys\$Project.json:"
Write-Host "     https://console.firebase.google.com/project/$Project/settings/serviceaccounts/adminsdk"

if (-not $ServiceAccountKey) {
  Write-Host "`nThen run again with -ServiceAccountKey C:\keys\$Project.json to deploy and load the demo data." -ForegroundColor Green
  return
}
if (-not (Test-Path $ServiceAccountKey)) { throw "Service account key not found: $ServiceAccountKey" }

# ---- 5. Deploy + demo data ---------------------------------------------------
Step 'Deploying the app in simulation mode and loading the demo data'
# deploy-test.ps1 stops this script with an error if any of its steps fails.
& (Join-Path $PSScriptRoot 'deploy-test.ps1') -Project $Project -MockFunctions -SkipStorage -Seed -ServiceAccountKey $ServiceAccountKey

Write-Host "`nDone: https://$Project.web.app (accounts *@demo.test, password Demo#12345)." -ForegroundColor Green
Write-Host "Local API with Firebase sign-in on this project:" -ForegroundColor Green
Write-Host "  powershell -ExecutionPolicy Bypass -File scripts/dev-mysql.ps1 -FirebaseProject $Project -SeedFirebaseAccounts -ServiceAccountKey $ServiceAccountKey" -ForegroundColor Green
