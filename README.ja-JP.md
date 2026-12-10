# Vogo

**日本語** | [English](README.md) | [中文](README.zh-CN.md)

Vogo は GoFrame Server、Vue/Vben 管理画面、会員ポータル、および独立して配備する Agent で構成されるマルチテナントシステムです。

| ディレクトリ                                  | 役割                                                             |
| --------------------------------------------- | ---------------------------------------------------------------- |
| [apps/server](apps/server/)                   | API、テナント業務、バックグラウンド処理、Agent ゲートウェイ      |
| [apps/web-antd-vogo](apps/web-antd-vogo/)     | 製品の管理画面。リリース時に Server に組み込み、`/admin/` で提供 |
| [apps/portal](apps/portal/)                   | 会員ポータル。Server に組み込み、`/` で提供。管理者とは別の認証  |
| [apps/agent](apps/agent/README.md)            | 独立した実行プログラム。WSS で Server に接続                     |
| [packages](packages/) / [internal](internal/) | フロントエンドの共有ライブラリと開発ツール                       |
| [apps/docker](apps/docker/)                   | PostgreSQL、Redis などの開発環境                                 |

`web-antd`、`web-antdv-next`、`web-ele`、`web-naive`、`web-tdesign`、`playground` は Vben の参考アプリです。Vogo の製品ビルド対象は管理画面と会員ポータルです。

開発には `.node-version` の Node、`package.json` の pnpm、Server の `go.mod` に指定された Go、および GoFrame CLI が必要です。PostgreSQL と Redis を用意し、空のデータベースに現在の初期化 SQL を実行します。既存データの自動移行や旧契約の互換処理は提供しません。

開発用のフロントエンド起動は `pnpm dev:antd-vogo` と `pnpm dev:portal`、製品ビルドは `pnpm build:vogo`、パッケージ作成は `pnpm package:vogo` です。詳細な準備手順、Server の起動、検証方法は [English](README.md) または [中文](README.zh-CN.md) を参照してください。

- [統合ビルド・配備](scripts/vogo/README.md)
- [Agent の接続・証明書](apps/agent/README.md)
- [製品 CI](docs/vogo/development/product-ci.md)
- [開発ルール](AGENTS.md)
- [アーキテクチャ審査と対応状況](docs/vogo/history/architecture-review-2026-09-27.md)

フロントエンドは [Vue Vben Admin](https://github.com/vbenjs/vue-vben-admin) を基盤としています。上流の [UI ドキュメント](https://doc.vben.pro/) と本製品の起動・配備手順を区別してください。元の著作権表記は [LICENSE](LICENSE) に保持しています。
