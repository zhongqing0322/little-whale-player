param([switch]$PathOnly)
$ErrorActionPreference = 'Stop'
try {
    $target = [IO.Path]::GetFullPath($env:WHALE_INSTALL_DIR).TrimEnd('\')
    $root = [IO.Path]::GetPathRoot($target)
    if ($target -eq $root.TrimEnd('\') -or -not [IO.Directory]::Exists($root)) {
        throw '请选择可用磁盘中的 Whale 专用程序文件夹。'
    }
    $data = Join-Path ([Environment]::GetFolderPath('ApplicationData')) 'DeepSeek\小鲸鱼播放器'
    foreach ($protected in @($data, $env:WINDIR)) {
        $protected = [IO.Path]::GetFullPath($protected).TrimEnd('\')
        if ($target.Equals($protected, [StringComparison]::OrdinalIgnoreCase) -or
            $target.StartsWith($protected+'\', [StringComparison]::OrdinalIgnoreCase) -or
            $protected.StartsWith($target+'\', [StringComparison]::OrdinalIgnoreCase)) {
            throw '程序不能安装到系统目录、播放器资料目录或它们的上级目录。'
        }
    }
    # Reject directory aliases: the chosen textual path must identify the actual target.
    $ancestor = $target
    while ($ancestor) {
        if (Test-Path -LiteralPath $ancestor) {
            $item = Get-Item -LiteralPath $ancestor -Force
            if (-not $item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
                throw '请选择真实文件夹，不能使用文件、目录联接或符号链接。'
            }
        }
        $ancestor = Split-Path -Parent $ancestor
    }
    foreach ($marker in @('active-profile.txt', '曲库', 'Profile', 'Native')) {
        if (Test-Path -LiteralPath (Join-Path $target $marker)) {
            throw '所选位置含有播放器资料，请选择独立的 Whale 程序文件夹。'
        }
    }
    if ($PathOnly) { exit 0 }
    $dirs = @($target)
    if ($env:WHALE_OLD_INSTALL_DIR) {
        $dirs += [IO.Path]::GetFullPath($env:WHALE_OLD_INSTALL_DIR).TrimEnd('\')
    }
    foreach ($process in @(Get-CimInstance Win32_Process -Filter "Name = 'Whale.exe'")) {
        if (-not $process.ExecutablePath) { throw '无法确认正在运行的 Whale 位置，请先退出 Whale。' }
        $directory = Split-Path -Parent $process.ExecutablePath
        if (@($dirs | Where-Object { $_.Equals($directory, [StringComparison]::OrdinalIgnoreCase) }).Count) {
            Write-Output 'Whale 仍在运行。请先从托盘菜单退出，让听歌统计保存完成，再点击“重试”。'
            exit 2
        }
    }
    exit 0
} catch {
    Write-Output $_.Exception.Message
    exit 1
}
