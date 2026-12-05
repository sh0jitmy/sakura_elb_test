# sakura_elb_test

`github.com/sacloud/sacloud-sdk-go` を利用して、さくらのクラウド **エンハンスドロードバランサ（ProxyLB）** の実 API 動作を網羅的に検証するための Go テストスイート＆CLI ツールです。

---

## 主な特徴

1. **`sacloud-sdk-go` v0.8.0（`api/iaas` + `common/saclient`）の環境変数・プロファイル完全踏襲**:
   - `usacloud` プロファイル（`SAKURA_PROFILE` / `USACLOUD_PROFILE`）、API キー（`SAKURA_ACCESS_TOKEN` / `SAKURA_ACCESS_TOKEN_SECRET`）、サービスプリンシパル（`SAKURA_SERVICE_PRINCIPAL_ID` 等）のすべての認証方式に対応。
   - エンドポイント上書き（`SAKURA_ENDPOINTS_IAAS`, `SAKURA_API_ROOT_URL`, `SAKURACLOUD_API_ROOT_URL`）、デフォルトゾーン（`SAKURA_DEFAULT_ZONE`）、タイムアウト・リトライ・レート制限・プライベート CA 証明書・トレース等も `saclient` 互換で反映。
2. **エンハンスドロードバランサ（ProxyLB）主要 API を 4 スイートで網羅検証**:
   - **`crud`**: `Create` / `Read` / `Find` / `Update` / `ChangePlan`（アップグレード＆復元）/ `Delete` / 削除後 `404 NotFound` 検証
   - **`settings`**: `UpdateSettings` による詳細設定の登録・読み戻し・最小構成リセット検証（`BindPorts`, `Servers`, `Rules` [Forward/Header/Fixed/Redirect], `HealthCheck`, `SorryServer`, `StickySession`, `Gzip`, `BackendHttpKeepAlive`, `ProxyProtocol`, `Syslog`, `Timeout`, `OriginGuard`, `StrictRule`, `SettingsHash`）
   - **`cert`**: `SetCertificates`（RSA-2048 一時自己署名証明書の自動生成または PEM 指定） / `GetCertificates` / `DeleteCertificates` / オプションの `RenewLetsEncryptCert`
   - **`monitor`**: `HealthStatus`（VIP・アクティブ接続数・CPS・バックエンド状態） / `MonitorConnection`（時系列接続アクティビティ）
3. **実リソースの安全な自動クリーンアップ & 運用支援 CLI**:
   - 各テストスイートは `context.WithoutCancel` を用いた `defer` クリーンアップを実行し、中断・失敗時でもテスト用 ELB の消し忘れを防止（`--keep-on-failure` でデバッグ保持も可能）。
   - `sakura-elb-test` CLI はテスト実行（`run`）に加え、一覧表示（`list`）・詳細検査（`inspect`）・残留テスト ELB 回収（`cleanup`、デフォルト dry-run）の 4 サブコマンドを提供。
4. **品質ガバナンス & CI 統合**:
   - `golangci-lint`（`depguard` レイヤー境界強制・`paralleltest`・`gosec` 等）、`goleak` goroutine リーク検証、ビジネスロジック カバレッジ 80% 以上、`govulncheck`、Apache-2.0 ライセンスヘッダー監査、GoReleaser v2、および 38 種の AI カスタムスキル（`.claude/skills/` & `.agents/skills/`）を統合。

---

## クイックスタート

### 1. 認証情報・エンドポイントの設定

[`.env.example`](.env.example) を参考に、いずれかの認証方式を環境変数へ設定します。

```bash
# 方式1: usacloud プロファイル（推奨）
export SAKURA_PROFILE=default

# 方式2: API キー
export SAKURA_ACCESS_TOKEN="your-access-token"
export SAKURA_ACCESS_TOKEN_SECRET="your-access-token-secret"

# （任意）モック/検証用エンドポイントへ向き先を変更する場合
export SAKURA_API_ROOT_URL="https://staging-api.example.com/cloud/zone"
# またはサービス別指定（SAKURA_API_ROOT_URL より優先）
export SAKURA_ENDPOINTS_IAAS="https://staging-api.example.com/cloud/zone"
```

