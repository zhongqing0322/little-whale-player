# Whale

Whale（原 Little Whale Player / 小鲸鱼播放器）是一款基于 Cloudy 二次开发的原生桌面音乐播放器，使用 Go 和 MyGo 构建。将本地音乐、网易云音乐、QQ 音乐和 bilibili 音频整合到同一个客户端。

## Whale 4.0

- 新增封面墙模式。经典列表和封面墙共用曲库与播放队列，切换时保留播放状态。支持拖动浏览、缩放、聚焦海报和定位当前歌曲。
- 重做播放页。控制中心整合封面、控制、队列和歌词，提供九种歌词样式、六类背景、影厅场景和封面取色。
- 本地、网易云音乐、QQ 音乐和 bilibili 的浏览入口重新编排。三个在线平台独立搜索，bilibili 视频显示 UP 主、播放量和时长，向下滚动继续加载。

选歌与播放页的交互设计参考了 [Folia](https://github.com/chthollyphile/folia-major)。原生渲染使用仓库内的 [MyGo 分支](third_party/mygo-whale-residency/README-WHALE-RESIDENCY.md)。

## 功能

- 本地曲库支持添加文件夹并扫描子目录，也支持批量导入单曲。导入时逐首匹配同目录下的同名 LRC，歌曲菜单保留手动选择歌词的入口。
- 网易云音乐和 QQ 音乐支持账号登录、搜索、歌单浏览和播放。服务端的可用性及曲目播放权限以相应平台为准。
- 听歌统计按音乐来源筛选，本地资料支持备份、恢复和迁移。
- bilibili 支持扫码登录、视频搜索、BV 号查找与音频播放，收藏夹使用与 QQ、网易云相同的左侧可折叠分组和歌单详情页，听歌统计支持 bilibili 来源筛选。
- 3.1 支持新建 bilibili 收藏夹，以及将单条或批量稿件添加到收藏夹并同步云端。客户端不提供删除 bilibili 收藏夹或取消收藏的操作。封面和账号头像会自动读取。
- 3.1 新增 GitHub 正式版更新检查：后台提醒和手动检查，可关闭自动检查，由用户决定下载和安装。
- 在「设置 → 侧栏 → 歌单与收藏夹 → 歌单与收藏夹管理」统一管理网易云、QQ、bilibili 和本地歌单的侧栏显示，支持搜索、隐藏与恢复。隐藏设置按账号保存，不删除歌单或收藏内容，现有的新建和添加入口保留。
- 顶部搜索与窗口工具栏保持固定，歌曲列表独立滚动，边缘使用柔和过渡。本地音乐可从曲库移除，保留磁盘原文件；自建歌单内仅移出该歌单。

4.0 的完整更新内容见 [更新记录](CHANGELOG.md)。

## Windows 下载与升级

[下载 Whale 4.0 安装包](https://github.com/zhongqing0322/little-whale-player/releases/download/v4.0/Whale-4.0-Windows-x64-Setup.exe) · [程序 ZIP](https://github.com/zhongqing0322/little-whale-player/releases/download/v4.0/Whale-4.0-Windows-x64.zip) · [发布说明与校验文件](https://github.com/zhongqing0322/little-whale-player/releases/tag/v4.0)

覆盖安装会沿用 Windows 登记的原安装位置，仅更新程序与资源，保留歌曲、歌单、账号和听歌统计。安装前请从托盘菜单退出 Whale，等待当前统计保存；安装器不会强制结束播放器。首次安装默认使用当前用户的 `%LOCALAPPDATA%\Programs\Whale`，可在安装页选择目录。桌面、开始菜单和安装目录快捷方式均带 `--show` 参数。

## 在 Windows 构建

安装 Go 1.27.3 或符合 `go.mod` 要求的更新版本，在仓库根目录运行：

```powershell
go tool mygo build
```

生成的程序和安装包位于 `build/windows-amd64/`。本项目发布包使用 [Windows 打包脚本](scripts/package-windows.py) 整理现有构建，保留已登记的安装位置并生成带 `--show` 的快捷方式；默认 MyGo 安装器不包含这些修改。脚本参数见 `python scripts/package-windows.py --help`，需要 Python、Pillow、NSIS 和 7-Zip。预编译版本见 [GitHub Releases](https://github.com/zhongqing0322/little-whale-player/releases)。

## 来源与许可证

Little Whale Player 的首个公开源码版本是 2.0.15，于 2026-12-14 整理发布。相比上游 Cloudy，本项目修改了应用品牌、导航与设置，加入 QQ 音乐集成、本地曲库管理、分来源听歌统计以及资料备份和迁移，并在 2.0.15 接入本地文件夹扫描及同名 LRC 导入。

感谢 [nya-owo 和 Cloudy 贡献者](https://github.com/nya-owo/cloudy/graphs/contributors)、[egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 和 [MyGo](https://github.com/egoist/mygo)。本项目按 [GNU AGPL-3.0](LICENSE) 发布。QQ 音乐实现沿用的第三方许可见 [第三方许可声明](THIRD_PARTY_NOTICES-lilt.md)及 [QRC 解码器许可](internal/qqmusic/qrc_des.LICENSE)，随程序分发的字体许可见 [OFL](resources/fonts/OFL.txt)。

本项目由社区独立维护。通过客户端使用音乐服务时，适用相应平台的服务条款，音乐内容的权利归各权利人所有。 [腾讯音乐娱乐服务协议](https://www.tencentmusic.com/zh-cn/protocol.html)
