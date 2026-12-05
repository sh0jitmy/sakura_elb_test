<!--
Copyright 2026 sh0jitmy

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

Author: sh0jitmy
-->

# System Architecture & Technical Specifications

本書は、`sakura_elb_test` のパッケージ構成、レイヤー依存境界、およびエンハンスドロードバランサ（ProxyLB）API テスト実行フローについて詳述します。

---

## 1. 全体アーキテクチャ概要

```mermaid
graph TD
    CLI["cmd/sakura-elb-test (CLI: run / list / inspect / cleanup)"]
    AccTest["tests/acceptance (go test TESTACC=1)"]

    subgraph "Internal Packages (depguard enforced)"
        SvcPkg["internal/service (Runner, Manager, SecureJSONHandler)"]
        ClientPkg["internal/client (saclient + iaas.NewProxyLBOp / fake)"]
        CertPkg["internal/certutil (RSA-2048 Ephemeral X.509 Generator)"]
        DomainPkg["internal/domain (TestConfig, SuiteName, SuiteReport)"]
        VerPkg["internal/version (Version, Commit, Date)"]
    end

    subgraph "Sakura Cloud SDK & Targets"
        SDK["sacloud-sdk-go (api/iaas + common/saclient)"]
        RealAPI["Sakura Cloud Enhanced Load Balancer API"]
        FakeAPI["sacloud-sdk-go api/iaas/fake (In-Memory Driver)"]
    end

    CLI --> SvcPkg
    CLI --> ClientPkg
    CLI --> DomainPkg
    CLI --> VerPkg

    AccTest --> SvcPkg
    AccTest --> ClientPkg
    AccTest --> DomainPkg

    SvcPkg --> DomainPkg
    SvcPkg --> CertPkg
    SvcPkg -->|iaas.ProxyLBAPI interface| SDK

    ClientPkg --> SDK
    ClientPkg --> VerPkg
    SDK -->|HTTPS + Auth| RealAPI
    SDK -->|ELB_TEST_USE_FAKE=1| FakeAPI
```

---

## 2. コアコンポーネント設計

### 2.1 ドメイン層 (`internal/domain`)
- **責務**: テスト設定（`TestConfig`）・スイート定義（`SuiteName`）・実行レポート（`SuiteReport`, `StepResult`）を保持する純粋なドメイン層。
- **依存境界 (`depguard`)**: `net/http` や `sacloud-sdk-go` に一切依存せず、設定バリデーション（リージョン・CPS プラン・IPv4 アドレス・タイムアウト・証明書整合性）とレポート集計のみを担当。

### 2.2 クライアント初期化層 (`internal/client`)
- **責務**: `github.com/sacloud/sacloud-sdk-go/common/saclient` を通じて認証情報（`SAKURA_PROFILE` / `SAKURA_ACCESS_TOKEN` / Service Principal および `SAKURACLOUD_*` / `USACLOUD_*` 互換）と通信設定（タイムアウト・リトライ・レート制限・CA 証明書・トレース）を読み込み、`iaas.NewProxyLBOp(caller)` を構築。
- **エンドポイント＆デフォルトゾーンの並行安全な適用**: `sa.EndpointConfig()` で解決された `Endpoints["iaas"]`（`SAKURA_ENDPOINTS_IAAS`）→ `APIRootURL`（`SAKURA_API_ROOT_URL` / `SAKURACLOUD_API_ROOT_URL` / `--api-root-url`）および `DefaultZone`（`SAKURA_DEFAULT_ZONE`）を、グローバル変数を書き換えずに `endpointRewritingCaller`（`iaas.APICaller` ラッパー）経由でリクエスト URL へ反映。
- **Fake 切替**: `Options.UseFake = true` の場合は `api/iaas/fake.NewProxyLBOp()` を返却し、認証・課金なしでの動作確認を可能にする。

### 2.3 テスト実行＆管理サービス層 (`internal/service`)
- **`Runner` (`runner.go`)**: `iaas.ProxyLBAPI` インターフェースに対して 4 つのテストスイート（`crud`, `settings`, `cert`, `monitor`）を実行。
  - 各スイートで作成した ProxyLB リソースは `context.WithoutCancel` による `defer` クリーンアップで確実に削除（`KeepOnFailure=true` 時は失敗時のみ調査用に保持）。
- **`Manager` (`manager.go`)**: CLI の `list` / `inspect` / `cleanup` サブコマンドを支える運用サービス。
  - `Inspect` では秘密鍵を返さず証明書の非機密メタデータ（CommonName / AltNames / EndDate）のみを抽出。
  - `Cleanup` では誤削除防止のためタグまたはプレフィックスの指定を必須とし、デフォルトをドライラン（`dryRun=true`）としている。
- **`SecureJSONHandler` (`logging.go`)**: `log/slog` 出力時に `token`, `secret`, `private_key`, `origin_guard` 等の機密キーを自動マスキング。

### 2.4 証明書ユーティリティ (`internal/certutil`)
- **責務**: 標準ライブラリ（`crypto/rsa`, `crypto/x509`, `encoding/pem`）のみでテスト用の一時 RSA-2048 自己署名 X.509 証明書を生成し、`SetCertificates` / `GetCertificates` / `DeleteCertificates` テストを外部ツール非依存で完結させる。

### 2.5 エントリーポイントと受け入れテスト
- **`cmd/sakura-elb-test`**: `urfave/cli/v2` ベースの単一 CLI バイナリ。`run` / `list` / `inspect` / `cleanup` の 4 サブコマンドと `--json` 構造化出力を提供。
- **`tests/acceptance/proxylb_acceptance_test.go`**: `TESTACC=1` で有効化される Go 標準 `testing` ベースの受け入れテストスイート。

---

## 3. テスト階層

1. **単体テスト (`make test`)**:
   - 各パッケージで `goleak.VerifyTestMain` による goroutine リーク検査と `-race` 検証を実施。
   - `internal/service` / `internal/domain` 合計ステートメントカバレッジ 80% 以上を `scripts/check_coverage.sh` で強制。
2. **Fake 受け入れスモークテスト (`make testacc-fake`)**:
   - `TESTACC=1 ELB_TEST_USE_FAKE=1` で `tests/acceptance` のテスト配線と全スイート手順を CI 上で毎回検証。
3. **実 API 受け入れテスト (`make testacc` / `sakura-elb-test run`)**:
   - さくらのクラウド本番 API に対して実際のエンハンスドロードバランサを作成・設定・証明書登録・ヘルス/接続監視・削除まで一気通貫で検証。