### 2. 実 API 受け入れテストの実行（`go test`）

```bash
# 全4スイートを実APIに対して実行
make testacc

# 特定のスイートのみ実行（例: CRUD のみ）
TESTACC=1 go test -v -race -run TestProxyLB_Acceptance_CRUD ./tests/acceptance/...

# バックエンド実サーバ・Sorryサーバ設定を含めて詳細検証する場合
ELB_TEST_SERVER0=203.0.113.10 \
ELB_TEST_SERVER1=203.0.113.11 \
ELB_TEST_SERVER2=203.0.113.12 \
make testacc
```

> [!NOTE]
> `make testacc` はさくらのクラウド上に一時的なエンハンスドロードバランサを作成・更新・削除するため、実行時間に応じた従量課金が発生します。テスト完了時に自動削除されますが、念のため `make cleanup-elb` で残留リソースを確認できます。

### 3. オフラインでのテスト＆動作確認（認証不要・課金なし）

```bash
# 単体テスト + カバレッジ 80% ゲート
make test

# sacloud-sdk-go/api/iaas/fake ドライバを用いた受け入れテストのスモーク検証
make testacc-fake

# CLI の fake モード実行
make build
./bin/sakura-elb-test --fake run --suite all
```

---

## CLI 機能リファレンス (`sakura-elb-test`)

`make build` で生成される `bin/sakura-elb-test` は、ELB の API テスト実行と運用確認を行う単一バイナリ CLI です。

- **出力分離**: テストレポートやコマンド結果は `stdout`、構造化 JSON ログ（`token` / `secret` / `private_key` / `origin_guard` を自動マスキング）は `stderr` に出力されます。
- **終了コード**: 正常終了は `0`、テスト失敗・API エラー・引数不正時は `1` を返すため、CI/CD パイプラインへそのまま組み込めます。
- **シグナル処理**: `SIGINT` / `SIGTERM` を検知してコンテキストをキャンセルし、作成済みテスト ELB のクリーンアップを実行して終了します。

### グローバルフラグ

すべてのサブコマンドの前（例: `sakura-elb-test --json --profile dev run ...`）に指定できます。未指定時は `sacloud-sdk-go` の環境変数・プロファイル設定がそのまま適用されます。

| フラグ | 環境変数 / デフォルト | 説明 |
| :--- | :--- | :--- |
| `--profile <name>` | `SAKURA_PROFILE` / `SAKURACLOUD_PROFILE` / `USACLOUD_PROFILE` | 使用する `usacloud` プロファイル名を上書き |
| `--api-root-url <url>` | `SAKURA_ENDPOINTS_IAAS` / `SAKURA_API_ROOT_URL` / `SAKURACLOUD_API_ROOT_URL` | IaaS API ルート URL を上書き（環境変数より優先） |
| `--trace <mode>` | `SAKURA_TRACE` | SDK トレースモードを上書き（`api`, `http`, `all`） |
| `--request-timeout <dur>` | `SAKURA_API_REQUEST_TIMEOUT` / SDK デフォルト | API リクエスト単位の HTTP タイムアウトを上書き |
| `--fake` | `ELB_TEST_USE_FAKE` (`false`) | 実 API の代わりに `sacloud-sdk-go/api/iaas/fake` を使用 |
| `--json` | `false` | `stdout` の結果を構造化 JSON 形式で出力 |
| `--debug` | `false` | `stderr` の構造化ログを DEBUG レベルで出力 |

### サブコマンド一覧

