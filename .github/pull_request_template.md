## 📝 概要 / Summary
<!-- このPRの目的や変更内容について簡潔に記述してください。 -->


## 🔗 関連する Issue / Related Issues
- #<!-- Issue番号を記載してください -->

## 📦 変更カテゴリ / Change Category
<!-- 該当するカテゴリにチェックを入れてください。 -->
- [ ] CLI (`cmd/sakura-elb-test`)
- [ ] ELB API テストランナー / 管理 (`internal/service`)
- [ ] SDK クライアント / 認証 (`internal/client`)
- [ ] 設定 / ドメイン (`internal/domain`)
- [ ] 証明書ユーティリティ (`internal/certutil`)
- [ ] 受け入れテスト (`tests/acceptance`)
- [ ] CI / CD (GitHub Actions / GoReleaser / tagpr)
- [ ] AI スキル (`.claude/skills`, `.agents/skills`)
- [ ] ドキュメント / テンプレート
- [ ] その他

## 🛠️ 変更内容 / Changes
<!-- どのような変更を加えたかを箇条書きで記載してください。 -->
-

## 🧪 検証チェックリスト / Verification Checklist
<!-- 実施した検証にチェックを入れてください。 -->
- [ ] `make lint` が 0 issues で成功することを確認した
- [ ] `make test` が全テスト PASS（カバレッジ 80% 以上）で成功することを確認した
- [ ] `make testacc-fake` が全スイート PASS することを確認した
- [ ] `make build` が正常に完了することを確認した
- [ ] `make license-check` でライセンスヘッダーが適切であることを確認した
- [ ] `make vulncheck` で脆弱性がないことを確認した
- [ ] AI スキル 変更時: `make check` で文法・フロントマターエラーがないことを確認した

## 🚨 注意事項・懸念点 / Notes & Concerns
<!-- 破壊的変更、互換性の懸念、パフォーマンスへの影響などがあれば記述してください。 -->
-
