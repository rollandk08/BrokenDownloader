param([switch]$SkipTests,[switch]$UseInstalledDependencies)
$ErrorActionPreference='Stop'
$projectRoot=Split-Path -Parent $PSScriptRoot
$localGo=Join-Path (Split-Path -Parent $projectRoot) 'tools\go\bin'
if(Test-Path -LiteralPath (Join-Path $localGo 'go.exe')){$env:PATH=$localGo+';'+$env:PATH}
function Run([string]$command,[string[]]$arguments){& $command @arguments;if($LASTEXITCODE -ne 0){throw "$command failed ($LASTEXITCODE)"}}
Push-Location $projectRoot
try {
 $env:GOOS='windows'
 $env:GOARCH='amd64'
 Run 'go' @('mod','download')
 Push-Location frontend
 try {if(-not $UseInstalledDependencies){Run 'npm.cmd' @('ci')};Run 'npm.cmd' @('run','build')} finally {Pop-Location}
 $assets=Join-Path $projectRoot 'cmd\desktop\assets'
 New-Item -ItemType Directory -Force -Path $assets | Out-Null
 $frontendBundles=Get-ChildItem -LiteralPath 'frontend\dist\assets' -File | Select-Object -ExpandProperty Name
 $embeddedBundles=Join-Path $assets 'assets'
 if(Test-Path -LiteralPath $embeddedBundles){
  Get-ChildItem -LiteralPath $embeddedBundles -File | Where-Object { $_.Name -match '^index-[A-Za-z0-9_-]+\.(js|css)$' -and $_.Name -notin $frontendBundles } | ForEach-Object {Remove-Item -LiteralPath $_.FullName}
 }
 Copy-Item -Path 'frontend\dist\*' -Destination $assets -Recurse -Force
 Run 'go' @('run','github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.7.0','-64','-o','cmd/desktop/resource_windows_amd64.syso','installer/versioninfo.json')
 $release=Join-Path $projectRoot 'dist\BrokenDownloader'
 New-Item -ItemType Directory -Force -Path $release | Out-Null
 Run 'go' @('build','-trimpath','-ldflags=-s -w -H=windowsgui','-o',"$release\BrokenDownloader.exe",'./cmd/desktop')
 Run 'go' @('build','-trimpath','-ldflags=-s -w','-o',"$release\BrokenDownloader.Engine.exe",'./cmd/engine')
 Run 'go' @('build','-trimpath','-ldflags=-s -w','-o',"$release\BrokenDownloader.NativeHost.exe",'./cmd/nativehost')
 Run 'go' @('build','-trimpath','-ldflags=-s -w','-o',"$release\BrokenDownloader.SetupHelper.exe",'./cmd/setuphelper')
 if(-not $SkipTests){
  $previousEngineTestBinary=$env:FLUX_ENGINE_TEST_BINARY
  try {$env:FLUX_ENGINE_TEST_BINARY="$release\BrokenDownloader.Engine.exe";Run 'go' @('test','-count=1','./...');Run 'go' @('vet','./...')}
  finally {$env:FLUX_ENGINE_TEST_BINARY=$previousEngineTestBinary}
 }
 Push-Location extensions
 try {if(-not $UseInstalledDependencies){Run 'npm.cmd' @('ci')};Run 'npm.cmd' @('run','check');Run 'npm.cmd' @('run','build');Run 'npm.cmd' @('run','build:firefox')} finally {Pop-Location}
 $extensionDir=Join-Path $release 'extensions'
 New-Item -ItemType Directory -Force -Path $extensionDir | Out-Null
 Copy-Item -Path 'extensions\.output\chrome-mv3','extensions\.output\firefox-mv3' -Destination $extensionDir -Recurse -Force
 Copy-Item -LiteralPath 'README.md','LICENSE' -Destination $release -Force
 Copy-Item -LiteralPath 'extensions\README.md' -Destination (Join-Path $extensionDir 'README.md') -Force
 $docsDir=Join-Path $release 'docs'
 New-Item -ItemType Directory -Force -Path $docsDir | Out-Null
 Copy-Item -Path 'docs\*' -Destination $docsDir -Force
 $manifest=Get-ChildItem -LiteralPath $release -File -Recurse | Where-Object Name -NE 'SHA256.json' | ForEach-Object {[ordered]@{file=$_.FullName.Substring($release.Length+1);sha256=(Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash}}
 $manifest|ConvertTo-Json -Depth 4|Set-Content -LiteralPath (Join-Path $release 'SHA256.json') -Encoding utf8
 Compress-Archive -Path "$release\*" -DestinationPath (Join-Path $projectRoot 'dist\BrokenDownloader-Windows-x64.zip') -Force
 Write-Host "Built: $release\BrokenDownloader.exe"
}finally{Pop-Location}