| サブコマンド | 概要 |
| :--- | :--- |
| `run` | エンハンスドロードバランサ（ProxyLB）API テストスイート（`all` / `crud` / `settings` / `cert` / `monitor`）を実行し、各ステップの成否・所要時間・リソース ID をレポート出力 |
| `list` | アカウント内のエンハンスドロードバランサ一覧を取得（`--tag` / `--prefix` で絞り込み可能） |
| `inspect` | 指定 ID の ELB について、構成サマリー・`HealthStatus`・証明書メタデータ（秘密鍵は非表示）・直近 1 時間の `MonitorConnection` メトリクスを一括取得し JSON 出力 |
| `cleanup` | タグ・プレフィックスに一致する残留テスト ELB を検索・削除。誤削除防止のためデフォルトはドライラン（`--force` 指定時のみ削除実行） |

#### `run` — API テストスイートの実行

```bash
# 全4スイートを実行（人間向けサマリー表示）
./bin/sakura-elb-test run

# 特定スイートのみ実行＋JSON 出力
./bin/sakura-elb-test --json run --suite settings --region tk1 --plan 100

# プラン変更をスキップして CRUD のみ高速検証
./bin/sakura-elb-test run --suite crud --skip-plan-change

# 失敗時に ELB を残して手動調査する場合
./bin/sakura-elb-test run --suite settings --keep-on-failure
```

| フラグ | デフォルト | 対応環境変数 | 説明 |
| :--- | :--- | :--- | :--- |
| `--suite`, `-s` | `all` | — | 実行スイート: `all`, `crud`, `settings`, `cert`, `monitor` |
| `--region` | `is1` | `ELB_TEST_REGION` | ELB 設置リージョン: `is1`, `tk1`, `anycast` |
| `--plan` | `100` | `ELB_TEST_PLAN` | 初期作成プラン（CPS: `100`〜`400000`） |
| `--upgrade-plan` | `500` | `ELB_TEST_UPGRADE_PLAN` | `ChangePlan` 検証時の移行先プラン（CPS） |
| `--skip-plan-change` | `false` | `ELB_TEST_SKIP_PLAN_CHANGE` | `ChangePlan` ステップをスキップ |
| `--use-vip-failover` | `false` | `ELB_TEST_USE_VIP_FAILOVER` | VIP フェイルオーバー有効化 |
| `--prefix` | `sakura-elb-test` | `ELB_TEST_NAME_PREFIX` | 作成するテスト ELB の名前プレフィックス |
| `--tag` | `sakura-elb-test` | `ELB_TEST_TAG` | テスト ELB に付与する識別タグ |
| `--server0` | *(未設定)* | `ELB_TEST_SERVER0` / `SAKURACLOUD_PROXYLB_SERVER0` | Sorry サーバ IPv4 アドレス（任意） |
| `--server1` | *(未設定)* | `ELB_TEST_SERVER1` / `SAKURACLOUD_PROXYLB_SERVER1` | バックエンド実サーバ 1 の IPv4（任意） |
| `--server2` | *(未設定)* | `ELB_TEST_SERVER2` / `SAKURACLOUD_PROXYLB_SERVER2` | バックエンド実サーバ 2 の IPv4（任意） |
| `--syslog-server` | *(未設定)* | `ELB_TEST_SYSLOG_SERVER` | Syslog 転送先 IPv4（任意） |
| `--syslog-port` | `514` | `ELB_TEST_SYSLOG_PORT` | Syslog 転送先 UDP ポート |
| `--cert-cn` | `elb-test.example.com` | `ELB_TEST_CERT_CN` | 自動生成する自己署名証明書の Common Name |
| `--letsencrypt` | `false` | `ELB_TEST_ENABLE_LETSENCRYPT` | `RenewLetsEncryptCert` 検証を有効化（要 DNS CNAME） |
| `--letsencrypt-cn` | *(未設定)* | `ELB_TEST_LETSENCRYPT_CN` / `SAKURACLOUD_PROXYLB_COMMON_NAME` | Let's Encrypt 証明書の Common Name |
| `--letsencrypt-alt` | *(未設定)* | `ELB_TEST_LETSENCRYPT_ALT` / `SAKURACLOUD_PROXYLB_ALT_NAME` | Let's Encrypt 証明書の SAN |
| `--timeout` | `10m` | `ELB_TEST_TIMEOUT` | テスト実行全体のタイムアウト |
| `--keep-on-failure` | `false` | `ELB_TEST_KEEP_ON_FAILURE` | テスト失敗時に作成した ELB を自動削除せず残す |

