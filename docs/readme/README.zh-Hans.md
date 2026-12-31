<p align="center">
  <img src="../assets/rainy-readme-icon.png" width="112" height="112" alt="Rainy 图标">
</p>

<h1 align="center">Rainy</h1>

<p align="center">
  <strong>听音乐，整理曲库，都在浏览器里完成。</strong><br>
  给 NAS 用的自托管音乐服务器，兼容 Subsonic，自带曲库管理。
</p>

<p align="center">
  <a href="https://rainy.yexca.net"><strong>在线演示</strong></a> ·
  <a href="#快速开始"><strong>快速开始</strong></a> ·
  <a href="../user/index.md"><strong>用户指南</strong></a> ·
  <a href="../README.md"><strong>文档</strong></a>
</p>

<p align="center">
  <a href="https://github.com/yexca/rainy/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/yexca/rainy"></a>
  <a href="https://hub.docker.com/r/yexca/rainy"><img alt="Docker image" src="https://img.shields.io/badge/docker-yexca%2Frainy-2496ed?logo=docker&amp;logoColor=white"></a>
  <a href="../../LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/github/license/yexca/rainy"></a>
</p>

<p align="center">
  <a href="../../README.md">English</a> ·
  <a href="README.zh-Hans.md">简体中文</a> ·
  <a href="README.ja.md">日本語</a>
</p>

<p align="center">
  <a href="https://rainy.yexca.net"><img src="../assets/readme-home.webp" width="1000" alt="Rainy 首页：每日推荐和每周推荐、歌曲推荐、专辑封面、播放栏，以及在角落听歌的看板娘"></a>
</p>

