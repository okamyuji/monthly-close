# monthly-close

月次売上の集計をAIにSQLで書かせ、渡す仕様の詳しさによって答えがどう変わるかを測る実験です。同じSQLをローカル環境のfakesnowと本物のSnowflakeの両方で動かし、答えの分かっているデータで採点します。

## 必要なもの

- Go、Docker、Claude Code（SQLを書かせるときだけ使います）
- Snowflakeのアカウント（本物で採点するときだけ使います）

## ローカル環境で動かす

```bash
make verify
```

fakesnowの起動、テスト、TLA+の仕様の検証、保存済みのSQLの採点を順に行い、最後にfakesnowを止めます。この手順はSnowflakeのアカウントがなくても動きます。

## 測り直す

| コマンド | 行うこと | 結果 |
|---|---|---|
| `go run ./cmd/mc generate -reps 10` | AIにSQLを書かせる。途中で止まっても続きから再開する | `data/sql.json` |
| `go run ./cmd/mc run -target snowflake` | 小さなデータで採点する。`local`も選べる | `data/result-*.json` |
| `go run ./cmd/mc scale -target snowflake -rows 100000000` | 本物で正解したSQLを大きなデータで測る。`local`も選べる | `data/scale-*.json` |
| `go run ./cmd/mc report` | 両方の環境の結果を表にまとめる | `data/report.md` |

ローカル環境で動かす前に`make up`でfakesnowを起動します。`generate`はClaude Codeを、`snowflake`を指定した測定はSnowflakeのクレジットを使います。

`data/sql.json`がすでにあると、`generate`は足りない分だけを書かせます。最初から作り直すときは、このファイルを別の場所へ移してください。`scale`が途中で止まった場合は、測れた分だけが`data/scale-*.partial.json`に残ります。1件も測れずに止まった場合は前の途中結果をそのまま残し、1件でも測れた場合は置き換えます。

同じ接続先に対して`run`、`scale`、`make test`を同時に動かさないでください。同じスキーマを作り直すので、先に動かした方の結果が誤ったまま保存されることがあります。

テストは`make test`で実行してください。`go test ./...`を直接使うと、fakesnowのデータベースを同時に作ろうとして失敗することがあります。

## 結果の読み方

AIに渡した仕様の段階を「条件」と呼びます。渡す文は`experiment/`にあります。

| 条件 | 渡すもの |
|---|---|
| 1 | 表の説明と依頼 |
| 2 | 条件1と定義の下書き |
| 3 | 条件1と抜けを直した定義 |
| 4 | 条件3とTLA+の仕様 |

`data/report.md`の「ローカルでの打ち切りの予測」は、結合後の行数が入力の10倍を超えたSQLを「本物で打ち切り」と予測した結果です。fakesnowは`INSERT`と`MERGE`の結合後の行数を返さないので、取り込みの依頼は未計測になります。

採点用のデータでは再送が元と同じ内容で届きます。同じイベントが違う金額で届き直す場合は試していません。条件1の正解46件のうち26件と条件2の正解31件のうち1件は最後に届いた行を使うSQLなので、金額が違う再送が締める前に届くデータでは不正解になります。

本物のセッションには新しいアカウントの初期設定と同じ時差（`America/Los_Angeles`）を指定します。この値が変われば時差に関わる分類も変わります。`internal/warehouse/warehouse.go`の値を`Asia/Tokyo`に変えて同じSQLを採点した結果が`data/result-snowflake-tokyo.json`です。

`data/carry/`には繰越の依頼を試した36件のSQLと採点の結果があります。`data/active90-by-hand-*.json`は、同じ依頼に答える2通りのSQLを手で書いて比べた記録です。

## Snowflakeに鍵ペア認証で接続する

