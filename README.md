# m5stack-monchi

M5Stack CoreS3-Lite で、Codex のペット「ラベンダーモンチ」と声で簡単な会話をするファームウェア。TinyGo で書いている。

- 画面をタッチして話しかけると、モンチがアニメーションと吹き出しで返事をする。
- 返事は今は相づちだけ。話した声を文字起こしして ChatGPT で返事をする機能を作っている途中 (`plans/0010-chatgpt.md`)。
- 本体を傾けると、モンチが寝たり歩いたりする (「3. 傾ける」)。

## 必要なもの

- M5Stack CoreS3-Lite (CoreS3 でも同じ構成で動く想定。未確認)
- TinyGo 0.43.0 以上 (ESP32-S3 の I2S 受信に必要)
- Go 1.25〜1.27 (TinyGo 0.43.0 が対応している範囲)

## 使い方

### 1. 書き込む

CoreS3 を USB で PC につなぎ、ファームウェアを書き込む。

```sh
tinygo flash -target esp32s3-generic ./firmware
```

### 2. 話しかける

「タッチしてはなしかけてモン」と出ているときに画面をタッチし、吹き出しが「きいてるモン…」に変わってから 5 秒以内に話す。話し終わって 0.6 秒たつと録音が終わり、モンチが相づちを返す。1 回に録音できるのは約 2.5 秒。

シリアルには、録音ごとに次の 1 行が出力される。話しても録音が始まらないときの調整に使う。

```
record: samples <録音したサンプル数> peak rms <最大の音量> min <最小値> max <最大値> threshold <MinSpeechRMS>
```

### 3. 傾ける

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
| フォント (`assets/font/rounded18.go`) | `go generate ./assets/font` | `internal/dialogue` の全文字列と `assets/source/fonts/MPLUSRounded1c-Medium.ttf` |

`internal/dialogue` の文字列を変えたら、フォントを作り直す。フォントには画面に出る文字だけが入っている。

スプライトは 256 色のパレットと PackBits で圧縮している。ESP32-S3 の ROM は、読み出し専用データが約 1 MiB を超えるファームウェアを起動しない (`Invalid image block, can't boot.`) ため。`go test ./test/...` は `assets/sprites.bin` が 640 KiB を超えると失敗する。

## テスト

```sh
go test ./test/...
```

`internal/voice`、`internal/dialogue`、`internal/screentext`、`internal/sprite`、`internal/spriteconv`、`internal/bubble`、`internal/tilt` はホストの Go でテストする。`internal/cores3` と `firmware` は `tinygo` ビルドタグ付きで、実機でのみ動作を確認できる。

## 構成

| パス | 内容 |
|---|---|
| `firmware/` | ファームウェアの `main` パッケージ。本体の向きに合わせた動き、待機・録音・返事の状態遷移 |
| `internal/cores3/` | CoreS3 の電源 (AXP2101)、IO エキスパンダ (AW9523)、液晶 (ILI9342C)、タッチ (FT6336U)、マイク (ES7210)、加速度センサー (BMI270) |
| `internal/tilt/` | 加速度から本体の向きを判定する |
| `internal/voice/` | 発話区間の検出と録音 |
| `internal/dialogue/` | 画面に出す文字列と相づち |
| `internal/screentext/` | 吹き出しに入る文字数と行数 |
| `internal/sprite/` | 使うアニメーションとフレームの位置 |
| `internal/bubble/` | 吹き出しの描画 |
| `internal/spriteconv/`, `tools/` | ホストで動く変換ツール |
| `assets/` | 埋め込むスプライトとフォント |
| `plans/` | 実装プラン |

## ライセンス

- `assets/source/fonts/MPLUSRounded1c-Medium.ttf` と、それから生成した `assets/font/rounded18.go` は SIL Open Font License 1.1 (`assets/source/fonts/OFL.txt`)。
- `internal/cores3/bmi270_config.bin` は Bosch Sensortec の [BMI270_SensorAPI](https://github.com/boschsensortec/BMI270_SensorAPI) v2.86.1 の `bmi270_config_file` で、BSD-3-Clause (`internal/cores3/LICENSE.bmi270`)。