Rainy 和 [Navidrome](https://www.navidrome.org/) 很像：把 NAS 上的音乐文件夹变成私人的流媒体服务。不同的是，Rainy 把曲库管理当作核心功能：改标签、换封面、加歌词、按规则重命名、上传、找出有问题的文件，都能直接在浏览器里完成，不必再用桌面标签编辑器。它以单个 Docker 镜像发布，支持 `linux/amd64` 和 `linux/arm64`。

> 完整文档目前只有英文版，本页的链接会指向英文文档。

## 在线演示

[**rainy.yexca.net**](https://rainy.yexca.net) 不需要账号，播放的是开放授权的音乐。所有页面（包括管理页面）都可以打开，你做的任何修改都不会被保存。

想用 Subsonic 客户端试试，可以这样登录：

| 服务器 | 用户名 | 密码 |
| --- | --- | --- |
| `https://rainy.yexca.net` | `demo` | 任意 |

## 截图

<table>
  <tr>
    <td width="50%" valign="top"><img src="../assets/readme-mobile.webp" alt="三个手机屏幕：专辑页、正在播放页和同步歌词"><br><strong>手机上的播放器</strong>：可安装，支持同步歌词</td>
    <td width="50%" valign="top"><img src="../assets/readme-tags.webp" alt="标签编辑器，旁边是同一张专辑中选中的八首歌曲"><br><strong>标签编辑器</strong>：单曲或整张专辑都能改</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="../assets/readme-doctor.webp" alt="曲库体检列出两首带有 GBK 乱码标签的歌曲，以及修复按钮"><br><strong>曲库体检</strong>：找出乱码标签和重复歌曲</td>
    <td width="50%" valign="top"><img src="../assets/readme-listening.webp" alt="收听报告：最近 30 天的统计和每日播放次数图表"><br><strong>收听报告</strong>：你的播放记录，留在你自己的服务器上</td>
  </tr>
</table>

## 主要功能

### 听

- **你有什么就能播什么：** MP3、FLAC、AAC、ALAC、Ogg Vorbis、Opus、WAV、AIFF、APE、WavPack、WMA、DSD 等，需要时实时转码。
- **可安装的播放器：** 同步歌词、可拖动排序的队列、锁屏控制、iOS 上的 AirPlay，四种风格的浅色和深色主题。
- **为你挑选的音乐：** 每日推荐、每周推荐和无限模式，全部在你的服务器上根据你自己的曲库计算。
- **录音节目：** 节目文件夹里的每一期按顺序播放，并从上次停下的位置继续。

### 管理

- **在浏览器里编辑：** 逐首或批量编辑标签，改封面、歌词，按规则重命名文件，并提供先预览再应用的工具。
- **改错了能补救：** 可还原的回收站，加上完整的修改历史。
- **为中日文曲库而做：** 读取时自动修复 GBK、Big5、Shift-JIS 造成的乱码标签，也可以一键以 UTF-8 写回。
- **添加音乐：** 支持上传；管理员开启后，还可以通过 yt-dlp 下载 YouTube、哔哩哔哩和 SoundCloud 链接，或使用兼容 lx music 的音源。

### 连接

- **你的 Subsonic 客户端：** 支持 Subsonic API 1.16.1 和 OpenSubsonic 扩展，Symfonium、Amperfy、play:Sub、Feishin、Tempo、DSub 等客户端都能直接使用。
- **你的收听记录：** 个人收听报告，附带月度和年度回顾，还可以选择同步（Scrobble）到 Last.fm 和 ListenBrainz。

### 共享

- **人人有账号：** 管理员、曲库管理员和听众三种角色，下载权限和可访问的曲库按用户单独授予。
- **数据各归各的：** 收藏、评分、歌单和播放队列按用户独立保存，并在设备之间同步。
- **三种语言：** 英文、简体中文和日文。

## 快速开始

需要一台装了 Docker 和 Compose 插件的 NAS 或 Linux 主机。

1. 在一个空目录里下载 [`docker-compose.yml`](../../docker-compose.yml)：

   ```sh
   curl -O https://raw.githubusercontent.com/yexca/rainy/main/docker-compose.yml
   ```

2. 在旁边新建 `.env` 文件，让 Rainy 找到你的音乐：

   ```dotenv
   RAINY_MUSIC_PATH=/path/to/music
   PUID=0
   PGID=0
   TZ=Asia/Shanghai
   ```

3. 启动 Rainy：

   ```sh
   docker compose up -d --pull always
   ```

4. 浏览器打开 `http://<主机地址>:7650`，创建管理员账号，然后在首页把 `/data` 添加为音乐库，Rainy 会立即扫描。

升级时重新执行第 3 步即可。不设置 `PUID` 和 `PGID` 时 Rainy 以 root 运行；群晖、威联通、Unraid、TrueNAS SCALE 和 OpenMediaVault 的取值与操作步骤见 [NAS 指南](../operations/docker.md#nas-guides)。

> [!IMPORTANT]
> Rainy 仍在积极开发中。升级前请备份数据目录（`./config`，包括 `secret.key`）；在 Rainy 里编辑音乐文件之前，请先备份音乐。7650 端口会监听主机的所有网络接口：在把它暴露到家庭网络之外前，请阅读[部署安全](../operations/security.md)。安装网页应用需要 [HTTPS](../operations/reverse-proxy.md)。

## 部署与使用细节

以下内容概括自英文文档，方便中文读者直接查阅；以英文文档为准。

<details>
<summary><strong>文件权限与 PUID / PGID</strong></summary>

容器默认以 root 运行（`PUID=0`、`PGID=0`）。设置非零 `PUID` 后，Rainy 会把数据目录（`/config`）的所有者改为指定用户，并以该用户运行。**音乐目录的所有权不会被修改**，它的权限由你的 NAS 决定；root 也无法写入以 `:ro` 挂载的卷，还可能受 NAS 共享文件夹 ACL 或 root squash 限制。

- 想使用非 root 用户，SSH 登录 NAS 执行 `id 你的用户名`，例如得到 `uid=1026 gid=100`，就填 `PUID=1026`、`PGID=100`，并在共享文件夹权限里给该用户读写权限（只播放的话，只读即可）。
- 只想播放、不想让 Rainy 改动文件时，可以把音乐目录以只读方式挂载（给 `/data` 卷加上 `:ro`，写法见 [Docker 指南](../operations/docker.md#permissions-puid-and-pgid)）。此时管理功能会提示文件是只读的，其余功能照常。
- `UMASK`（默认 `022`）设为 `002` 时，同组用户也能修改 Rainy 写入的文件。
- 启动日志会说明权限问题，例如 `/data` 对某个用户是只读的、编辑功能已被停用。

常见 NAS 的参考值：

| NAS | 常用 PUID:PGID | 说明 |
| --- | --- | --- |
| 群晖 DSM 7.2+ | `1026:100` | Container Manager →「项目」→ 新增 |
| 威联通 QNAP | 从 `500:100` 起 | Container Station → 应用程序 → 创建；不要用 admin |
| Unraid | `99:100` | 共享默认属于 `nobody:users` |
| TrueNAS SCALE 24.10+ | `568:568` | Apps → Install via YAML；给 `apps` 用户 Modify 权限 |
| OpenMediaVault 6/7 | `1000:100` | openmediavault-compose 插件 |

每种 NAS 的逐步说明（可直接粘贴的 compose、路径示例）见 [Docker 与 NAS 指南](../operations/docker.md#nas-guides)。

</details>

<details>
<summary><strong>挂载路径与数据目录</strong></summary>

容器有两个挂载点：

| 主机路径 | 容器路径 | 内容 | 权限 |
| --- | --- | --- | --- |
| `RAINY_DATA_PATH`（默认 `./config`） | `/config` | 数据库 `rainy.db`、密钥 `secret.key`、封面缓存、回收站、上传暂存、待确认的下载、yt-dlp 及加密保存的 Cookie | 可写；归 `PUID:PGID` 所有 |
| `RAINY_MUSIC_PATH`（默认 `./data`） | `/data` | 你的音乐 | 播放只需可读；使用管理功能（改标签、换封面、重命名、上传、删除）时必须可写 |

- [`.env.example`](../../.env.example) 列出了其余的 Compose 设置，全部变量见[配置](../operations/configuration.md)。修改 `.env` 后执行 `docker compose up -d` 才会生效；自动重启和 `docker compose restart` 不会重新读取 `.env`。
- 有些 NAS 界面只能粘贴 Compose 而没有 `.env`，这时请直接写字面值，示例见 [Docker 指南](../operations/docker.md#standalone-compose-example)。
- 把应用数据放在 `/data`、音乐放在 `/music` 的安装，要么设置 `RAINY_DATA_DIR=/data` 保持原有路径（已有音乐库仍指向 `/music`），要么按[挂载路径说明](../operations/docker.md#upgrading-the-mount-layout)迁移到标准布局。

</details>

<details>
<summary><strong>反向代理与 HTTPS</strong></summary>

内网直接用 `http://<主机地址>:7650` 播放没有问题。需要外网访问，或者想把网页**安装为应用**（PWA）时，就需要 HTTPS。任何反向代理都需要满足：

- 设置 `RAINY_TRUST_PROXY=true`，让登录限流看到真实客户端 IP；仅当所有请求都经过该代理时才开启。
- 代理需要传递 `X-Forwarded-Proto`，Rainy 才会把会话 Cookie 标记为 `Secure`。
- `/api/v1/events` 是 SSE 长连接，**必须关闭缓冲**，否则扫描进度不动。
- 调大上传的请求体大小限制：网页端每个请求上传一个文件，Rainy 接受最大 2 GiB 的文件。
- 为流式播放和转码留足读取超时。

设置 `RAINY_TRUST_PROXY=true` 后请用 `docker compose up -d` 重建容器（`restart` 不会应用）。nginx、Caddy、群晖 DSM 反向代理和 Tailscale 的配置示例见[反向代理](../operations/reverse-proxy.md)。目前不支持挂在子路径（如 `/rainy/`）下，请使用独立的（子）域名。

</details>

<details>
<summary><strong>使用 Subsonic 客户端</strong></summary>

在客户端里填写服务器地址 `http://<主机地址>:7650` 或 `https://music.example.com`（**不要**加 `/rest`）、Rainy 用户名和密码即可。使用 HTTPS 时，请填 HTTPS 地址。

支持 OpenSubsonic API 密钥的客户端可以只填 API 密钥：在网页「设置 → 应用」的「Subsonic 客户端」中生成，密钥只显示一次，每个用户一个，随时可以重新生成或撤销，Rainy 只保存它的哈希。推荐的客户端和转码规则见[客户端](../user/clients.md)。

</details>

<details>
<summary><strong>中文乱码修复</strong></summary>

很多老的中文 MP3 用 GBK、Big5 或 Shift-JIS 写入标签，却声明为 Latin-1，于是在大多数播放器里显示成 `ÖÜ½ÜÂ×` 这样的乱码。Rainy 分两步处理：

1. **读取时自动修复（默认开启）：** 扫描时把正确的文字存入数据库，**不修改文件**。开关是「系统 → 服务器设置」里的「读取时修复乱码标签」。
2. **永久修复文件：** 在「管理工具 → 体检」的「编码问题」里逐个字段预览原值和新值，确认后以 UTF-8 重新写入标签，其他播放器和 Subsonic 客户端也就都能正常显示（需要音乐目录可写）。

识别规则很保守，只有解码结果确实像中文或日文时才会改动，正常的西文标签（如 `Exémplé`）不受影响。详见[曲库说明](../user/library.md#fixing-garbled-tags)。

</details>

<details>
<summary><strong>备份与升级</strong></summary>

所有状态都在数据目录里。**`rainy.db` 和 `secret.key` 必须一起备份**：`secret.key` 用于加密保存用户密码、同步（Scrobble）凭据和 yt-dlp 的登录 Cookie，丢了它所有用户都要重置密码。两者同时泄露就能还原出所有用户的密码，请加密并妥善保管备份。

- 服务运行时，默认每天把数据库和 `secret.key` 快照到 `/config/backups/auto-*`，保留最近 7 份；间隔用 `RAINY_BACKUP_INTERVAL` 调整（设为 `0` 关闭），份数用 `RAINY_BACKUP_KEEP`。
- 升级需要迁移数据库时，会先快照到 `auto-pre-*`（保留最近 3 份）；快照失败则不会迁移，启动也会中止。
- 这些快照和原文件在同一块盘上，仍需复制到别处。

备份整个数据目录时，请先停止 Rainy，保证数据库和文件状态一致：

```sh
docker compose stop rainy
tar czf rainy-backup-$(date +%F).tar.gz --exclude='./config/cache' --exclude='./config/tmp' ./config
docker compose start rainy
```

音乐文件本身请用 NAS 的快照或 Hyper Backup 等方式单独备份；回收站和修改历史能帮你撤销误操作，但不是备份。

升级就是重新执行 `docker compose up -d --pull always`，数据库结构会在启动时自动迁移。需要可复现的部署时，请在 `.env` 中把 `RAINY_IMAGE` 固定为某个发布版本（不带 Git 标签里的 `v`，例如 `yexca/rainy:<主版本>.<次版本>.<修订号>`）或镜像 digest，升级时再有意识地修改。详见 [Docker 指南](../operations/docker.md#upgrade)和[数据库与备份](../operations/database.md#backups)。

</details>

<details>
<summary><strong>命令行工具</strong></summary>

镜像里的 `rainy` 程序带有维护命令。`docker compose exec` 默认以 root 执行，与默认的服务用户一致；如果配置了非 root 用户，请在命令中加上 `-u <PUID>:<PGID>`：

```sh
# 忘记密码：重置密码，并结束该用户的所有网页会话
docker compose exec rainy rainy user reset-password admin '新密码'
# 列出用户
docker compose exec rainy rainy user list
# 查看版本
docker compose exec rainy rainy version
```

</details>

## 文档

| 目标 | 从这里开始 |
| --- | --- |
| 迈出第一步 | [入门](../user/getting-started.md) · [用户指南](../user/index.md) |
| 连接 Subsonic 客户端 | [客户端](../user/clients.md) |
| 在 NAS 上部署 | [Docker](../operations/docker.md) · [反向代理](../operations/reverse-proxy.md) |
| 配置与备份 | [配置](../operations/configuration.md) · [数据库与备份](../operations/database.md) |
| 排查问题 | [故障排查](../operations/troubleshooting.md) |
| 了解系统架构 | [架构](../architecture/index.md) |
| 查看全部公开文档 | [文档索引](../README.md) |

## 安全与隐私

曲库数据和音频都需要登录才能访问，文件操作只会发生在曲库根目录和数据目录之内。Rainy 不发送任何遥测数据；除非管理员开启某项可选的在线功能，否则不会联系任何其他服务，详见 [隐私说明](../privacy.md)。发现漏洞请通过 [SECURITY.md](../../.github/SECURITY.md) 私下报告。

## 参与贡献

请先阅读 [CONTRIBUTING.md](../../.github/CONTRIBUTING.md)，再搭建[本地开发环境](../development/local-dev.md)。[开发指南](../development/index.md)涵盖测试、CI 和发布。

## 致谢

Rainy 基于 TagLib（通过编译为 WebAssembly 的 go-taglib）、FFmpeg、SQLite（通过 modernc.org/sqlite），以及开启后使用的 yt-dlp。Subsonic 与 OpenSubsonic API 让它可以直接配合你已在用的客户端；[Navidrome](https://www.navidrome.org/) 则让人看到自托管音乐服务器可以多么好用。

## 许可证

Copyright (C) 2026 yexca。Rainy 是自由软件，采用 [GNU Affero General Public License v3.0](../../LICENSE) 授权，不附带任何担保。
