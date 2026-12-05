# CLAUDE.md

## プロジェクトの概要

`sakura_elb_test`（`github.com/sh0jitmy/sakura_elb_test`）は、`github.com/sacloud/sacloud-sdk-go` を用いてさくらのクラウド **エンハンスドロードバランサ（ProxyLB）** の実 API 動作を検証する Go テストスイートおよび CLI ツールです。
本リポジトリには、開発品質・設計・セキュリティを維持するための**日本語カスタムスキル（`.claude/skills/`・38 種）**が同梱されています。

## AI エージェント（Claude Code）への指示

> [!IMPORTANT]
> - **スキルの厳格な適用**: 本プロジェクトにおけるコード実装・設計・レビューでは、`.claude/skills/` の各スキル（`golang-lint-governance`、`golang-e2e-testing`、`golang-modernize`、`architecture-fitness`、`docs-sync` 等）に準拠してください。
> - **ドキュメントの常時同期 (`docs-sync`)**: コード・設定・Makefile・CI・スキルを変更した際は、タスク完了前に必ず `README.md`、`docs/architecture.md`、`REQUIREMENTS.md`、`AGENTS.md`、`CLAUDE.md` の乖離を確認・同期してください。
> - **言語の統一**: コミットメッセージは**英語**、PR 説明・Issue・レビューレポートは**完全な日本語**で記述してください。
> - **ライセンスヘッダーと秘密情報保護**: 新規 Go ファイルには必ず Apache-2.0 ライセンスヘッダーを付与し、`make license-check` をパスさせてください。また、さくらのクラウド認証情報や TLS 秘密鍵をログ・コードへ出力してはなりません。

## 開発・検証コマンド一覧

### Go 開発 & テスト
- **コードフォーマット**: `make fmt`
- **静的解析の実行**: `make lint`
- **脆弱性スキャンの実行**: `make vulncheck`
- **単体テスト＆カバレッジ検証 (80%以上)**: `make test`
- **Fake ドライバによる受け入れスモークテスト**: `make testacc-fake`
- **さくらのクラウド実 API 受け入れテスト**: `make testacc`
- **CLI バイナリビルド**: `make build`
- **CLI 経由の実 API テスト実行**: `make run`
- **残留テスト ELB のドライラン確認**: `make cleanup-elb`

### 品質・リリース・スキル管理
- **ライセンスヘッダー検証**: `make license-check`
- **GoReleaser 設定検証**: `make release-check`
- **GitHub Actions 構文検証**: `make workflow-check`
- **カスタムスキルのインストール/同期**: `make install-all` (Claude & Antigravity)
- **プロジェクト要件の自己評価**: `make self-eval`
- **スキルの構文検証**: `make check`