#### `list` — ELB 一覧表示

```bash
./bin/sakura-elb-test list
./bin/sakura-elb-test --json list --tag sakura-elb-test --prefix sakura-elb-test-
```

- `--tag`: 指定タグを含む ELB のみ表示
- `--prefix`: 名前が指定プレフィックスで始まる ELB のみ表示

#### `inspect` — ELB 詳細・ヘルス・証明書・メトリクス検査

```bash
./bin/sakura-elb-test inspect --id 112233445566
```

- `--id`（必須）: 対象 ELB の数値 ID。構成（BindPorts/Servers/Rules 件数）・`HealthStatus`・証明書メタデータ（CommonName / AltNames / 有効期限のみ、秘密鍵は出力しない）・直近 1 時間の `MonitorConnection` データポイント数を JSON 出力します。

#### `cleanup` — 残留テスト ELB の安全な回収

```bash
# ドライラン（対象確認のみ・削除しない）
./bin/sakura-elb-test cleanup

# 実際に削除を実行
./bin/sakura-elb-test cleanup --force --tag sakura-elb-test --prefix sakura-elb-test
```

- `--tag`（デフォルト `sakura-elb-test`） / `--prefix`（デフォルト `sakura-elb-test`）: 誤削除防止のため、少なくともいずれか 1 つの指定が必須です。
- `--force`: 指定した場合のみ削除 API を実行します（未指定時はドライラン）。

---

## 環境変数一覧

詳細は [`.env.example`](.env.example) を参照してください。

### 1. `sacloud-sdk-go`（`common/saclient`）標準環境変数

本プロジェクトは `sacloud-sdk-go/common/saclient` の環境変数解決をそのまま踏襲しています（`SAKURA_*` が優先、旧 `SAKURACLOUD_*` および一部 `USACLOUD_*` との互換も維持）。

| 環境変数 | 互換変数 | 説明 |
| :--- | :--- | :--- |
| `SAKURA_PROFILE` | `SAKURACLOUD_PROFILE`, `USACLOUD_PROFILE` | 使用する `usacloud` プロファイル名 |
| `SAKURA_PROFILE_DIR` | `SAKURACLOUD_PROFILE_DIR` | プロファイル格納ディレクトリ |
| `SAKURA_ACCESS_TOKEN` / `SAKURA_ACCESS_TOKEN_SECRET` | `SAKURACLOUD_ACCESS_TOKEN` / `_SECRET` | API キー認証情報 |
| `SAKURA_SERVICE_PRINCIPAL_ID` / `SAKURA_SERVICE_PRINCIPAL_KEY_KID` / `SAKURA_PRIVATE_KEY`（`_PATH`） | `SAKURACLOUD_*` | サービスプリンシパル（IAM）認証情報 |
| `SAKURA_TOKEN_ENDPOINT` | `SAKURACLOUD_TOKEN_ENDPOINT` | サービスプリンシパル用トークンエンドポイント |
| `SAKURA_ENDPOINTS_IAAS` | — | IaaS API 向けエンドポイント URL 上書き（`SAKURA_API_ROOT_URL` より優先） |
| `SAKURA_API_ROOT_URL` | `SAKURACLOUD_API_ROOT_URL` | API ルート URL 上書き |
| `SAKURA_DEFAULT_ZONE` | `SAKURACLOUD_DEFAULT_ZONE` | グローバルリソース（ProxyLB 等）呼び出し時のゾーン上書き（デフォルト `is1a`） |
| `SAKURA_API_REQUEST_TIMEOUT` | `SAKURACLOUD_API_REQUEST_TIMEOUT` | API リクエストタイムアウト（秒） |
| `SAKURA_RETRY_MAX` / `SAKURA_RETRY_WAIT_MIN` / `SAKURA_RETRY_WAIT_MAX` | `SAKURACLOUD_RETRY_*` | リトライ回数・待機時間設定 |
| `SAKURA_RATE_LIMIT` | `SAKURACLOUD_RATE_LIMIT`, `SAKURACLOUD_API_REQUEST_RATE_LIMIT` | クライアント側レートリミット（req/sec） |
| `SAKURA_TRACE` | `SAKURACLOUD_TRACE`, `SAKURACLOUD_TRACE_MODE`, `USACLOUD_TRACE` | HTTP / API トレース出力 |
| `SAKURA_CA_CERT` / `SAKURA_CA_CERT_PATH` | — | プライベート CA 証明書（PEM 文字列 / ファイルパス） |

