# m5stack-monchi

M5Stack CoreS3-Lite で、Codex のペット「ラベンダーモンチ」と声で簡単な会話をするファームウェア。TinyGo で書いている。

- 画面をタッチして話しかけると、登録した言葉を聞き分けて、モンチがアニメーションと吹き出しで返事をする。
- インターネットには接続しない。音声の照合は CoreS3 の上で MFCC と DTW で行う。
- 登録していない言葉や聞き取れなかったときは、相づちを返す。

話しかけられる言葉と返事は `internal/dialogue/dialogue.go` の `Phrases` にある。

## 必要なもの

- M5Stack CoreS3-Lite (CoreS3 でも同じ構成で動く想定。未確認)
- TinyGo 0.43.0 以上 (ESP32-S3 の I2S 受信に必要)
- Go 1.25〜1.27 (TinyGo 0.43.0 が対応している範囲)

## 使い方

### 1. 言葉を登録する

TinyGo の ESP32-S3 実装にはフラッシュへの書き込みがないため、登録した声はファームウェアに埋め込む。リポジトリの `assets/templates.bin` には登録済みの声が入っているので、自分の声で登録するときは次の手順で作り直す。

1. `assets/templates.bin` を空にする。空のときは登録モードで起動する。

   ```sh
   printf 'MTPL\0\0\0\0\0\0' > assets/templates.bin
   ```

2. CoreS3 を USB で Mac につなぎ、ファームウェアを書き込む。

   ```sh
   tinygo flash -target esp32s3-generic ./firmware
   ```

3. 書き込みが終わったら、ターミナルでシリアル出力をファイルに保存する。登録モードは画面がタッチされるまで待つので、書き込みのあとに始めても録音は失われない。

   ```sh
   tinygo monitor | tee enroll.log
   ```

   `tinygo monitor` は端末が必要なので、ターミナルのアプリから実行する。CoreS3 をリセットすると USB の接続が切れて、保存も止まる。

4. 画面の指示に従い、タッチしてから言葉を話す。1 つの言葉につき 3 回録音する。「とうろくおわりモン!」と出たら `Ctrl-C` で `tinygo monitor` を止める。
5. ログから `assets/templates.bin` を作る。言葉ごとの録音回数と、照合のしきい値が表示される。

   ```sh
   go run ./tools/enroll -in enroll.log
   ```

6. もう一度ファームウェアを書き込む。

   ```sh
   tinygo flash -target esp32s3-generic ./firmware
   ```

画面に触れたまま CoreS3 をリセットしても登録モードで起動するが、リセットで USB の接続が切れるため、シリアル出力の保存を始め直す必要がある。

### 2. 話しかける

「タッチしてはなしかけてモン」と出ているときに画面をタッチし、吹き出しが「きいてるモン…」に変わってから 5 秒以内に、登録した言葉を話す。話し終わって 0.6 秒たつと照合が始まる。1 回に録音できるのは約 2.5 秒。

シリアルには、録音ごとに次の 2 行が出力される。聞き分けがうまくいかないときの調整に使う。

```
record: samples <録音したサンプル数> peak rms <最大の音量> min <最小値> max <最大値> threshold <MinSpeechRMS>
match: <key> distance: <距離> accepted: <true/false>
```

## アセットの作り直し

| 対象 | コマンド | 入力 |
|---|---|---|
| スプライト (`assets/sprites.bin`) | `go run ./tools/spritegen` | `assets/source/spritesheet.png` (Codex v2 ペットのアトラス) |
| フォント (`assets/font/rounded18.go`) | `go generate ./assets/font` | `internal/dialogue` の全文字列と `assets/source/fonts/MPLUSRounded1c-Medium.ttf` |

`internal/dialogue` の文字列を変えたら、フォントを作り直す。フォントには画面に出る文字だけが入っている。

スプライトは 256 色のパレットと PackBits で圧縮している。ESP32-S3 の ROM は、読み出し専用データが約 1 MiB を超えるファームウェアを起動しない (`Invalid image block, can't boot.`) ため。`go test ./test/...` は `assets/sprites.bin` が 640 KiB を超えると失敗する。

## テスト

```sh
go test ./test/...
```

`internal/voice`、`internal/dialogue`、`internal/sprite`、`internal/spriteconv`、`internal/bubble` はホストの Go でテストする。`internal/cores3` と `firmware` は `tinygo` ビルドタグ付きで、実機でのみ動作を確認できる。

## 構成

| パス | 内容 |
|---|---|
| `firmware/` | ファームウェアの `main` パッケージ。待機・録音・照合・返事の状態遷移と登録モード |
| `internal/cores3/` | CoreS3 の電源 (AXP2101)、IO エキスパンダ (AW9523)、液晶 (ILI9342C)、タッチ (FT6336U)、マイク (ES7210) |
| `internal/voice/` | MFCC、DTW、発話区間の検出、テンプレートの保存形式 |
| `internal/dialogue/` | 言葉と返事、画面に出す文字列 |
| `internal/sprite/` | 使うアニメーションとフレームの位置 |
| `internal/bubble/` | 吹き出しの描画 |
| `internal/spriteconv/`, `tools/` | ホストで動く変換・登録ツール |
| `assets/` | 埋め込むスプライト、フォント、登録した声 |
| `plans/` | 実装プラン |

## ライセンス

- `assets/source/fonts/MPLUSRounded1c-Medium.ttf` と、それから生成した `assets/font/rounded18.go` は SIL Open Font License 1.1 (`assets/source/fonts/OFL.txt`)。
