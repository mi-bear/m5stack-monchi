# m5stack-monchi

M5Stack CoreS3-Lite で、Codex のペット「ラベンダーモンチ」と声で簡単な会話をするファームウェア。TinyGo で書いている。

- 画面をタッチして話しかけると、登録した言葉を聞き分けて、モンチがアニメーションと吹き出しで返事をする。
- インターネットには接続しない。音声の照合は CoreS3 の上で MFCC と DTW で行う。
- 登録していない言葉や聞き取れなかったときは、相づちを返す。
- 本体を傾けると、モンチが寝たり歩いたりする (「4. 傾ける」)。

話しかけられる言葉と返事は `phrases.json` にある。

## 必要なもの

- M5Stack CoreS3-Lite (CoreS3 でも同じ構成で動く想定。未確認)
- TinyGo 0.43.0 以上 (ESP32-S3 の I2S 受信に必要)
- Go 1.25〜1.27 (TinyGo 0.43.0 が対応している範囲)

## 使い方

### 1. 言葉を追加する

言葉は `phrases.json` に 1 つずつ書く。

```json
{
  "key": "oyatsu",
  "words": "おやつたべよう",
  "reply": "やったー!\nプリンがいいモン",
  "anim": "jump"
}
```

| 項目 | 内容 | 決まり |
|---|---|---|
| `key` | 登録した声と言葉を結びつける ID | 英小文字・数字・`_` で 32 文字まで。ほかの言葉と同じにしない |
| `words` | 話しかける言葉。登録のときに画面に出る | 1 行で 10 文字まで |
| `reply` | モンチの返事。`\n` で改行する | 3 行まで、1 行 14 文字まで |
| `anim` | 返事のときのモンチの動き | 下の表から選ぶ |

| `anim` | 動き |
|---|---|
| `idle` | 立っている |
| `handsup` | 両手を上げる |
| `sleep` | 枕で寝る |
| `jump` | バンザイして跳ねる |
| `laptop` | パソコンで作業する |
| `wave` | 片手を上げる |
| `sit` | 座っている |
| `walk` | 左を向いて歩く (その場で足踏み) |
| `cheers` | ビールのジョッキを掲げて乾杯する |
| `drink` | ビールをごくごく飲む |

声の照合は言い方ごとに行う。いくつかの言い方に同じ返事をさせるときは、言い方ごとに `key` を分けて項目を足し、`reply` と `anim` をそろえる (例: `kanpai`、`kanpaai`、`cheers`)。

書き換えたら、Go のコードとフォントを作り直す。決まりに合わない項目があると、ここでエラーになる。

```sh
go generate ./internal/dialogue ./assets/font
```

そのあと、次の「2. 声を登録する」で、追加した言葉の声を登録する。

### 2. 声を登録する

ファームウェアは、声が登録されていない言葉があると、その言葉だけを録音する登録モードで起動する。TinyGo の ESP32-S3 実装にはフラッシュへの書き込みがないため、登録した声は PC に送って `assets/templates.bin` に足し、ファームウェアに埋め込む。

1. CoreS3 を USB で PC につなぎ、ファームウェアを書き込む。

   ```sh
   tinygo flash -target esp32s3-generic ./firmware
   ```

2. 書き込みが終わったら、ターミナルでシリアル出力をファイルに保存する。登録モードは画面がタッチされるまで待つので、書き込みのあとに始めても録音は失われない。

   ```sh
   tinygo monitor | tee enroll.log
   ```

   `tinygo monitor` は端末が必要なので、ターミナルのアプリから実行する。CoreS3 をリセットすると USB の接続が切れて、保存も止まる。

3. 画面の指示に従い、タッチしてから言葉を話す。1 つの言葉につき 3 回録音する。「とうろくおわりモン!」と出たら `Ctrl-C` で `tinygo monitor` を止める。
4. ログの声を `assets/templates.bin` に足す。ログにある言葉は前の声と置き換わり、`phrases.json` から消した言葉の声は取り除かれる。言葉ごとの録音回数と、照合のしきい値が表示される。

   ```sh
   go run ./tools/enroll -in enroll.log
   ```

5. もう一度ファームウェアを書き込む。

   ```sh
   tinygo flash -target esp32s3-generic ./firmware
   ```