### 2. 本プロジェクト固有のテスト制御環境変数

| 環境変数 | デフォルト | 説明 |
| :--- | :--- | :--- |
| `TESTACC` | *(未設定)* | `1` を設定すると `tests/acceptance` の実 API テストを有効化 |
| `ELB_TEST_REGION` | `is1` | ELB 設置リージョン（`is1`, `tk1`, `anycast`） |
| `ELB_TEST_PLAN` / `ELB_TEST_UPGRADE_PLAN` | `100` / `500` | 初期作成プラン / `ChangePlan` 検証先プラン（CPS） |
| `ELB_TEST_SKIP_PLAN_CHANGE` | `false` | `true` で `ChangePlan` テストをスキップ |
| `ELB_TEST_SERVER0` / `ELB_TEST_SERVER1` / `ELB_TEST_SERVER2` | *(未設定)* | Sorry サーバ / バックエンド実サーバ IPv4（`SAKURACLOUD_PROXYLB_SERVER0..2` もフォールバック対応） |
| `ELB_TEST_CERT_CN` / `ELB_TEST_CERT_PEM` / `ELB_TEST_KEY_PEM` / `ELB_TEST_INTERMEDIATE_PEM` | `elb-test.example.com` | 証明書テスト設定（PEM 未指定時は RSA-2048 自己署名証明書を自動生成） |
| `ELB_TEST_ENABLE_LETSENCRYPT` / `ELB_TEST_LETSENCRYPT_CN` / `ELB_TEST_LETSENCRYPT_ALT` | `false` | Let's Encrypt テスト設定 |
| `ELB_TEST_USE_FAKE` | `false` | `true` で `api/iaas/fake` ドライバを使用 |

---

## 開発コマンド一覧

| コマンド | 説明 |
| :--- | :--- |
| `make fmt` | ソースコードのフォーマットおよびリンターによる自動修正 |
| `make lint` | `golangci-lint` による静的解析・依存境界チェック |
| `make tidy` | `go mod tidy` の実行 |
| `make vulncheck` | `govulncheck` による脆弱性診断 |
| `make test` | `-race` および `internal/service`・`internal/domain` カバレッジ 80% 以上の単体テスト |
| `make testacc` | さくらのクラウド実 API に対するエンハンスドロードバランサ受け入れテスト |
| `make testacc-fake` | `sacloud-sdk-go/api/iaas/fake` を用いた受け入れテストのスモーク実行 |
| `make build` | `bin/sakura-elb-test` CLI バイナリのビルド |
| `make run` | CLI 経由での ELB API テストスイート実行 |
| `make cleanup-elb` | テスト用残留 ELB リソースのドライラン検出 |
| `make release-check` | `GoReleaser v2` 設定ファイルのバリデーション |
| `make release-snapshot` | `GoReleaser` ローカルスナップショットビルド |
| `make license-check` | Go ソースコードの Apache-2.0 ライセンス＆作成者ヘッダー検証 |
| `make license-add` | ライセンスヘッダーの自動付与 |
| `make workflow-check` | GitHub Actions ワークフロー定義の静的検証 |
| `make check` | 同梱カスタムスキル（38 種）のフロントマター・構文検証 |
| `make install-all` | カスタムスキルを Claude / Antigravity 双方へ同期配備 |
| `make self-eval` | `REQUIREMENTS.md` 要件チェックリストの適合率集計・更新 |
| `make clean` | ビルド成果物およびテストキャッシュの削除 |
