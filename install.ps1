# gitc installer (Windows)
# Usage: irm https://ssk-wh.github.io/gitc/install.ps1 | iex
$ErrorActionPreference = 'Stop'
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
} catch {
}

$Repo = if ($env:GITC_REPO) { $env:GITC_REPO } else { 'ssk-wh/gitc' }
$BinDir = if ($env:GITC_INSTALL_DIR) { $env:GITC_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'gitc\bin' }
$Version = if ($env:GITC_VERSION) { $env:GITC_VERSION } else { $null }
# Default to direct GitHub only; mirror is used only when GITC_MIRROR is explicitly set.
$Mirror = if ($env:GITC_MIRROR) { $env:GITC_MIRROR } else { $null }

function Download-Url([string]$url, [string]$dest) {
    try {
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $dest
    } catch {
        if (-not $Mirror) {
            throw
        }
        Write-Host 'Direct download failed, trying mirror...'
        Invoke-WebRequest -UseBasicParsing -Uri ($Mirror + $url) -OutFile $dest
    }
}

# Follow the 302 from releases/latest to get the tag (API may be rate limited).
function Get-LatestTag {
    $url = "https://github.com/$Repo/releases/latest"
    try {
        $final = & curl.exe -fsSL -o NUL -w "%{url_effective}" $url 2>$null
        if ($LASTEXITCODE -eq 0 -and $final -match '/tag/([^/?#]+)') {
            return $Matches[1]
        }
    } catch {
    }
    $loc = $null
    try {
        $req = [Net.HttpWebRequest]::Create($url)
        $req.Method = 'HEAD'
        $req.AllowAutoRedirect = $false
        $req.UserAgent = 'gitc-installer'
        $resp = $req.GetResponse()
        $loc = $resp.Headers['Location']
        $resp.Close()
    } catch [Net.WebException] {
        if ($_.Exception.Response) {
            $loc = $_.Exception.Response.Headers['Location']
        }
    } catch {
    }
    if ($loc -match '/tag/([^/?#]+)') {
        return $Matches[1]
    }
    try {
        $rel = Invoke-RestMethod -Headers @{ 'User-Agent' = 'gitc-installer' } -Uri "https://api.github.com/repos/$Repo/releases/latest"
        if ($rel.tag_name) { return $rel.tag_name }
    } catch {
    }
    return $null
}

$Arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "Unsupported architecture: $env:PROCESSOR_ARCHITECTURE" }
}

function Install-WithSetup([string]$setup) {
    # 安装器内置 gitc 二进制，负责复制与写入用户 PATH。
    if ($env:GITC_INSTALL_DIR) {
        & $setup --dir $BinDir --silent
    } else {
        & $setup --silent
    }
    if ($LASTEXITCODE -ne 0) { throw "installer exited with $LASTEXITCODE" }
    $env:Path = "$BinDir;$env:Path"
    & (Join-Path $BinDir 'gitc.exe') --version
}

$tmp = Join-Path $env:TEMP ('gitc-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
try {
    $tag = $Version
    if (-not $tag) {
        Write-Host 'Querying latest release...'
        $tag = Get-LatestTag
    }
    if (-not $tag) {
        throw 'Cannot resolve the latest release tag; set GITC_VERSION and retry.'
    }

    $name = "gitc-$tag-windows-$Arch.exe"
    $base = "https://github.com/$Repo/releases/download/$tag"
    $file = Join-Path $tmp 'gitc.exe'
    Write-Host "Downloading $name ($tag)..."
    try {
        Download-Url "$base/$name" $file
    } catch {
        throw "Direct release download failed: $($_.Exception.Message). Set GITC_VERSION to pin a version; if a mirror is truly needed, explicitly set GITC_MIRROR and retry (third-party mirrors are untrusted and may alter downloads; verify their safety and use at your own risk)."
    }

    $sumFile = Join-Path $tmp 'SHA256SUMS'
    try {
        Download-Url "$base/SHA256SUMS" $sumFile
    } catch {
        throw "Failed to download SHA256SUMS: $($_.Exception.Message). The release may still be publishing; retry later or set GITC_VERSION to a published release."
    }
    $line = Get-Content $sumFile | Where-Object { $_ -match [regex]::Escape($name) } | Select-Object -First 1
    if (-not $line) { throw "SHA256SUMS is missing $name" }
    $expected = ($line -split '\s+')[0].ToLower()
    $actual = (Get-FileHash -Algorithm SHA256 $file).Hash.ToLower()
    if ($actual -ne $expected) { throw 'SHA256 mismatch' }
    Write-Host 'SHA256 verified'

    Install-WithSetup $file
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