リポジトリの `assets/templates.bin` には登録済みの声が入っている。全部の言葉を自分の声で録り直すときは、`assets/templates.bin` を空にしてから 1. の手順を行う。

```sh
printf 'MTPL\0\0\0\0\0\0' > assets/templates.bin
```

画面に触れたまま起動しても登録モードにはならない。タッチのチップが、起動したときに触れている指を基準として扱い、検出しないため。

### 3. 話しかける

「タッチしてはなしかけてモン」と出ているときに画面をタッチし、吹き出しが「きいてるモン…」に変わってから 5 秒以内に、登録した言葉を話す。話し終わって 0.6 秒たつと照合が始まる。1 回に録音できるのは約 2.5 秒。

シリアルには、録音ごとに次の 2 行が出力される。聞き分けがうまくいかないときの調整に使う。

```
record: samples <録音したサンプル数> peak rms <最大の音量> min <最小値> max <最大値> threshold <MinSpeechRMS>
match: <key> distance: <距離> accepted: <true/false>
```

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
| 言葉 (`internal/dialogue/phrases_gen.go`) | `go generate ./internal/dialogue` | `phrases.json` |
| フォント (`assets/font/rounded18.go`) | `go generate ./assets/font` | `internal/dialogue` の全文字列と `assets/source/fonts/MPLUSRounded1c-Medium.ttf` |

`phrases.json` や `internal/dialogue` の文字列を変えたら、言葉、フォントの順に作り直す。フォントには画面に出る文字だけが入っている。`go test ./test/...` は、`phrases_gen.go` が `phrases.json` と合っていないと失敗する。

スプライトは 256 色のパレットと PackBits で圧縮している。ESP32-S3 の ROM は、読み出し専用データが約 1 MiB を超えるファームウェアを起動しない (`Invalid image block, can't boot.`) ため。`go test ./test/...` は `assets/sprites.bin` が 640 KiB を超えると失敗する。

## テスト

```sh
go test ./test/...
```

`internal/voice`、`internal/dialogue`、`internal/phrasefile`、`internal/screentext`、`internal/sprite`、`internal/spriteconv`、`internal/bubble`、`internal/tilt` はホストの Go でテストする。`internal/cores3` と `firmware` は `tinygo` ビルドタグ付きで、実機でのみ動作を確認できる。

## 構成

| パス | 内容 |
|---|---|
| `firmware/` | ファームウェアの `main` パッケージ。本体の向きに合わせた動き、待機・録音・照合・返事の状態遷移と登録モード |
| `internal/cores3/` | CoreS3 の電源 (AXP2101)、IO エキスパンダ (AW9523)、液晶 (ILI9342C)、タッチ (FT6336U)、マイク (ES7210)、加速度センサー (BMI270) |
| `internal/tilt/` | 加速度から本体の向きを判定する |
| `internal/voice/` | MFCC、DTW、発話区間の検出、テンプレートの保存形式 |
| `phrases.json` | 話しかけられる言葉と返事 |
| `internal/dialogue/` | 言葉と返事 (`phrases.json` から生成)、画面に出す文字列 |
| `internal/phrasefile/` | `phrases.json` の検証と Go のコードの生成 |
| `internal/screentext/` | 吹き出しに入る文字数と行数、登録の案内文 |
| `internal/sprite/` | 使うアニメーションとフレームの位置 |
| `internal/bubble/` | 吹き出しの描画 |
| `internal/spriteconv/`, `tools/` | ホストで動く変換・登録ツール |
| `assets/` | 埋め込むスプライト、フォント、登録した声 |
| `plans/` | 実装プラン |

## ライセンス

- `assets/source/fonts/MPLUSRounded1c-Medium.ttf` と、それから生成した `assets/font/rounded18.go` は SIL Open Font License 1.1 (`assets/source/fonts/OFL.txt`)。
- `internal/cores3/bmi270_config.bin` は Bosch Sensortec の [BMI270_SensorAPI](https://github.com/boschsensortec/BMI270_SensorAPI) v2.86.1 の `bmi270_config_file` で、BSD-3-Clause (`internal/cores3/LICENSE.bmi270`)。
