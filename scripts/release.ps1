param([string]$Compiler,[switch]$UseInstalledDependencies,[switch]$PackageOnly,[switch]$SkipTests)
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    if (-not $Compiler) {
        $command=Get-Command ISCC.exe -ErrorAction SilentlyContinue
        if ($command) {$Compiler=$command.Source}
        else {$Compiler=Join-Path (Split-Path -Parent $root) 'tools\InnoSetup7\ISCC.exe'}
    }
    $Compiler=(Resolve-Path -LiteralPath $Compiler).Path
    if (-not $PackageOnly) { & "$PSScriptRoot\build.ps1" -UseInstalledDependencies:$UseInstalledDependencies -SkipTests:$SkipTests }
    $bootstrapper='installer\MicrosoftEdgeWebview2Setup.exe'
    if (-not (Test-Path -LiteralPath $bootstrapper)) {
        curl.exe --fail --silent --show-error --location 'https://go.microsoft.com/fwlink/p/?LinkId=2124703' -o $bootstrapper
        if ($LASTEXITCODE) {throw 'WebView2 bootstrapper acquisition failed'}
    }
    $signature=Get-AuthenticodeSignature -LiteralPath $bootstrapper
    if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.Subject -notmatch '^CN=Microsoft Corporation(?:,|$)') {throw 'Invalid Microsoft WebView2 Authenticode signature'}
    $webViewHash=(Get-FileHash -LiteralPath $bootstrapper -Algorithm SHA256).Hash
    $ids=Get-Content -LiteralPath 'extensions\packaged-ids.json' -Raw | ConvertFrom-Json
    $chrome=Get-Content -LiteralPath 'extensions\.output\chrome-mv3\manifest.json' -Raw | ConvertFrom-Json
    $firefox=Get-Content -LiteralPath 'extensions\.output\firefox-mv3\manifest.json' -Raw | ConvertFrom-Json
    $hash=[Security.Cryptography.SHA256]::HashData([Convert]::FromBase64String($chrome.key))
    $id=-join (([Convert]::ToHexString($hash).ToLowerInvariant().Substring(0,32)).ToCharArray() | ForEach-Object {[char](97+[Convert]::ToInt32([string]$_,16))})
    if ($id -ne $ids.chromium -or $firefox.browser_specific_settings.gecko.id -ne $ids.firefox) {throw 'Packaged extension IDs do not match installer'}
    $version=(Get-Content -LiteralPath 'frontend\package.json' -Raw | ConvertFrom-Json).version
    & $Compiler "/DAppVersion=$version" "/DWebViewSHA=$webViewHash" "/DChromiumID=$id" "/DFirefoxID=$($ids.firefox)" 'installer\BrokenDownloader.iss'
    if ($LASTEXITCODE) {throw "Inno Setup failed ($LASTEXITCODE)"}
    Compress-Archive -Path 'extensions\.output\chrome-mv3\*' -DestinationPath 'dist\extension-chrome.zip' -Force
    Compress-Archive -Path 'extensions\.output\firefox-mv3\*' -DestinationPath 'dist\extension-firefox.zip' -Force
    Copy-Item -LiteralPath 'docs\release-notes.md' -Destination 'dist\release-notes.md' -Force
    $outputs=@('BrokenDownloader-Setup-x64.exe','BrokenDownloader-Windows-x64.zip','BrokenDownloader/BrokenDownloader.exe','BrokenDownloader/BrokenDownloader.Engine.exe','BrokenDownloader/BrokenDownloader.NativeHost.exe','extension-chrome.zip','extension-firefox.zip','release-notes.md')
    $outputs | ForEach-Object { ((Get-FileHash -LiteralPath (Join-Path 'dist' $_)).Hash.ToLowerInvariant() + '  ' + $_) } | Set-Content -LiteralPath 'dist\checksums.sha256' -Encoding ascii
    Write-Host "WebView2 bootstrapper SHA256 $webViewHash"
} finally {Pop-Location}
