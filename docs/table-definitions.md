# フリマサイト テーブル定義書

[対応するER図](https://www.figma.com/design/K4cTOy6XTXGfI9fLfmzdY0?node-id=11-156)

Cloud SQL for MySQLを使用する。ログインはFirebase Authenticationのメールアドレス＋パスワード認証を利用し、MySQLにはユーザーの表示名とFirebase UIDを保存する。

## 共通仕様

- 文字セットは `utf8mb4`。主キーは `BIGINT UNSIGNED AUTO_INCREMENT` とし、対応する外部キーも同じ型にする。
- 日時はすべてUTCで保存する。日時列はGoから設定し、DBのデフォルト値は設定しない。
- 金額は円単位の整数とし、出品価格と購入価格は1円以上。
- 必須の文字列はGo側で空文字・空白のみの入力を拒否する。
- 外部キーは `ON DELETE RESTRICT ON UPDATE RESTRICT` とし、参照されている行の削除やID変更を防ぐ。
- PKは主キー、FKは外部キー、UQは一意制約を表す。既定値なしの必須列は保存時に値を渡す。自動採番のIDはMySQLが設定する。

## 1. users — ユーザー

1行がフリマサイトの1ユーザーを表す。

| 列名 | 型 | NULL | 既定値 | キー・制約 | 用途 |
|---|---|---|---|---|---|
| id | BIGINT UNSIGNED | 不可 | 自動採番 | PK | アプリ内のユーザーID |
| firebase_uid | VARCHAR(128) | 不可 | なし | UQ、大小文字を区別 | 検証済みのFirebase IDトークンとユーザー行を対応付ける |
| display_name | VARCHAR(50) | 不可 | なし | 1〜50文字 | 商品詳細やDMに表示する名前 |
| created_at | DATETIME | 不可 | なし | UTC | アプリ内ユーザーの登録日時 |

Firebase認証後にプロフィールを登録する。同じUIDで登録が再試行された場合は、既存のユーザー行を使う。

## 2. items — 出品商品

1行が1点の出品を表す。

| 列名 | 型 | NULL | 既定値 | キー・制約 | 用途 |
|---|---|---|---|---|---|
| id | BIGINT UNSIGNED | 不可 | 自動採番 | PK | 商品ID |
| client_request_id | CHAR(36) | 不可 | なし | seller_idとの複合UQ | 出品操作のUUID。ASCII、ascii_bin |
| seller_id | BIGINT UNSIGNED | 不可 | なし | FK → users.id | 出品者 |
| title | VARCHAR(100) | 不可 | なし | 1〜100文字 | 商品名 |
| description | TEXT | 不可 | なし | 1〜2,000文字 | 商品説明 |
| price_yen | INT UNSIGNED | 不可 | なし | CHECK (price_yen > 0) | 出品価格（円） |
| image_url | VARCHAR(2048) | 可 | NULL | 任意、1枚 | 商品写真のURL |
| created_at | DATETIME | 不可 | なし | UTC | 出品日時 |

002適用時は移行用にNULLを許容する。003で既存行を補完して必須化する。新規出品はUUIDv4を使い、同じ出品者の同じ操作を1行に保つ。

写真は任意・1枚とする。写真なしはNULLで表す。商品一覧は作成日時の降順、同時刻の場合はIDの降順を想定する。

## 3. purchases — 購入記録

1行が確定した1件の購入を表す。

| 列名 | 型 | NULL | 既定値 | キー・制約 | 用途 |
|---|---|---|---|---|---|
| id | BIGINT UNSIGNED | 不可 | 自動採番 | PK | 購入ID |
| item_id | BIGINT UNSIGNED | 不可 | なし | FK → items.id、UQ | 購入された商品。商品につき購入は最大1件 |
| buyer_id | BIGINT UNSIGNED | 不可 | なし | FK → users.id | 購入者 |
| price_yen | INT UNSIGNED | 不可 | なし | CHECK (price_yen > 0) | 購入確定時の価格（円） |
| purchased_at | DATETIME | 不可 | なし | UTC | 購入確定日時 |

購入者はGoが認証情報から特定する。自分の商品はGoで購入を拒否する。購入価格は購入処理でDBの商品価格から取得し、購入記録を保存する。別ユーザーが同時に確定した場合、商品IDの一意制約で購入は最大1件となる。

購入記録が存在する商品は販売終了と判定する。購入者本人には「購入済み」、ほかの閲覧者には「売り切れ」を表示する。

## 4. conversations — DMの会話

1行が、1つの商品について問い合わせたユーザーと出品者の会話を表す。

| 列名 | 型 | NULL | 既定値 | キー・制約 | 用途 |
|---|---|---|---|---|---|
| id | BIGINT UNSIGNED | 不可 | 自動採番 | PK | 会話ID |
| item_id | BIGINT UNSIGNED | 不可 | なし | FK → items.id、複合UQの一部 | 問い合わせ対象の商品 |
| buyer_id | BIGINT UNSIGNED | 不可 | なし | FK → users.id、複合UQの一部 | 問い合わせたユーザー。購入前でも利用可能 |
| created_at | DATETIME | 不可 | なし | UTC | 最初のメッセージ送信時刻 |

`UNIQUE (item_id, buyer_id)` により、同じユーザーが同じ商品に問い合わせたら既存の会話を再利用する。相手となる出品者は `items.seller_id` から取得する。新規会話は販売中のみ作成し、既存会話は売り切れ後も読み書きできる。新規会話と最初のメッセージは同じトランザクションで保存する。

## 5. messages — DMのメッセージ

1行が1通のメッセージを表す。

| 列名 | 型 | NULL | 既定値 | キー・制約 | 用途 |
|---|---|---|---|---|---|
| id | BIGINT UNSIGNED | 不可 | 自動採番 | PK | メッセージID |
| conversation_id | BIGINT UNSIGNED | 不可 | なし | FK → conversations.id | 所属する会話 |
| sender_id | BIGINT UNSIGNED | 不可 | なし | FK → users.id | 送信者 |
| body | TEXT | 不可 | なし | 1〜1,000文字 | 本文 |
| created_at | DATETIME | 不可 | なし | UTC | 送信日時 |

送信者はGoが認証情報から特定し、閲覧・送信の前に会話の当事者か確認する。会話画面では作成日時の昇順、同時刻の場合はIDの昇順。会話一覧の最新メッセージは逆順の先頭1件を取得する。

## 初期のインデックス

| テーブル | 列 | 種別 | 主な用途 |
|---|---|---|---|
| users | firebase_uid | UNIQUE | ログイン中のユーザーを検索 |
| items | seller_id, client_request_id | UNIQUE | 出品の再送を識別 |
| items | created_at, id | INDEX | 商品一覧の取得 |
| purchases | item_id | UNIQUE | 二重購入の防止と販売状況の照会 |
| conversations | item_id, buyer_id | UNIQUE | 同じ商品の同じ会話を検索 |
| messages | conversation_id, created_at, id | INDEX | 会話の履歴と最新メッセージの取得 |

主キーと外部キーのための索引も必要となる。同じ検索を満たす索引が既にあれば共用する。

## 初期版の範囲

- AIで作った下書きは出品フォームで確認・編集する。公開時に確定した説明文を items.description に保存する。
- 商品やアカウントの削除・公開停止を提供する場合は、購入履歴とDMに表示する情報を決めてから追加する。
- IDのMySQL自動採番、文字数上限、写真のURL長は今回の実装案として設定した。
