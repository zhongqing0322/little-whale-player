# Little Whale Player

Little Whale Player（小鲸鱼播放器）是一款基于 Cloudy 二次开发的原生桌面音乐播放器，使用 Go 和 MyGo 构建。当前版本把本地音乐、网易云音乐和 QQ 音乐整合到同一个客户端。

## 功能

- 本地曲库支持添加文件夹并扫描子目录，也支持批量导入单曲。导入时逐首匹配同目录下的同名 LRC，歌曲菜单保留手动选择歌词的入口。
- 网易云音乐和 QQ 音乐支持账号登录、搜索、歌单浏览和播放。服务端的可用性及曲目播放权限以相应平台为准。
- 听歌统计按音乐来源筛选，本地资料支持备份、恢复和迁移。
- 后续开发重点是完善 QQ 音乐的推荐、搜索和歌单体验。

## 在 Windows 构建

安装 Go 1.27.3 或符合 `go.mod` 要求的更新版本，在仓库根目录运行：

```powershell
go tool mygo build
```

生成的程序和安装包位于 `build/windows-amd64/`。预编译版本见 [GitHub Releases](https://github.com/zhongqing0322/little-whale-player/releases)。

## 来源与许可证

Little Whale Player 的首个公开源码版本是 2.0.15，于 2026-12-14 整理发布。相比上游 Cloudy，本项目修改了应用品牌、导航与设置，加入 QQ 音乐集成、本地曲库管理、分来源听歌统计以及资料备份和迁移，并在 2.0.15 接入本地文件夹扫描及同名 LRC 导入。

感谢 [nya-owo 和 Cloudy 贡献者](https://github.com/nya-owo/cloudy/graphs/contributors)、[egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 和 [MyGo](https://github.com/egoist/mygo)。本项目按 [GNU AGPL-3.0](LICENSE) 发布。QQ 音乐实现沿用的第三方许可见 [第三方许可声明](THIRD_PARTY_NOTICES-lilt.md)及 [QRC 解码器许可](internal/qqmusic/qrc_des.LICENSE)，随程序分发的字体许可见 [OFL](resources/fonts/OFL.txt)。

本项目由社区独立维护。通过客户端使用音乐服务时，适用相应平台的服务条款，音乐内容的权利归各权利人所有。 [腾讯音乐娱乐服务协议](https://www.tencentmusic.com/zh-cn/protocol.html)
