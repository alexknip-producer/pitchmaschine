$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$root = if (Test-Path 'engine\px_dsp.c') { $PSScriptRoot } else { (Resolve-Path '..\..').Path }
$cache = Join-Path $env:LOCALAPPDATA 'Pitchmaschine\tools'
New-Item -ItemType Directory -Force $cache | Out-Null
function Unpack($url, $hash, $destination) {
    $zip = Join-Path $cache ("download-" + [guid]::NewGuid() + ".zip")
    try {
        Invoke-WebRequest -UseBasicParsing $url -OutFile $zip
        if ((Get-FileHash $zip).Hash -ne $hash) { throw "Download checksum mismatch" }
        Expand-Archive $zip $destination -Force
    } finally { Remove-Item $zip -ErrorAction SilentlyContinue }
}
$zig = Join-Path $cache 'zig-windows-x86_64-0.13.0\zig.exe'
if (!(Test-Path $zig)) {
    Write-Host 'Preparing the compiler (once, 79 MB)...'
    Unpack 'https://ziglang.org/download/0.13.0/zig-windows-x86_64-0.13.0.zip' 'd859994725ef9402381e557c60bb57497215682e355204d754ee3df75ee3c158' $cache
}
if (!(Test-Path 'portaudio-asio.dll')) {
    Unpack 'https://files.pythonhosted.org/packages/e1/3e/61d88e6b0a7383127cdc779195cb9d83ebcf11d39bc961de5777e457075e/sounddevice-0.5.2-py3-none-win_amd64.whl' 'e18944b767d2dac3771a7771bdd7ff7d3acd7d334e72c4bedab17d1aed5dbc22' "$cache\audio"
    Copy-Item "$cache\audio\_sounddevice_data\portaudio-binaries\libportaudio64bit-asio.dll" 'portaudio-asio.dll'
}
$audio = $null
function Stop-Audio {
    if ($audio -and !$audio.HasExited) {
        try {
            $event = [Threading.EventWaitHandle]::OpenExisting("PitchmaschineStop-" + $audio.Id)
            try { [void]$event.Set() } finally { $event.Dispose() }
        } catch [Threading.WaitHandleCannotBeOpenedException] {
            Write-Host 'Finish device setup or close the player to use the new build.'
        }
        $audio.WaitForExit()
    }
}
function Stamp {
    $files = @(Get-ChildItem "$root\engine\*" -Include *.c,*.h) + @(Get-Item live.c,module.c,portaudio.h,portaudio.def)
    ($files | Sort-Object FullName | ForEach-Object { $_.Name + ':' + $_.LastWriteTimeUtc.Ticks + ':' + $_.Length }) -join ';'
}
$previous = ''
try {
    while ($true) {
        $stamp = Stamp
        if ($stamp -ne $previous) {
            $previous = $stamp
            & $zig dlltool -m i386:x86-64 -d portaudio.def -l "$cache\portaudio.a"
            if ($LASTEXITCODE) { throw 'Could not build the audio import library' }
            & $zig cc -target x86_64-windows-gnu -O2 -s "-I$root\engine" live.c "$root\engine\px_dsp.c" "$cache\portaudio.a" -o PM-next.exe
            if (!$LASTEXITCODE) {
                Stop-Audio
                Move-Item PM-next.exe PM-dev.exe -Force
                $audio = Start-Process -FilePath "$PSScriptRoot\PM-dev.exe" -PassThru
                Write-Host 'Playing. Edit and save engine sources to rebuild.'
            } else { Write-Host 'Build failed. Fix the code and save again.' }
        }
        Start-Sleep -Milliseconds 400
    }
} finally { Stop-Audio }
