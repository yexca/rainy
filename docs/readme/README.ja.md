<p align="center">
  <img src="../assets/rainy-readme-icon.png" width="112" height="112" alt="Rainy のロゴ">
</p>

<h1 align="center">Rainy</h1>

<p align="center">
  <strong>音楽を聴く。ライブラリを整える。すべてブラウザで。</strong><br>
  Subsonic に対応し、ライブラリ管理機能も内蔵した、NAS 向けのセルフホスト型音楽サーバーです。
</p>

<p align="center">
  <a href="https://rainy.yexca.net"><strong>デモを試す</strong></a> ·
  <a href="#クイックスタート"><strong>クイックスタート</strong></a> ·
  <a href="../user/index.md"><strong>ユーザーガイド</strong></a> ·
  <a href="../README.md"><strong>ドキュメント</strong></a>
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
  <a href="https://rainy.yexca.net"><img src="../assets/readme-home.webp" width="1000" alt="デイリーミックスとウィークリーミックス、おすすめ曲、アルバムカバー、プレーヤーバー、隅で音楽を聴くマスコットが並ぶ Rainy のホーム画面"></a>
</p>

Rainy は、NAS にある音楽フォルダーをプライベートなストリーミングサービスに変えます。
[Navidrome](https://www.navidrome.org/) とよく似ていますが、ライブラリ管理を中心機能として備えているのが違いです。タグの編集、カバーの差し替え、歌詞の追加、ファイル名の変更、アップロード、壊れたファイルの検出まで、デスクトップ用のタグエディターなしでブラウザだけで行えます。`linux/amd64` と `linux/arm64` に対応した 1 つの Docker イメージで提供しています。

## ライブデモ

[**rainy.yexca.net**](https://rainy.yexca.net) はアカウント不要で、オープンライセンスの音楽を再生します。管理画面を含むすべてのページを自由に開けます。変更内容は保存されません。

Subsonic アプリで試す場合は、次の情報でサインインしてください。

| サーバー | ユーザー名 | パスワード |
| --- | --- | --- |
| `https://rainy.yexca.net` | `demo` | 何でも可 |

## スクリーンショット

<table>
  <tr>
    <td width="50%" valign="top"><img src="../assets/readme-mobile.webp" alt="スマートフォンの 3 つの画面: アルバム、再生中の画面、同期歌詞"><br><strong>スマートフォン向けのプレーヤー</strong>: インストール可能で、同期歌詞に対応</td>
    <td width="50%" valign="top"><img src="../assets/readme-tags.webp" alt="同じアルバムの 8 曲を選択した状態で、横にタグエディターを開いた画面"><br><strong>タグエディター</strong>: 1 曲ずつでも、アルバム全体でも編集</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="../assets/readme-doctor.webp" alt="GBK の文字化けタグがある 2 曲を一覧表示し、修復ボタンを備えたライブラリ診断の画面"><br><strong>ライブラリ診断</strong>: 文字化けしたタグや重複を検出</td>
    <td width="50%" valign="top"><img src="../assets/readme-listening.webp" alt="過去 30 日間の合計と、1 日ごとの再生数のグラフを表示した再生統計"><br><strong>再生統計</strong>: 再生履歴はあなたのサーバーに保存</td>
  </tr>
</table>

## 主な機能

### 聴く

- **手持ちの音楽をそのまま再生:** MP3、FLAC、AAC、ALAC、Ogg Vorbis、Opus、WAV、AIFF、APE、WavPack、WMA、DSD などに対応し、必要に応じてトランスコードも行います。
- **インストールできるプレーヤー:** 同期歌詞、ドラッグで並べ替えられるキュー、ロック画面での操作、iOS の AirPlay、4 種類のスタイルから選べるライトテーマとダークテーマを備えています。
- **あなたのための選曲:** デイリーミックス、ウィークリーミックス、無限モードを、自分のライブラリからサーバー上で作成します。
- **録音した番組:** 番組フォルダーはエピソードを順番に再生し、止めた位置から再開できます。

### 管理する

- **ブラウザで編集:** タグの個別編集と一括編集、カバー、歌詞、パターンによるファイル名の変更に対応し、適用前にプレビューして確認できます。
- **間違いから復旧:** 復元できるゴミ箱と、すべての編集履歴があります。
- **CJK のライブラリ向け:** 文字化けした GBK、Big5、Shift-JIS のタグは読み込み時に修復され、UTF-8 で書き戻すこともできます。
- **音楽を追加:** アップロードに加えて、管理者が有効にすると、yt-dlp による YouTube、bilibili、SoundCloud のリンクや、lx-music 互換の音源からも追加できます。

### つなぐ

- **お使いの Subsonic アプリ:** Subsonic API 1.16.1 と OpenSubsonic 拡張に対応し、Symfonium、Amperfy、play:Sub、Feishin、Tempo、DSub など多くのクライアントで使えます。
- **再生履歴:** 月間・年間のまとめを含む個人用の統計を確認でき、必要に応じて Last.fm と ListenBrainz への Scrobble も行えます。

### 共有する

- **一人ひとりのアカウント:** 管理者、ライブラリ管理者、リスナーの 3 つの役割があり、ダウンロードとライブラリのアクセス権はユーザーごとに付与できます。
- **データはユーザーごと:** お気に入り、評価、プレイリスト、再生キューはユーザーごとに保存され、デバイス間で引き継がれます。
- **3 つの言語:** 英語、簡体字中国語、日本語に対応しています。

## クイックスタート

Docker と Compose プラグインが動作する NAS または Linux ホストが必要です。

1. 空のディレクトリに [`docker-compose.yml`](../../docker-compose.yml) をダウンロードします。

   ```sh
   curl -O https://raw.githubusercontent.com/yexca/rainy/main/docker-compose.yml
   ```

2. 同じ場所に `.env` ファイルを作成し、Rainy に音楽の場所を指定します。

   ```dotenv
   RAINY_MUSIC_PATH=/path/to/music
   PUID=0
   PGID=0
   TZ=Asia/Tokyo
   ```

3. Rainy を起動します。

   ```sh
   docker compose up -d --pull always
   ```

4. `http://<host>:7650` を開いて管理者アカウントを作成し、ホームから `/data` をライブラリとして追加すると、Rainy がすぐにスキャンします。

アップグレードするには、手順 3 をもう一度実行します。`PUID` と `PGID` を設定しない場合、Rainy は root として動作します。Synology、QNAP、Unraid、TrueNAS SCALE、OpenMediaVault の設定値と手順は [NAS ガイド](../operations/docker.md#nas-guides)にあります。

> [!IMPORTANT]
> Rainy は活発に開発中です。アップグレード前に、データディレクトリ（`./config`、`secret.key` を含む）をバックアップしてください。Rainy で音楽ファイルを編集する前には、音楽もバックアップしてください。ポート 7650 はすべてのホストインターフェースで待ち受けます。家庭内ネットワークの外に公開する前に、[デプロイのセキュリティガイド](../operations/security.md)をお読みください。Web アプリをインストールするには [HTTPS](../operations/reverse-proxy.md) が必要です。

## ドキュメント

詳しいドキュメントは英語です。

| 目的 | 参照先 |
| --- | --- |
| 最初の一歩 | [Getting Started](../user/getting-started.md) · [User Guide](../user/index.md) |
| Subsonic アプリを接続する | [Clients](../user/clients.md) |
| NAS にデプロイする | [Docker](../operations/docker.md) · [Reverse proxy](../operations/reverse-proxy.md) |
| 設定とバックアップ | [Configuration](../operations/configuration.md) · [Database and backups](../operations/database.md) |
| 問題を解決する | [Troubleshooting](../operations/troubleshooting.md) |
| システムを理解する | [Architecture](../architecture/index.md) |
| 公開ドキュメントを探す | [Documentation Index](../README.md) |

## セキュリティとプライバシー

ライブラリのデータとメディアの利用にはサインインが必要で、ファイル操作はライブラリのルートとデータディレクトリの内側に限られます。Rainy はテレメトリを送信せず、管理者が任意のオンライン機能を有効にしない限り、ほかのサービスには接続しません。詳しくは [プライバシー](../privacy.md) をご覧ください。脆弱性は [SECURITY.md](../../.github/SECURITY.md) の手順で非公開に報告してください。

## 開発と貢献

[CONTRIBUTING.md](../../.github/CONTRIBUTING.md) をお読みのうえ、[ローカル開発](../development/local-dev.md)の環境を整えてください。テスト、CI、リリースについては[開発ガイド](../development/index.md)にまとめています。

## 謝辞

Rainy は TagLib（WebAssembly にコンパイルした go-taglib 経由）、FFmpeg、SQLite（modernc.org/sqlite 経由）、そして有効にした場合は yt-dlp の上に成り立っています。Subsonic と OpenSubsonic の API のおかげで、いつものアプリからそのまま使えます。また [Navidrome](https://www.navidrome.org/) は、セルフホストの音楽サーバーがどれほど快適になれるかを示してくれました。

## ライセンス

Copyright (C) 2026 yexca. Rainy は自由ソフトウェアであり、[GNU Affero General Public License v3.0](../../LICENSE) の下で提供されます。保証はありません。
