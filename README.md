# AirPlayer

用 Go 和 [MyGo](https://mygo.run/zh) 原生 UI 写的本地音乐播放器，支持 macOS 和 Windows。一个 392 宽的毛玻璃小窗装下播放条、播放列表、歌词和设置，切到迷你模式后可以一边看歌词一边做别的事。

## 界面预览

![AirPlayer 实际界面：常规播放条、播放列表、歌词、透明度与模糊设置、迷你悬停控件和迷你歌词](docs/preview.png)

从上到下依次是常规播放条、播放列表、歌词、透明度与模糊设置、迷你模式悬停控件和迷你模式滚动歌词。截取自实际运行的应用。

## 功能

- **窗口**：392 宽的透明无边框毛玻璃窗口（HUD 材质、圆角 13）。拖动到屏幕四角 32 点内会自动吸附（拖到物理屏幕边缘也算），贴底吸附后展开内容时向屏幕内侧生长。
- **常规播放条**：封面、标题、状态行（`播放中 · 839/1212` 等）、上一首／播放／下一首、`+` 添加、置顶、进度条、播放模式、迷你模式、设置、音量、收起到菜单栏、退出、三个面板入口（播放列表／歌词／均衡器）。
- **播放列表**：31 点行高，两位数序号（当前曲目显示 ●），当前曲目高亮，单击选中，双击播放，切歌时滚动到当前曲目。
- **添加音频**：把文件或文件夹拖进窗口，或点 `+`（macOS 一个面板同时可选文件和文件夹，Windows 弹菜单分别选文件／文件夹）。
- **歌词**：优先读内嵌歌词，缺失时读同名 `.lrc`／`.txt`（支持 UTF-16 BOM）。带时间戳的歌词按播放进度高亮当前行并居中滚动；无时间戳就显示纯文本。
- **均衡器**：目前只显示「当前播放器不支持均衡器。」。
- **透明度与模糊**：齿轮图标打开设置面板，两个滑杆实时调整玻璃底色不透明度与原生 HUD 模糊强度，松手即保存。
- **迷你模式**：高 56；鼠标移入时显示控件，移出后控件滑出并显示滚动歌词（有歌词时），进度以浅蓝底色铺在左侧。
- **播放**：顺序、列表循环、单曲循环、随机（默认随机）；支持 MP3、FLAC、WAV、AIFF、OGG、M4A。封面和歌词优先内嵌，缺失时找同目录同名文件。
- **保存进度**：退出后保留队列、当前曲目与进度，下次打开恢复到原处并保持暂停；玻璃设置单独保存。数据都在用户目录的 `Library/Application Support/airplayer/` 下（`session.json`、`glass.json`）。
- **系统集成**：菜单栏图标（显示 AirPlayer／退出 AirPlayer）、控制中心「正在播放」和媒体键（macOS）、无 Dock 图标。

## 构建与运行

需要 Go 1.27+。首次构建会按 `go.mod` 下载 MyGo 与解码器依赖。

```sh
go test ./...                          # 全部测试（UI 交互、播放、导入、会话、歌词、均衡器内核）
go tool mygo dev                       # 开发模式，编辑 .go 后自动重启
go tool mygo build                     # macOS：build/darwin-arm64/AirPlayer.app（附 DMG）
go tool mygo build -platform windows/amd64   # Windows：AirPlayer.exe（装有 NSIS 时附安装程序）
```

默认窗口位置在屏幕中央，启动时会读取已有的 `session.json` 恢复上次队列并保持暂停。

## 平台

- **macOS**：Apple Silicon，macOS 14 或更新版本；发布页提供 ZIP（附 SHA-256）和 DMG。
- **Windows**：Windows 10/11 x64；发布页提供 `AirPlayer-版本号-Windows-x64.zip`（解压运行 `AirPlayer.exe`）、安装程序（构建机有 NSIS 时会生成 `airplayer-setup-版本号-amd64.exe`）和校验文件。

## 自动构建与发布

推送到 `main`、提交 PR 或手动运行 Actions 都会运行 `go vet`、`go test ./...`，并分别在 macOS（`go tool mygo build` → 应用、ZIP+SHA-256、DMG）和 Windows（`go tool mygo build -platform windows/amd64` → ZIP+SHA-256、安装程序）上打包，从该次运行的 Artifacts 下载（保留 7 天）。

只有本仓库的 `main` 推送会发布：工作流读取 `mygo.json` 的 `version`，首次遇到未发布的版本时，为触发构建的提交创建 `v版本号` 标签并把 macOS 与 Windows 产物上传到 Release；已有 Release（含草稿）不会覆盖。发布下一版时请更新 `mygo.json` 里的版本号。

## 代码结构

| 文件 | 内容 |
| --- | --- |
| `main.go` | 启动、窗口、托盘、导入、拖动、高度应用 |
| `state.go` | 播放状态机（队列、模式、切歌、进度） |
| `view.go` / `view_body.go` / `icons.go` / `lyricview.go` | MyGo 原生 UI：播放条、迷你模式、三个面板、歌词排版；图标来自 Lucide（ISC） |
| `geometry.go` | 四角吸附与底部贴边判断 |
| `session.go` | 会话保存与恢复 |
| `media.go` | 媒体键与「正在播放」 |
| `import.go` | 文件／文件夹扫描与排序 |
| `playback.go` / `eq_stream.go` / `eq.go` | MyGo 音频流播放与（旁路的）均衡器内核 |
| `metadata.go` / `metadata_id3.go` / `lyrics.go` | 内嵌封面／歌词读取与 LRC 解析 |
| `glass.go` | 透明度与模糊设置的读写 |
| `hover_darwin.go` | macOS 后台悬停监听、深色 HUD 外观与模糊强度 |

[![Powered by Alma](https://alma.now/badge.svg)](https://alma.now)
