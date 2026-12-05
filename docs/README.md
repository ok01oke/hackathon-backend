# フリマサイトの設計資料

## APIの実装・確認状況

- **実装済み**　疎通確認、プロフィール、商品一覧・詳細・出品、購入、DM、AIによる説明文の下書き生成。
- **本番確認（2026-12-05）**　公開アプリで、ログイン、AI下書きの編集・出品、商品閲覧、DMの往復、購入後の表示を確認しました。第三者によるDM閲覧の制限と、通信切断時の説明文の保持も確認済みです。[確認結果と未対応事項](progress.md)

## 資料一覧

| 資料 | ファイル |
|---|---|
| 画面遷移図 | [閲覧用PDF](screen-flow.pdf) · [編集用draw.io](screen-flow.drawio) |
| ワイヤーフレーム | [Figmaで開く](https://www.figma.com/design/K4cTOy6XTXGfI9fLfmzdY0?node-id=2-19) · [AI入力補助のある出品画面](https://www.figma.com/design/K4cTOy6XTXGfI9fLfmzdY0?node-id=2-114) |
| ER図 | [編集用DBML](schema.dbml) · [Figmaの図](https://www.figma.com/design/K4cTOy6XTXGfI9fLfmzdY0?node-id=11-156) |
| テーブル定義書 | [Markdown](table-definitions.md) · [閲覧用PDF](table-definitions.pdf) |
| API仕様書 | [Markdown](api.md) |
| アーキテクチャ設計書 | [Markdown](architecture.md) |

ER図を編集する場合は、schema.dbml の中身を [dbdiagram.io](https://dbdiagram.io/) に貼り付けます。

AI機能は商品説明文の入力補助です。出品者が下書きを確認・編集し、公開時に確定した説明文だけを保存します。商品を探す機能はキーワード検索です。

## 初期版のデモ範囲

- 出品画面の写真欄は「写真URL（任意）」とし、HTTPSの画像URLを1件入力できる。空欄でも公開できる。ワイヤーフレームの「商品写真を追加」に相当するファイルアップロードは後の拡張とする。
- 買い手は商品を探し、必要に応じて購入前にDMで問い合わせる。購入確認画面では商品と価格を確認でき、「購入を確定」ボタンの近くに「このデモでは決済は行いません」と表示する。
- 確定すると購入者・商品・確定価格・日時が記録され、その商品の販売が終了する。商品詳細には購入者本人に「購入済み」、ほかの閲覧者に「売り切れ」と表示する。

設計書とER図は003適用後の定義を示します。001適用済みのDBは002で列を追加し、書き込み側の切り替え後に003で必須化します。適用条件は[アーキテクチャ設計書](architecture.md)を参照してください。販売終了後も既存の会話は利用できます。
