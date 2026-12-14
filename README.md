# m5stack-monchi

M5Stack CoreS3-Lite で、Codex のペット「ラベンダーモンチ」と声で簡単な会話をするファームウェア。TinyGo で書いている。

- 画面をタッチして話しかけると、モンチがアニメーションと吹き出しで返事をする。
- WiFi と OpenAI の API キーを設定すると、話した声を OpenAI で文字起こしし、ChatGPT が作った短い返事を出す。設定していないときや、WiFi につながらないときは、決まった相づちを返す。
- 本体を傾けると、モンチが寝たり歩いたりする (「4. 傾ける」)。

## 必要なもの

- M5Stack CoreS3-Lite (CoreS3 でも同じ構成で動く想定。未確認)
- ESP32-S3 の Quad PSRAM のドライバーを足した TinyGo。WiFi と TLS がヒープを使うので、画面と録音のバッファを PSRAM に置く。ドライバーは TinyGo にまだ入っていないので、フォーク (`mi-bear/tinygo` のブランチ `esp32s3-quad-psram-sync`。v0.45.0 より後の開発ブランチを、コミット `d10d5bf3` まで取り込んである) をソースからビルドして使う (`plans/0010-chatgpt.md` の「PSRAM と TinyGo への変更」)。WiFi を使わないなら、TinyGo 0.45.0 だけでよい
- Go 1.26.3 以上 (`tinygo.org/x/espradio` が必要とする版)
- OpenAI の API キー (返事に ChatGPT を使うとき)

## 使い方

### 1. 書き込む

CoreS3 を USB で PC につなぎ、ファームウェアを書き込む。WiFi と API キーは、ビルドするときに `-ldflags` で渡す。

```sh
tinygo flash -target ./targets/cores3-psram.json \
  -ldflags="-X 'main.ssid=SSID' -X 'main.password=PASSWORD' -X 'main.apiKey=sk-...'" \
  ./firmware
```

- `targets/cores3-psram.json` は、CoreS3 の 8 MB の Quad PSRAM を使う設定。Quad PSRAM のドライバーが入った TinyGo が必要。
- WiFi は 3 つまで渡せる。`main.ssid` と `main.password` がふだん使う WiFi で、外で使うスマホのテザリングなどは `main.ssid2` と `main.password2`、`main.ssid3` と `main.password3` で渡す。起動すると 1 → 2 → 3 の順につなぎ、最初につながったものを使う。
- SSID に `'` が入っていると、`-ldflags` の区切りが崩れる。
- CoreS3 がつながるのは 2.4 GHz の WiFi だけ。iPhone のインターネット共有では「互換性を優先」をオンにする。
- API キーを渡さないとき、WiFi の値を渡さないときは、インターネットにつながず、相づちだけを返す。この場合は `-target esp32s3-generic` でも動く。

