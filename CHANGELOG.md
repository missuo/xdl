# Changelog

## 2.5.0

- **Subscribe to everything you downloaded**: Subscriptions → Subscribe All
  Downloaded… (or `xdl sub add -downloaded [interval]`) subscribes to every
  account XDL has downloaded from, daily by default. Existing subscriptions,
  paused ones too, stay as they are, and authors whose posts only came from
  likes or bookmarks are left out.
- 一键订阅所有下载过的账号：订阅页新增「Subscribe All Downloaded…」（或 `xdl sub add -downloaded [间隔]`），默认每天检查一次。已有订阅（包括已暂停的）保持不变，仅因点赞或书签下载过的作者不会被订阅。

## 2.4.0

- **Redesigned desktop UI**: XDL now uses a dedicated obsidian dark and light
  theme matching its app icon, with a framed sidebar carrying the app mark,
  an active job mini-card, rounded tables, media filter chips on New Download,
  readable selected rows, search filtering in Logs, and cleaner Settings tabs.
- **Built-in update experience**: checking for updates and installing new
  versions now live inside XDL instead of a separate popup window. When a new
  signed release is found, a card appears in the sidebar and Settings, the
  menu bar item updates, and the in-app update sheet displays formatted
  release notes, live download speed with background downloading, Ed25519
  verification progress, and active-job-aware restart prompts.
- 桌面端界面全面优化：采用与 XDL 图标风格一致的深/浅双色主题，侧边栏新增品牌图标、当前任务小卡与更清晰的状态区；重构下载页筛选胶囊、圆角表格、日志实时搜索与设置页分段布局，并修复表格选中行对比度与裁剪问题。
- 全新应用内更新体验：检查更新与安装新版本不再弹出独立的通用小窗，改为统一的应用内弹窗与侧边栏提示卡片。检测到签名新版本后会在侧边栏、设置页及菜单栏同步提醒，支持富文本更新日志、实时下载速度与后台继续下载、Ed25519 签名校验状态展示，以及下载任务进行时的安全重启提示。

## 2.3.3

- **Renamed accounts are followed**: XDL now keeps an account's numeric ID,
  which stays when its handle changes. When a subscription's handle leads
  nowhere, or a fetch finds an account the library has under another
  handle, XDL moves everything to the new one: the saved timelines (merged,
  so deleted posts stay), the subscriptions, the download history and the
  files XDL downloaded. No file is overwritten.
- 账号改名后自动跟随：XDL 会记录账号的数字 ID，旧用户名失效或发现同一账号换了用户名时，自动把媒体库（合并，已删除的推文也保留）、订阅、下载历史和已下载的文件迁到新用户名下，不会覆盖任何文件。

## 2.3.2

- **A suspended account is reported once**: a subscription whose account
  is suspended, deactivated or gone no longer fails every hour with a
  notification each time. XDL notifies the first time, then checks quietly
  — at most daily, and weekly once it has been gone for a week — and
  downloads again as soon as the account is back. The Subscriptions page
  and `xdl sub list` show since when it has been unavailable.
- 订阅的账号被封、停用或不存在时，不再每小时报错并弹通知：只在第一次提醒，之后安静地检查（最多每天一次，消失超过一周后每周一次），账号恢复后自动继续下载。订阅页和 `xdl sub list` 会显示从哪天开始不可用。

## 2.3.1

- **A menu bar icon in XDL's colors**: the logo's X, a falling bar and a
  lightning bolt, in place of the download arrow. While a job runs, the
  ring spins or fills with its progress around the bolt; a check shows
  when it is done.
- 菜单栏图标换成 XDL 的 logo：斜杠加闪电组成的 X，替代原来的下载箭头。有任务时，闪电外的圆环转圈或显示下载进度，完成后显示 ✓。

## 2.3.0

- **All of XDL is its own code now**: the downloads, the library and the
  FFmpeg / ExifTool integration are rewritten, and nothing of
  Twitter-X-Media-Batch-Downloader is left. File names and folders stay as
  they were, so downloads made before are still found and skipped.
- **No downloaded programs**: the FFmpeg that older versions installed came
  from builds afkarxyz uploaded; XDL deletes it. FFmpeg and ExifTool now
  come from your package manager (`brew install ffmpeg exiftool`, `winget
  install Gyan.FFmpeg OliverBetz.ExifTool`, `apt install ffmpeg
  libimage-exiftool-perl`); Settings → Dependencies shows the command.
- **One data folder**: the library moves from `~/.twitterxmediabatchdownloader`
  to XDL's folder (`~/Library/Application Support/XDL` on macOS), and the
  auth token to the keychain entry "XDL", by themselves.
- XDL 的全部代码现在都是自己写的：下载、资料库、FFmpeg / ExifTool 集成都已重写，不再包含 Twitter-X-Media-Batch-Downloader 的任何代码。文件名和目录结构保持不变，以前下载过的文件照样能识别、跳过。
- 不再下载任何程序：旧版本安装的 FFmpeg 来自 afkarxyz 上传的构建，XDL 会把它删掉。FFmpeg 和 ExifTool 改用系统包管理器安装，「设置 → 依赖」里会显示安装命令。
- 数据统一放到 XDL 自己的目录：资料库从 `~/.twitterxmediabatchdownloader` 自动搬到 XDL 的目录（macOS 上是 `~/Library/Application Support/XDL`），auth token 也自动迁移到钥匙串里名为「XDL」的条目。

## 2.2.0

- **Automatic updates**: XDL checks for a new version in the background
  and offers to install it, with its release notes, as Sparkle does on the
  Mac (macOS, Windows, and Linux installs from `install.sh`). Settings →
  General has "Check for Updates…" and the automatic checks; the menu bar
  icon has "Check for Updates…" too. Updates are signed: XDL installs only
  what its release key signed.
- 自动更新：XDL 会在后台检查新版本，并像 Mac 上的 Sparkle 一样显示更新说明、提示安装（macOS、Windows，以及用 `install.sh` 安装的 Linux）。设置 → 通用里可以手动检查、开关自动检查，菜单栏图标里也有「检查更新…」。更新包有签名，XDL 只安装用发布密钥签过名的版本。

## 2.1.0

- **Profile page**: open an account from the Library to see its profile and
  its media as a grid of thumbnails, filter by type, and look through it in
  a viewer that plays videos; download one item, a selection or all of it.
- 个人主页：在资料库里打开账号，查看资料和媒体缩略图网格，按类型筛选，在查看器里浏览（视频可直接播放），单张、多选或全部下载。

## 2.0.1

- **Security fix**: XDL no longer downloads or runs xtractor, which uploaded
  users' auth tokens to its author. XDL reads X with its own open-source
  code, and deletes the xtractor older versions left. Revoke any token used
  with 2.0.0.
- 安全修复：XDL 不再下载或运行 xtractor（它会把用户的 auth token 上传给作者），改用自己的开源代码读取 X，并删除旧版本留下的 xtractor。用过 2.0.0 的 token 请作废。