接続には[鍵ペア認証](https://docs.snowflake.com/en/user-guide/key-pair-auth)を使います。秘密鍵はローカル環境に置き、公開鍵だけをSnowflakeに登録する方式です。プログラムにパスワードを渡す必要はありません。

`<...>`の部分は自分の値に置き換えてください。秘密鍵、アカウント識別子、利用者名はこのリポジトリに書かないでください。

### 鍵を作る

```bash
mkdir -p ~/.snowflake && chmod 700 ~/.snowflake
openssl genrsa 2048 | openssl pkcs8 -topk8 -inform PEM -out ~/.snowflake/monthly_close.p8 -nocrypt
chmod 600 ~/.snowflake/monthly_close.p8
openssl rsa -in ~/.snowflake/monthly_close.p8 -pubout | grep -v -- '-----' | tr -d '\n'
```

最後のコマンドが表示する1行が公開鍵です。`monthly_close.p8`は秘密鍵なので、SQL画面やチャットには貼らないでください。`-nocrypt`で作る秘密鍵は暗号化されません。ファイルを読める人は誰でも接続できるため、権限を600にしておきます。

### Snowflakeに登録する

SnowsightのSQL画面に貼り、`<利用者名>`と`<公開鍵>`を置き換えてから「Run all」で全文を実行します。

```sql
USE ROLE ACCOUNTADMIN;

CREATE RESOURCE MONITOR monthly_close_rm WITH
  CREDIT_QUOTA = 10 FREQUENCY = NEVER START_TIMESTAMP = IMMEDIATELY
  TRIGGERS ON 80 PERCENT DO NOTIFY ON 100 PERCENT DO SUSPEND_IMMEDIATE;

CREATE WAREHOUSE monthly_close_wh
  WAREHOUSE_TYPE = STANDARD WAREHOUSE_SIZE = XSMALL
  AUTO_SUSPEND = 60 AUTO_RESUME = TRUE INITIALLY_SUSPENDED = TRUE
  RESOURCE_MONITOR = monthly_close_rm;

CREATE DATABASE monthly_close;
CREATE ROLE monthly_close_role;
GRANT USAGE ON WAREHOUSE monthly_close_wh TO ROLE monthly_close_role;
GRANT OWNERSHIP ON DATABASE monthly_close TO ROLE monthly_close_role;
GRANT MONITOR USAGE ON ACCOUNT TO ROLE monthly_close_role;
GRANT ROLE monthly_close_role TO ROLE SYSADMIN;

CREATE USER <利用者名> TYPE = SERVICE
  DEFAULT_ROLE = monthly_close_role DEFAULT_WAREHOUSE = monthly_close_wh
  RSA_PUBLIC_KEY = '<公開鍵>';
GRANT ROLE monthly_close_role TO USER <利用者名>;

SELECT CURRENT_ORGANIZATION_NAME() || '-' || CURRENT_ACCOUNT_NAME() AS account;
```

この利用者が操作できるデータベースは`monthly_close`だけです。`MONITOR USAGE`を与えているので、アカウント全体のデータベースとウェアハウスの使用量も見られます。検証専用ではないアカウントで使うときは、見られてよい範囲かを先に確かめてください。ウェアハウスの使用量が10クレジットに達すると、リソースモニターが停止させます。`WAREHOUSE_TYPE`を省くとAdaptive型で作られることがあり、測定の条件がそろわなくなるので、標準型を明記しています。

### 接続先を設定する

`~/.snowflake/connections.toml`に次の内容を書きます。`account`には先ほどのSQLの最後に表示された値を入れます。

```toml
[monthly_close]
account = "<組織名>-<アカウント名>"
user = "<利用者名>"
authenticator = "SNOWFLAKE_JWT"
private_key_file = "<ホームディレクトリの絶対パス>/.snowflake/monthly_close.p8"
role = "MONTHLY_CLOSE_ROLE"
warehouse = "MONTHLY_CLOSE_WH"
database = "MONTHLY_CLOSE"
```

```bash
chmod 600 ~/.snowflake/connections.toml
```

### 接続を確かめる

```bash
make verify-snowflake
```

本物のSnowflakeで結合テストと採点を行うので、クレジットを使います。`JWT token is invalid`と表示されたら、`account`と`user`の値、公開鍵を登録したSQLが最後まで実行されたかを確かめてください。

### 鍵を交換する

新しい鍵は別のファイル名で作ります。同じ名前で作ると使用中の秘密鍵が上書きされ、接続できなくなります。

```bash
openssl genrsa 2048 | openssl pkcs8 -topk8 -inform PEM -out ~/.snowflake/monthly_close_2.p8 -nocrypt
chmod 600 ~/.snowflake/monthly_close_2.p8
openssl rsa -in ~/.snowflake/monthly_close_2.p8 -pubout | grep -v -- '-----' | tr -d '\n'
```

表示された公開鍵を、空いている`RSA_PUBLIC_KEY_2`に登録します。

```sql
ALTER USER <利用者名> SET RSA_PUBLIC_KEY_2 = '<新しい公開鍵>';
```

`connections.toml`の`private_key_file`を新しい鍵に変え、`make verify-snowflake`で接続を確かめてください。接続できたら古い公開鍵を外します。

```sql
ALTER USER <利用者名> UNSET RSA_PUBLIC_KEY;
```

次に交換するときは、ファイル名の`_2`と`RSA_PUBLIC_KEY`の`_2`の有無を入れ替えます。

秘密鍵が漏れた疑いがあるときは、先に古い公開鍵を外します。

### 識別子が混ざっていないか確かめる

```bash
make check-identifiers
```

`connections.toml`の`account`と`user`を読み、gitが追跡するファイルかコミットの履歴に同じ文字列があれば失敗します。設定やgitを読めないときも失敗します。
