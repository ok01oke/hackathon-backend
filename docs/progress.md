# 開発引き継ぎ（2026-11-26）

Go API の `GET /health` はローカル・Cloud Run ともに確認済み。Vercel 上のページからも応答を読めた。Cloud SQL との疎通は未確認。

## 2026-12-05 の設計更新

001は適用済みとの利用者報告。追加の002と003は独立した一時MySQLで検証した。共有DBへの適用は未実施。プロフィール登録後の復帰、出品の再送、販売終了後の既存DM、DM履歴のページ取得を設計資料に反映した。アプリ機能の実装・動作確認は別途必要。

以下は2026-11-26時点の記録。

## Git と変更ファイル

- ブランチは `main`、HEAD は `9237264 Add sample data endpoint`。`git status --short --branch --untracked-files=all` ではローカルの `origin/main` に対する先行・遅延の表示なし。`git diff --stat` と `git diff --cached --stat` はともに出力なし。
- この作業で編集したのは `docs/README.md`、`docs/api.md`、`docs/architecture.md`。新規作成はこの `docs/progress.md`。Goコードの変更なし。
- この4件と、既存の `docs/schema.dbml`、`docs/screen-flow.drawio`、`docs/screen-flow.pdf`、`docs/table-definitions.md`、`docs/table-definitions.pdf` はすべて未追跡。設計資料の編集前との差分はGitでは比較できない。引き継ぎ時はこの作業ディレクトリを参照する。

## 実装済み

ルートの `main.go` に3つのGETがある。`/health` はGoの応答を返し、`/db-health` はMySQLで `SELECT 1`、`/sample` は `connection_test` テーブルから1件読み取る。後者2つはAPI一覧に未掲載で、`connection_test` は設計上の5テーブルに含まれない。Firebase認証、プロフィール、出品・検索、購入、DM、Gemini連携は未実装。

## 実行したコマンドと確認結果

| 確認先 | 実行内容 | 結果 |
|---|---|---|
| ローカル | `go run .` の起動後、`curl -siS --max-time 3 http://127.0.0.1:8080/health` | 初回はサンドボックスでポートを開けず、許可を得て再実行。HTTP 200、本文 `{"status":"ok"}`。確認後にサーバーを停止。 |
| Cloud Run | `curl -siS --max-time 15 https://hackathon-backend-837697756080.us-central1.run.app/health` | 既存の公開サービスがHTTP 200、本文 `{"status":"ok"}` を返した。今回のデプロイはなし。 |
| CORS | 上記のCloud Run向けcurlに `-H 'Origin: https://hackathon-frontend-seven-beta.vercel.app'` を追加 | HTTP 200。応答の `access-control-allow-origin` は指定したVercelオリジンと一致。 |
| ブラウザ | 利用者がVercelページの開発者コンソールから公開URLの `/health` を `fetch` | 利用者が `200 ok` を確認。ローカルのReact画面コード自体の呼び先は `/sample`。 |
| Go | `go test ./...` | 終了コード0。出力は `[no test files]`。 |

## 合意した仕様と理由

- 写真はHTTPSの画像URLを任意で1件入力し、空欄でも出品できる。デモで先に出品から購入までを通すため、ファイルアップロードは後回し。Figmaの出品画面には「商品写真を追加」が残っている。
- 購入記録の保存で販売終了とする既存設計を採用。実際の支払いと誤解されないよう、購入確認画面の確定ボタン付近に「このデモでは決済は行いません」と表示する仕様を追記した。詳細は [API仕様](api.md) と [設計書](architecture.md) を参照。

## 未確認事項

Cloud Run からのDB接続と `/sample` の実行結果は未確認。この環境では `gcloud` が見つからず、稼働リビジョンとローカルのHEADが一致するかも未確認。認証付き通信のCORSは今後の実装対象で、現状は許可オリジンが固定され、事前確認の `OPTIONS` 処理もない。

## 次にやる作業（1つ）

Cloud Run のDB疎通を次のコマンドで確認する。期待値はHTTP 200と `{"status":"ok","result":1}`。`SELECT 1` なのでテーブル作成前に実行できる。

```sh
curl -siS --max-time 15 https://hackathon-backend-837697756080.us-central1.run.app/db-health
```

## 本番確認結果（2026-12-05）

[公開アプリ](https://hackathon-frontend-seven-beta.vercel.app/)で、以下の動作を確認した。

- テストA・Bがそれぞれログインし、自分のプロフィールを確認できた。
- AがGeminiで商品説明の下書きを生成し、編集して出品できた。Bの商品一覧に商品が表示され、商品詳細で編集後の説明文を読めた。
- Bが商品詳細からDMで質問し、Aが返信できた。第三者のテストCのDM一覧に会話は表示されず、会話URLを直接開いても「会話が見つかりません」と表示された。
- Bが商品を購入し、商品詳細を再読み込みした後も「購入済み」と表示された。
- 通信をオフにして下書きの生成を試すとエラーが表示され、説明欄に手入力した文章は保持された。

## APIエラー処理の未対応事項（2026-12-05）

- **Firebaseのトークン検証** — 検証中のエラーはすべて `401 UNAUTHENTICATED` になる。署名検証用の公開鍵を一時的に取得できない場合も、有効なトークンを持つ利用者に再ログインを促してしまう。無効・期限切れのトークンは401、検証サービスの一時障害は503として扱えるようにすることが課題。[商品・DM等の認証処理](../internal/items/api.go)・[プロフィールの認証処理](../internal/profile/profile.go)
- **Geminiの権限・設定エラー** — API呼び出しがエラーを返すと、一律に `503 AI_DRAFT_UNAVAILABLE` を返す。Cloud Runの実行アカウントの権限不足やモデル名の設定ミスでは、利用者が再試行しても解消しない。手入力を続けられる案内を保ちつつ、一時障害と運用者の対応が必要なエラーを区別することが課題。[下書き生成のエラー処理](../internal/items/draft.go)

既存の自動テストはローカルMySQLを使う統合テストを含めて成功した。Firebaseの公開鍵取得失敗やGeminiの権限・設定ミスを本番で再現する検証は未実施。
