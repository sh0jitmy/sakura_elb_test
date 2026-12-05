# プロジェクト要件および自己評価チェックリスト

本プロジェクト（`sakura_elb_test`）で実装した成果物が、要求された要件をすべて満たしているかを自己評価するための要件リストです。
`make self-eval` によりチェックボックスを集計し、適合率を算出します。

## 📋 要件チェックリスト

### 1. プロジェクト構成・SDK 統合
- [x] **R-1.1 モジュール名と Go バージョン SSOT**: `go.mod` のモジュール名が `github.com/sh0jitmy/sakura_elb_test` に設定され、サポートする Go バージョン（Go 1.27.4 / `go-version-file: 'go.mod'`）が CI と一元同期されていること。
- [x] **R-1.2 `sacloud-sdk-go` 認証クライアント統合**: `internal/client` にて `github.com/sacloud/sacloud-sdk-go/common/saclient` および `api/iaas.NewProxyLBOp` を用いて、`usacloud` プロファイル・API キー・サービスプリンシパルによる実 API 認証と `api/iaas/fake` 切替が実装されていること。
- [x] **R-1.3 レイヤー分離と `depguard` 強制**: `internal/domain`（SDK/HTTP 非依存）・`internal/service`（`iaas.ProxyLBAPI` インターフェース依存）・`internal/client` の依存境界が `.golangci.yml` の `depguard` ルールで静的検証されていること。

### 2. エンハンスドロードバランサ（ProxyLB）API テスト網羅性
- [x] **R-2.1 基本 CRUD・プラン変更テスト (`crud`)**: `Create` / `Read` / `Find` / `Update` / `ChangePlan`（変更および復元）/ `Delete` および削除後の `404 NotFound` 検証が実装されていること。
- [x] **R-2.2 詳細設定テスト (`settings`)**: `UpdateSettings` による `BindPorts`, `Servers`, `Rules`（Forward / RequestHeader / Fixed / Redirect）, `HealthCheck`, `SorryServer`, `StickySession`, `Gzip`, `BackendHttpKeepAlive`, `ProxyProtocol`, `Syslog`, `Timeout`, `OriginGuard`, `StrictRule` の設定・読み戻し・最小化リセットが検証されていること。
- [x] **R-2.3 証明書管理テスト (`cert`)**: `internal/certutil` による一時 RSA-2048 自己署名証明書生成（または PEM 指定）を用いた `SetCertificates` / `GetCertificates` / `DeleteCertificates` およびオプションの `RenewLetsEncryptCert` 検証が実装されていること。
- [x] **R-2.4 状態・監視 API テスト (`monitor`)**: `HealthStatus` および `MonitorConnection`（期間指定 `MonitorCondition`）の取得検証が実装されていること。
- [x] **R-2.5 実 API 受け入れテスト & CLI 運用**: `tests/acceptance/proxylb_acceptance_test.go`（`make testacc`）と `cmd/sakura-elb-test`（`run` / `list` / `inspect` / `cleanup`）が提供され、自動 `defer` クリーンアップおよび残留 ELB の安全な回収が行えること。

### 3. 品質・セキュリティ・リリースガバナンス
- [x] **R-3.1 セキュアロギング**: `internal/service/logging.go` にて `slog` の機密属性マスキング（token / secret / private_key / origin_guard 等）が実装され、認証情報・秘密鍵のログ漏洩が防止されていること。
- [x] **R-3.2 静的解析・脆弱性診断のクリア**: `make lint`（0 issues）および `make vulncheck` がクリーンにパスすること。
- [x] **R-3.3 テスト品質・カバレッジ 80% 保証**: `make test`（`-race`、`goleak.VerifyTestMain`、`paralleltest`、`internal/service`・`internal/domain` カバレッジ 80% 以上）および `make testacc-fake`、`make build` がすべてパスすること。
- [x] **R-3.4 ライセンス・リリース・スキル・ドキュメント同期**: `make license-check`、`make release-check`、`make workflow-check`、`make check`（38 スキル同期）、および `docs-sync` に基づくドキュメント最新化が完了していること。

---

## 📈 自己評価結果

- **合計要件数**: 12
- **達成要件数**: 12 / 12
- **適合率 (達成数/12)**: 100.00 %