**API キーの扱い**: キーはファームウェアに平文で入る。キー入りのファームウェアのファイルは人に渡さない。シェルの履歴にも残るので、このためだけのプロジェクトを作ってそのキーを使い、プロジェクトに月の支出の上限 (hard spend limit) を付ける。支出通知 (spend alert) はメールで知らせるだけで、API のリクエストは止めない ([OpenAI のドキュメント](https://developers.openai.com/api/docs/guides/terraform/rate-limits-and-spend))。本体をなくしたときやキーが漏れたときは、OpenAI のダッシュボードでキーを無効にし、新しいキーで書き込み直す。

### 2. つなぐ

起動すると、吹き出しに「つないでるモン…」と出て、WiFi につないで時刻を合わせる。全部の WiFi を 3 周試してもつながらないときは、つながらないまま起動する。そのあとは、話しかけたときに 1 分に 1 回まで、つなぎ直す。WiFi が切れたときも、次に話しかけたときにつなぎ直す。

シリアルには、WiFi ごとに結果が出る。WiFi は SSID ではなく番号で出す。

```
chat: network <番号> failed after <ミリ秒> ms: <エラー>
chat: joined network <番号> after <ミリ秒> ms
```

### 3. 話しかける

「タッチしてはなしかけてモン」と出ているときに画面をタッチし、吹き出しが「きいてるモン…」に変わってから 5 秒以内に話す。話し終わって 0.6 秒たつと録音が終わる。1 回に録音できるのは約 2.5 秒。

録音した声は WAV にして OpenAI の文字起こし (`gpt-transcribe`) に送り、聞き取った文を返事の生成 (`gpt-6-luna`) に送る。返事が出るまで、話し終わってから約 4 秒かかる。

- **送られるもの**: 話した声と、聞き取った文は OpenAI に送られる。返事の生成には `store: false` を付けている。
- **返事の表示**: 返事は、フォントにある文字 (ひらがな、カタカナ、一部の記号、ASCII) だけを残し、14 文字で折り返して 3 行までにする。何も残らなかったときは相づちを返す。
- **返事の動き**: 返事に合う動きを、ChatGPT が下の 8 つから選ぶ。返事に「かんぱ」が入っていると、必ずジョッキを上げる。

  | 番号 | 動き | 場面 |
  |---|---|---|
  | 1 | 両手を上げる | どれにも合わないとき |
  | 2 | 寝る | 眠いとき、疲れたとき、おやすみ |
  | 3 | ジャンプする | うれしいとき、お祝い、応援 |
  | 4 | パソコンを使う | 仕事、勉強、調べもの |
  | 5 | 手をふる | あいさつ、お別れ |
  | 6 | 座る | なぐさめるとき、のんびりした話 |
  | 8 | ジョッキを上げる | 乾杯 |
  | 9 | ビールを飲む | のどが渇いたとき、飲み物や食べ物の話 |

- **失敗したとき**: WiFi につながっていないとき、文字起こしか返事の生成が失敗したときは、相づちを返す。

シリアルには、録音ごとに次の行が出力される。聞き取った文と返事の中身は出さない。

```
record: samples <録音したサンプル数> peak rms <最大の音量> min <最小値> max <最大値> threshold <MinSpeechRMS>
chat: transcribe status <HTTP ステータス> took <ミリ秒> ms, received <バイト数> bytes, clean close <true|false>
chat: heard <文字数> chars
chat: reply status <HTTP ステータス> took <ミリ秒> ms, received <バイト数> bytes, clean close <true|false>
chat: reply <返事の文字数> chars, shown <表示した文字数> anim <動きの番号>
```

`-tags monchi_chatlog` を付けてビルドすると、聞き取った文と返事の全文もシリアルに出る。このときのログには話した内容が入るので、人に渡す前に確かめる。

### 4. 傾ける

本体の向きで、モンチの動きが変わる。向きは内蔵の加速度センサー (BMI270) で調べる。

| 本体の向き | モンチ | タッチ |
|---|---|---|
| 立てて水平 | 立っている | 会話する |
| 画面を上 (または下) に向けて置く | 枕で寝る | 反応しない |
| 立てて右に 20° 以上傾ける | 右に歩く | 反応しない |
| 立てて左に 20° 以上傾ける | 左に歩く | 反応しない |

- 同じ向きが 0.2 秒続くと、動きが変わる。
- 歩いて画面の端に着くと、その場で足踏みする。水平に戻すと、その位置で立ち止まる。
- 会話している間 (録音中と返事の表示中) は、傾けても動きは変わらない。
- 加速度センサーが起動できなかったときは、シリアルに `imu: <エラー>` を出し、ずっと立っている状態で会話だけできる。

向きが変わるたびに、シリアルに次の 1 行が出力される。`<向き>` は 0 が立てて水平、1 が置いた状態、2 が左、3 が右。

```
pose: <向き> accel: <X> <Y> <Z>
```

## アセットの作り直し

| 対象 | コマンド | 入力 |
|---|---|---|
| スプライト (`assets/sprites.bin`) | `go run ./tools/spritegen` | `assets/source/spritesheet.png` (Codex v2 ペットのアトラス)、`assets/source/beer-cheers-v2.png`、`assets/source/beer-drink-v2.png` (どちらも 192x208 のコマが横に 8 つ) |
| フォント (`assets/font/rounded18.go`) | `go generate ./assets/font` | `internal/dialogue` の全文字列、返事に使えるかなと記号 (`dialogue.ShowableRunes`)、`assets/source/fonts/MPLUSRounded1c-Medium.ttf` |

`internal/dialogue` の文字列を変えたら、フォントを作り直す。フォントには、決まった文字列の文字と、すべてのひらがなとカタカナ、返事に使える記号が入っている。漢字は入っていない。

スプライトは 256 色のパレットと PackBits で圧縮している。ESP32-S3 の ROM は、読み出し専用データが約 1 MiB を超えるファームウェアを起動しない (`Invalid image block, can't boot.`) ため。`go test ./test/...` は `assets/sprites.bin` が 640 KiB を超えると失敗する。

## テスト

```sh
go test ./test/...
```

`internal/voice`、`internal/dialogue`、`internal/screentext`、`internal/sprite`、`internal/spriteconv`、`internal/bubble`、`internal/tilt`、`internal/openai`、`internal/httpbody` はホストの Go でテストする。OpenAI の API には接続しない。`internal/cores3`、`internal/connect`、`firmware` は `tinygo` ビルドタグ付きで、実機でのみ動作を確認できる。

## 構成

| パス | 内容 |
|---|---|
| `firmware/` | ファームウェアの `main` パッケージ。本体の向きに合わせた動き、待機・録音・返事の状態遷移、OpenAI への送信 |
| `internal/connect/` | WiFi への接続、NTP での時刻合わせ、TLS の設定 |
| `internal/openai/` | 文字起こしと返事の生成のリクエストの組み立てと、応答からの文の取り出し |
| `internal/httpbody/` | HTTP の応答を最後まで受け取れたかの判定 |
| `internal/cores3/` | CoreS3 の電源 (AXP2101)、IO エキスパンダ (AW9523)、液晶 (ILI9342C)、タッチ (FT6336U)、マイク (ES7210)、加速度センサー (BMI270) |
| `internal/tilt/` | 加速度から本体の向きを判定する |
| `internal/voice/` | 発話区間の検出と録音 |
| `internal/dialogue/` | 画面に出す文字列、相づち、返事の生成の指示、表示できる文字 |
| `internal/screentext/` | 吹き出しに入る文字数と行数、返事を吹き出しに収める処理 |
| `internal/sprite/` | 使うアニメーションとフレームの位置 |
| `internal/bubble/` | 吹き出しの描画 |
| `internal/spriteconv/`, `tools/` | ホストで動く変換ツール |
| `assets/` | 埋め込むスプライトとフォント |
| `targets/` | Quad PSRAM を使う TinyGo のターゲット |
| `experiments/httpscheck/` | CoreS3 から api.openai.com に HTTPS でつながるかを確かめるプログラム |
| `plans/` | 実装プラン |

## ライセンス

- 次の項目と、`assets/source/` の絵 (`spritesheet.png`、`beer-cheers-v2.png`、`beer-drink-v2.png`) と、それから作った `assets/sprites.bin`、動いている様子の `docs/m5stack-monchi-demo.gif` を除くファイルは MIT License (`LICENSE`)。
- `assets/source/fonts/MPLUSRounded1c-Medium.ttf` と、それから生成した `assets/font/rounded18.go` は SIL Open Font License 1.1 (`assets/source/fonts/OFL.txt`)。
- `internal/cores3/bmi270_config.bin` は Bosch Sensortec の [BMI270_SensorAPI](https://github.com/boschsensortec/BMI270_SensorAPI) v2.86.1 の `bmi270_config_file` で、BSD-3-Clause (`internal/cores3/LICENSE.bmi270`)。
