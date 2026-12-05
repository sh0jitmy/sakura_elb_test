# ADR-0005: Sakura Cloud Enhanced Load Balancer (ProxyLB) API テストアーキテクチャ

- **ステータス**: Accepted
- **日付**: 2026-12-01
- **対象リポジトリ**: `github.com/sh0jitmy/sakura_elb_test`

## コンテキスト

本リポジトリは `go_sh0jitmy_template` から作成されたが、目的は `github.com/sacloud/sacloud-sdk-go` を用いた **さくらのクラウド エンハンスドロードバランサ（ProxyLB）の API テスト** である。
テンプレート由来の Web UI・SQLite/ent・OpenAPI サーバー群は本目的に対して過剰であり、保守コストと依存脆弱性サーフェスを増大させる。

## 決定

1. **ELB API テスト特化構造への整理**:
   - テンプレートの品質基盤（`golangci-lint` + `depguard`, `goleak`, カバレッジ 80% ゲート, `govulncheck`, ライセンスヘッダー監査, GoReleaser v2, CI, カスタムスキル 38 種）を維持しつつ、不要な Web/DB/OpenAPI サンプルを削除し、モジュール名を `github.com/sh0jitmy/sakura_elb_test` に変更する。
2. **`sacloud-sdk-go` の最新認証基盤とインターフェース分離の採用**:
   - `common/saclient` + `api/iaas.NewClientFromSaclient` + `api/iaas.NewProxyLBOp` を `internal/client` に隔離する。
   - テスト実行コア（`internal/service.Runner` / `Manager`）は `iaas.ProxyLBAPI` インターフェースにのみ依存させ、実 API テスト（`make testacc` / `sakura-elb-test run`）と、CI での高速・無課金テスト（`make test` / `make testacc-fake`）を同一ロジックで実行可能とする。
3. **4 スイート網羅と安全なリソースクリーンアップ**:
   - `crud`（CRUD + `ChangePlan` + 404 検証）、`settings`（全詳細設定 + 最小化リセット）、`cert`（自己署名 RSA-2048 証明書自動生成による登録/取得/削除 + オプションの Let's Encrypt）、`monitor`（`HealthStatus` + `MonitorConnection`）を網羅する。
   - すべてのスイートで `context.WithoutCancel` による `defer` 削除を行い、加えて残留リソース確認・削除用の `cleanup` サブコマンド（デフォルト dry-run）を提供する。

## 影響

- **メリット**: 依存パッケージが最小化され、`make test` / `make lint` / `make vulncheck` が高速・安定して動作する一方、`make testacc` や CLI で実 API の挙動を安全に検証できる。
- **トレードオフ**: Web ダッシュボードや結果永続化 DB は持たないため、テスト結果の機械処理が必要な場合は `--json` 出力や `go test -json` を外部パイプラインへ連携する設計とする。
