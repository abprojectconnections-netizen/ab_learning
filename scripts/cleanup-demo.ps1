<#
  Removes the demo data that deploy-test.ps1 -Seed put into a Firebase
  project: the *@demo.test Auth users and exactly the Firestore documents the
  demo seed writes (computed by the seed itself). Nothing else is touched.

    # 1. see what would be deleted (DRY RUN, default)
    powershell -ExecutionPolicy Bypass -File scripts/cleanup-demo.ps1 -Project absmart-350e5 -ServiceAccountKey C:\keys\absmart-sa.json
    # 2. really delete (asks you to type the project id)
    powershell -ExecutionPolicy Bypass -File scripts/cleanup-demo.ps1 -Project absmart-350e5 -ServiceAccountKey C:\keys\absmart-sa.json -Delete

  Deleting cannot be undone. The *@ablearning.co accounts created by
  dev-mysql.ps1 -SeedFirebaseAccounts are not part of this demo seed and stay.
#>
param(
  [Parameter(Mandatory = $true)][string]$Project,
  [Parameter(Mandatory = $true)][string]$ServiceAccountKey,
  [switch]$Delete
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
if (-not (Test-Path $ServiceAccountKey)) { throw "Service account key not found: $ServiceAccountKey" }
if (-not (Get-Command node -ErrorAction SilentlyContinue)) { throw "'node' was not found. Install Node 22." }

if ($Delete) {
  Write-Host "This PERMANENTLY deletes the demo accounts (*@demo.test) and the demo documents in '$Project'." -ForegroundColor Yellow
  if ((Read-Host 'Type the project id to delete') -ne $Project) { throw 'Cancelled.' }
}

Push-Location (Join-Path $root 'functions')
try {
  if (-not (Test-Path node_modules)) { npm ci; if ($LASTEXITCODE -ne 0) { throw 'npm ci failed.' } }
  $env:GOOGLE_APPLICATION_CREDENTIALS = (Resolve-Path $ServiceAccountKey).Path
  $env:GCLOUD_PROJECT = $Project
  $env:DEMO_SEED_MODE = 'cleanup'
  $env:DEMO_CLEANUP_PROJECT = $Project
  if ($Delete) { $env:DEMO_CLEANUP_CONFIRM = "delete-demo-data-in-$Project" }
  node seed_dev_demo.js
  if ($LASTEXITCODE -ne 0) { throw 'Cleanup failed.' }
} finally {
  Remove-Item Env:GOOGLE_APPLICATION_CREDENTIALS, Env:DEMO_SEED_MODE, Env:DEMO_CLEANUP_PROJECT, Env:DEMO_CLEANUP_CONFIRM -ErrorAction SilentlyContinue
  Pop-Location
}
