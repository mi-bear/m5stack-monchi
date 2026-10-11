# 0003: 新しい言葉を phrases.json で追加できるようにする

Issue: https://github.com/mi-bear/m5stack-monchi/issues/4

## ゴール

PC につないでいるときに、`phrases.json` を書き換えて言葉を追加し、その言葉だけを録音して使えるようにする。

## phrases.json

リポジトリの直下に置く。

```json
[
  {
    "key": "ohayo",
    "words": "おはよう",
    "reply": "おはようモン!\nきょうもがんばるモン",
    "anim": "handsup"
  }
]
```

| 項目 | 内容 | 制約 |
|---|---|---|
| `key` | テンプレートに保存する ID | 英小文字・数字・`_`、1〜32 文字、重複なし |
| `words` | 話しかける言葉。登録のときに「「words」って」と画面に出る | 1〜10 文字 (吹き出しの 1 行 14 文字のうち、「「」って」の 4 文字を案内文が使うため) |
| `reply` | 返事の文。`\n` で改行する | 3 行まで、1 行 14 文字まで |
| `anim` | 返事のアニメーション | `idle` (立つ)、`handsup` (両手を上げる)、`sleep` (寝る)、`jump` (跳ねる)、`laptop` (パソコン)、`wave` (片手を上げる)、`sit` (座る) |

## コード生成

- `tools/phrasegen` が `phrases.json` を読んで検証し、`internal/dialogue/phrases_gen.go` を書く。
  - TinyGo で JSON を実行時に読むと、`encoding/json` のリフレクションでファームウェアが大きくなる。生成すれば、型の検査もコンパイル時に済む。
- 検証と生成の処理は `internal/phrasefile` に置き、ホストでテストする。
- 生成したファイルが `phrases.json` と合っているかをテストで確かめる。生成し忘れを CI で見つけるため。
- フォントは生成したコードの文字列から作るので、生成の順序が大事になる。`go generate ./internal/dialogue ./assets/font` の順で実行する。

## 登録

- ファームウェアは、テンプレートが 1 件もない言葉があれば、起動時にその言葉だけを録音する。
  - 今の「画面に触れたまま起動すると全部録り直す」は、実機で動かないことがわかったので外す。タッチのチップが、起動時に触れている指を基準として扱い、検出しないため (#3 の作業中に確認)。
  - 全部を録り直したいときは、`assets/templates.bin` を空にする。
- `tools/enroll` は、録音したテンプレートを今の `assets/templates.bin` に追加する。
  - ログにある言葉は、今のテンプレートを置き換える。
  - `phrases.json` にない言葉のテンプレートは取り除く。
  - しきい値は、追加後の全テンプレートから計算し直す。

## 言葉を追加する手順 (README に書く)

1. `phrases.json` に言葉を足す。
2. `go generate ./internal/dialogue ./assets/font`
3. `tinygo flash -target esp32s3-generic ./firmware` (新しい言葉だけの登録モードで起動する)
4. ターミナルで `tinygo monitor | tee enroll.log` を実行し、画面の指示に従って録音する。
5. `go run ./tools/enroll -in enroll.log`
6. `tinygo flash -target esp32s3-generic ./firmware`

## 実装の順序

1. `internal/phrasefile` (読み込み・検証・生成) とテスト。
2. `tools/phrasegen`、`phrases.json`、生成した `phrases_gen.go`。今の 8 語をそのまま移す。
3. `voice.TemplateSet.Keys` と、ファームウェアの「足りない言葉だけ録音」。
4. `tools/enroll` の追加・置き換え・取り除き。
5. README の更新と、実機での確認。
