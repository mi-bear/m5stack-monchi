# 0010: 話しかけた声を文字起こしして、ChatGPT でモンチが返事をする

Issue: https://github.com/mi-bear/m5stack-monchi/issues/10

## ゴール

- 話しかけた声を OpenAI の文字起こし API で文字にし、その文を ChatGPT に送って、モンチが短い言葉で答える。返事はモンチの吹き出しに出す。聞き取った文は画面にもシリアルのログにも出さない (下の「セキュリティとプライバシー」)。
- TinyGo のファームウェアから WiFi と HTTPS で直接 API を呼ぶ。PC やサーバーで中継しない。
- 登録した言葉との声の照合 (MFCC と DTW、`assets/templates.bin`) は外し、ROM を空ける。通信できないときは、決まった相づちを返す。
- API キーは持ち主だけが使う試作の前提で埋め込む (下の「API キー」)。

最初の段階 (段階 1) は接続検証だけを行う。段階 2 以降は段階 1 の結果を見てから進める。

## 前提として確かめたこと

| 項目 | 内容 | 確かめた方法 |
|---|---|---|
| WiFi | `tinygo.org/x/espradio` で ESP32-S3 の WiFi が使える (TinyGo 0.41 から) | TinyGo 0.44 の `targets/esp32s3.json` のビルドタグ `espradio` |
| HTTPS | espradio の現在のリリースでは `IPPROTO_TLS` が TCP として扱われ、平文で送られる | espradio Issue #61 |
| TLS の実装 | espradio PR #119 (未マージ、`b9192995`) が `netlink.UseTLS` で TLS 1.3 クライアントを足す。XIAO ESP32-S3 で `200 OK` を確認済み | PR #119 の本文 |
| TinyGo | ECDSA P-384 の検証を IRAM で速く動かすには v0.45.0 以降が必要 (tinygo-org/tinygo#6461)。v0.45.0 は 2026-12-01 に出ている | PR #119 の本文、`gh api repos/tinygo-org/tinygo/releases/latest` |
| api.openai.com の証明書 | `api.openai.com` (P-256) ← `WE1` (GTS Root R4 が ecdsa-with-SHA384 で署名) ← `GTS Root R4` (GlobalSign Root CA による相互署名版もサーバーが送る)。TLS 1.3 | `openssl s_client -showcerts` (2026-12-05) |

## 段階 1a: 接続検証

`experiments/httpscheck` に検証用のプログラムを置く。本体の `go.mod` の Go バージョンと依存を検証のためだけに変えないよう、このディレクトリは別のモジュールにする (`go.mod` と `go.sum` で依存のバージョンを固定する)。本体のファームウェア (`firmware`) は変えない。

1. WiFi につなぐ。SSID とパスワードはビルド時に `-ldflags "-X main.ssid=... -X main.password=..."` で渡す。
2. NTP で時刻を合わせる (証明書の有効期限を検証するため)。
3. 信頼するルート証明書は GTS Root R4 だけにする。
4. `crypto/tls.Dial` で `api.openai.com:443` につなぎ、`GET /v1/models` を送る。
   - API キーを渡さないときは `401 Unauthorized` が返ることを確かめる。TLS のハンドシェイクと HTTP の往復ができた証拠になり、キーは要らない。
   - `-X main.apiKey=...` でキーを渡したときは `200 OK` が返ることを確かめる。本文が大きい (複数の TLS レコードにまたがる) ので、本文を最後まで読めるかの検証にも使う。
5. 本文を最後まで読めたかを判定する。`Content-Length` があるときは受信したバイト数と一致すること、`Transfer-Encoding: chunked` のときは終端の `0\r\n\r\n` まで届いたことを確かめる。受信の合計に上限 (64 KiB) を設け、超えたら接続を閉じて失敗とする。
6. 次の値をシリアルに出す: ハンドシェイクの時間、応答のステータス行、本文を最後まで読めたか、受信したバイト数、`runtime.ReadMemStats` のヒープの値 (接続の前後)。10 回くり返し、ヒープが回を追って減り続けないことを見る。
7. `tinygo build -size short` で、検証用プログラムの flash と RAM の大きさを記録する。

段階 1a の成功条件:

- 10 回のうち 10 回、`401` (キーなし) または `200` (キーあり) が返り、本文を最後まで読める。
- ハンドシェイクが 5 秒以内に終わる。
- 10 回目の接続のあとの空きヒープが、1 回目のあととほぼ同じである。

結果は espradio PR #119 にコメントする (CoreS3 と api.openai.com の組み合わせは PR では未検証)。コメントは全部入りの実機での確認が終わったあとに、文字起こしの送信の結果と合わせて 1 回で投稿する。

### 段階 1a の結果 (2026-12-05、CoreS3-Lite、TinyGo 0.45.0、API キーなし)

| 項目 | 値 |
|---|---|
| 結果 | 10 回のうち 10 回 `HTTP/1.1 401 Unauthorized`、本文 151 B (`Content-Length`) を最後まで読めた |
| 接続とハンドシェイク | 912〜950 ms |
| 1 回の全体 | 1.08〜1.35 s |
| ヒープ (全体 216,568 B) | WiFi と NTP のあと、1 回目の前: 使用 139,248 B。1 回目のあと: 使用 170,656 B、空き 45,904 B。2〜10 回目のあとの使用は 170,640〜170,800 B で、回を追って増え続けてはいない |

1 回目の接続で約 31 KB が確保され、そのあとも確保されたまま再利用されている。httpscheck は 64 KiB の `response` を静的に持っているので、その分はヒープの全体に含まれていない。

本体は録音・画面・スプライト・特徴量のバッファで約 200 KB を確保している。WiFi と TLS で約 170 KB を使うと、内部 SRAM のヒープには収まらない見込み (推測。段階 1b で測る)。声の照合を外すと特徴量のバッファ (26,624 B と `scratch`) が要らなくなるが、それでも足りない可能性が高い。対策の候補は、バッファの削減と、CoreS3 の PSRAM (8 MB) を使うこと。

- TinyGo 0.45 は ESP32-S3 の PSRAM に対応したが、ドライバーは Octal PSRAM だけを扱う (`src/runtime/psram_esp32s3.go` の冒頭のコメント、ビルドタグ `machine.psram`)。
- CoreS3 の PSRAM は「8MB Quad」(https://docs.m5stack.com/en/core/CoreS3)。CoreS3-Lite のページには方式の記載がなく、同じと推測している。
- PSRAM は `machine.PSRAM()` が返す `[]byte` として使う。GC はこの領域を走査しないので、ポインターを置けない。録音・画面・スプライトのバッファはポインターを持たないので、置き場所として合う。
- Quad PSRAM のドライバーが TinyGo に入れば、ヒープの不足は解消できる見込み。

## 段階 1b: 本体との共存の検証

段階 1a が通っても、本体の常駐バッファ (録音 81,280 B、画面 46,208 B、スプライト 44,928 B、特徴量 26,624 B など) と `.rodata` (約 785 KB) が入った状態で動くとは限らない。CoreS3 から直接つなぐ方針は、段階 1b に通ってから採用する。

1. 本体のファームウェアに、起動時に段階 1a と同じ接続を 1 回行うコードを、ビルドタグを付けて足す。
2. `.rodata` の大きさを記録し、実機で起動できることを確かめる。
3. 接続の前後と TLS の処理中の空きヒープを記録する。そのあと録音と画面の表示が今までどおり動くことを確かめる。
4. 実際の 2 段階の通信を 10 回くり返す。最大の長さ (2.54 秒、81,280 B) の録音を文字起こしに送り、続けて返事の生成を送る。

段階 1b では、声の照合を外したあとの本体で測る (`assets/templates.bin` の約 143 KB が `.rodata` から抜ける)。TinyGo 0.45.0 での値は、本体の `.rodata` が 840,000 B、httpscheck の `.rodata` が 239,548 B。共通の部分が重なるので、足した値は目安にしかならない。

段階 1b の成功条件:

- 実機で起動し、接続が成功し、そのあとの録音と画面の表示も動く。
- 2 段階の通信が 10 回とも成功する。各段階 (文字起こし、返事の生成) の最小の空きヒープと、2 つのリクエストを合わせた時間を記録する。
- 送受信の途中で切れたとき、期限が切れたときに、相づちを返して次の録音を受け付けられる。
- 空きヒープの余裕の基準は、段階 1a と 1b の測定値を見て決める。

段階 1a か 1b で失敗したときは、原因を調べて espradio に報告する。そのうえで、PC で動かす LAN 内の中継サーバーの案と比べて、方式をユーザーと決める。

## 段階 2 以降 (段階 1 のあとに詳しく決める)

- **会話の流れ**: 画面をタッチ → 録音 (今と同じ 16 kHz・16 bit・モノラル、最大 2.54 秒、81,280 B のバッファ) → 文字起こし → 返事の生成 → 吹き出しに表示。TLS 接続は同時に 1 本しか開けないので、2 つのリクエストは順に送る。
- **文字起こし**: `POST /v1/audio/transcriptions` に `multipart/form-data` で WAV を送る。モデルは `gpt-transcribe` (`whisper-1` と `gpt-4o-mini-transcribe` などは 2027-02-26 に停止予定)。言語は `languages` で日本語を指定する。録音のバッファは WAV のヘッダーを付けて、そのまま接続に書き込む (コピーしない)。16 kHz の WAV と、multipart での `languages` の渡し方はドキュメントに明記が無いので、段階 2 の最初に実機で確かめる。
- **返事の生成**: リクエストの JSON は手で組み立て、応答から返事の文だけを取り出す。使う API (Responses または Chat Completions) とモデルは段階 2 で決める。
- **応答の上限**: 生成するトークン数の上限、ヘッダーと本文のバイト数の上限、2 つのリクエスト全体の期限を決める。上限を超えたとき、途中で切れたとき、大きなエラーの本文が返ったときは、接続を閉じて相づちを返す。
- **表示**: 返事は「ひらがな・カタカナ・記号だけ、3 行以内、1 行 14 文字以内」とプロンプトで指示する。ただしプロンプトだけには任せず、表示する前に次の処理をする。
  1. フォントに無い文字を落とす (フォントにはかなをすべて入れる)。
  2. 14 文字で折り返し、3 行を超えた分は切る。
  3. 何も残らなかったときは相づちを返す。
- **声の照合を外す**: `internal/voice` の MFCC・DTW・登録モード、`assets/templates.bin`、`tools/enroll`、`phrases.json` の言葉と返事を外す。録音の区切り (`internal/voice/endpoint.go`) は残す。`anim` に当たる動きは、返事を待つ間と返事のときで決め打ちにする。
- **通信できないとき**: WiFi につながらないとき、どちらかのリクエストが失敗したときは、相づちを返す。
- **README**: 「インターネットには接続しない」と声の登録の手順を書き換える。WiFi とキーの渡し方、声が OpenAI に送られることを書く。

## 段階 2 の結果 (2026-12-06、CoreS3-Lite、Quad PSRAM のドライバーを足した TinyGo のフォーク)

TinyGo のフォークは、v0.45.0 より後の開発ブランチ (`c4d18ffb`) が元。このときのフォークのコミットは記録していない。

決めたこと:

- 文字起こしは `gpt-transcribe`、言語は multipart の `languages[]` に `ja` を入れる。`response_format` は `json`。
- 返事の生成は Responses API (`POST /v1/responses`) と `gpt-6-luna` (停止の予定がない文章生成のモデルで、いちばん安い。入力 100 万トークンあたり 0.10 USD、出力 0.50 USD。2026-12-08 に価格表と停止予定の一覧で確認。より安い `gpt-5-nano` は 2026-12-11 に停止)。`reasoning.effort` は `none`、`store` は `false`、`max_output_tokens` は 120。
- 応答の JSON は `encoding/json` を使わずに、必要な文字列だけを取り出す (`internal/openai`)。返事の部分 (`type: output_text`) は、キーの順番によらず取り出す。実機の応答では `text` が `type` より前に来ていたと考えている (`type` が先にある前提では取り出せず、順番によらない取り出し方に変えたら取り出せた)。
- 応答は PSRAM に置いた 16 KiB のバッファに読む。返事の生成の応答は、HTTP のヘッダーを含めて約 4.1 KB (実機で 4,120〜4,138 B)。
- 何も受け取れずに接続が終わったときは、同じリクエストをもう 1 回送る。文字起こしの直後に開いた接続が、1 バイトも受け取らずに終わることがあった (原因は未特定)。
- フォントには、ひらがなとカタカナをすべて入れた。`.rodata` は 915,724 B。

実機の結果 (「かんぱい」を 3 回):

| 回 | 文字起こし | 返事の生成 | 表示 | 返事のあとの空きヒープ |
|---|---|---|---|---|
| 1 | 1,770 ms | 1,897 ms | 8 文字 | 101,280 B |
| 2 | 2,039 ms | 1,821 ms | 8 文字 | 101,664 B |
| 3 | 2,279 ms | 1,586 ms | 8 文字 | 101,568 B |

3 回とも「かんぱーいモン！」と表示された。段階 1b の 4 番目 (2 段階の通信を 10 回) と、送受信の途中で切れたときの復帰は、まだ試していない。

## WiFi を複数にする (2026-12-06)

- `main.ssid` (ふだんの WiFi)、`main.ssid2`、`main.ssid3` を順に試す。起動時は全部を 3 周試し、そのあとは話しかけたときに 1 分に 1 回まで、つなぎ直す。espradio が `EventNetDown` を出したら、次に話しかけたときにつなぎ直す。
- WiFi に関連付けたあとで失敗した (DHCP や NTP) ときは、`NetDisconnect` してから 1 秒待って次を試す。待たないと、切断の通知を次の `NetConnect` が自分の結果として受け取り、すぐ失敗した (`espradio: error 36`)。
- 別の WiFi に切り替える前に、lneto の IP アドレスとルーターの MAC アドレスを最初の状態に戻す。戻さないと、DHCPDISCOVER が前のルーターの MAC アドレス宛てに送られ、新しい WiFi の DHCP が時間切れになった (パケットのログで確認)。
- iPhone のインターネット共有は、lneto の DHCPDISCOVER の `siaddr` が `255.255.255.255` だと返事をしない (RFC 2131 の表 5 では 0)。`siaddr` だけを 0 にしたフォーク (`github.com/mi-bear/lneto`、ブランチ `monchi-dhcp-siaddr-sync`) を `replace` で使う。同じ問題は soypat/lneto#334 にあり、#369 が修正している。#369 が入ったら `replace` を外す。→ #369 が soypat/lneto にマージされたので、2026-12-18 に外した。
- TinyGo の `net.Dialer` は期限と context を無視するので、接続と TLS のハンドシェイクは espradio の `TLSHandshakeTimeout` (10 秒) だけで区切る。DNS には区切りがない。→ 2026-12-12 に取り込んだ lneto では、DNS も接続の時間切れに含まれる。
- 未解決: 家の WiFi で、NTP がときどき `cywnet: retries exceeded` で失敗する (次の周では成功する)。

## TCP の再送 (2026-12-06)

- espradio は lneto の TCP に `tcp.Policy` を設定していないので、再送は重複 ACK が 3 つ届いたときだけになる。最後のパケットが失われると重複 ACK が来ず、送り直されない。約 80 KB の POST が、40 回に 1 回ほど約 15 秒止まってから失敗した (`use of closed network connection`)。
- 各 POST の最後のパケットをわざと捨てる実験では、再送のタイマーなしで 6 回中 3 回が約 16.5 秒後に失敗し、lneto の `rto.Timer` (RFC 6298) ありで 6 回とも 400 ms 後に 1 回送り直して成功した。
- `rto.Timer` を設定したフォーク (`github.com/mi-bear/espradio`、ブランチ `monchi-tcp-rto`、tinygo-org/espradio#119 のコミットの上) を `replace` で使う。espradio が同じことをしたら `replace` を外す。→ tinygo-org/espradio#142 で同じ設定が入ったので、2026-12-12 に外した。
- 2 つ目の接続が何も受け取らずに終わる問題 (`post` の再試行) が同じ原因かは、まだ確かめていない。

## API キー

- 持ち主だけが使う試作に限る。キー入りのファームウェアのファイルは人に渡さない。CI はキーを入れずにビルドする。
- キーはビルド時に `-ldflags -X` で埋め込み、リポジトリには入れない。ファームウェアに平文で残るので、このためだけのプロジェクトキーを作り、使えるモデルを絞り、利用上限を低くする。
- キーが漏れたとき (本体をなくしたときを含む) は、OpenAI のダッシュボードでキーを無効にし、新しいキーでファームウェアを書き込み直す。
- シリアルのログにキーを出さない。

## セキュリティとプライバシー

- **ログ**: 普段のシリアルのログには、処理の段階、HTTP のステータス、時間、文字数だけを出す。聞き取った文と返事の全文は、ビルドタグを付けた診断用のビルドでだけ出す。README に「診断用のビルドのログには話した内容が入るので、人に渡す前に確かめる」と書く。
- **声の送り先**: 話した声は OpenAI に送られる。README に書く。
- **ビルド成果物**: `.gitignore` に `*.elf` と、リポジトリ直下の `/*.bin` を足す。`assets/*.bin` はコミットしているので対象にしない。キー入りでビルドするときは、`-o` の出力先をリポジトリの外か直下にする。
- **時刻**: 証明書の有効期限の確認に使う時刻は、認証されない NTP で合わせる。同じ LAN の攻撃者が時刻を過去にずらし、期限切れの証明書を受け入れさせるのを防ぐため、コードに書いた日付 (作った月の初め) より前の時刻は受け入れずに止める。未来にずらされる場合は防げないが、そのときは有効な証明書も期限切れと判定されて接続が失敗するだけになる。

## PSRAM と TinyGo への変更

ヒープの不足を PSRAM で解決するため、TinyGo に ESP32-S3 の Quad PSRAM のドライバーを足す。作業は TinyGo のフォークの worktree (`~/Develop/github.com/mi-bear/tinygo-quad-psram`、ブランチ `esp32s3-quad-psram`、`upstream/dev` のコミット `c4d18ffb` から。`c4d18ffb` は v0.45.0 より後のコミット) で行う。

- Octal と Quad はビルドタグで分ける。ターゲットの JSON に方式を書く。
- `src/runtime/psram_esp32s3.go` から方式に関係ない部分 (MMU、キャッシュ、ROM 関数の宣言) を切り出し、Octal と Quad のファイルに分ける。移動だけのコミットを先に分ける。
- 手本は初代 ESP32 の Quad ドライバー (`src/runtime/psram_esp32.go`) と ESP-IDF の `esp_psram_impl_quad.c`。PR #5554 には Quad 方式のコードは含まれていなかった。
- CoreS3 のボード定義 (ターゲット `m5stack-cores3`、ピン、PSRAM 8 MB) も足す。
- 手元の TinyGo の変更は、worktree から TinyGo を LLVM ごとソースからビルドして使う。Homebrew の LLVM には Xtensa が入っていない (`llvm-config --targets-built`)。ビルドしたものは `tinygo version 0.46.0-dev-d0c370d1` と表示される。

順番:

1. TinyGo の変更を手元で作り、CoreS3 で PSRAM の読み書きを確かめる。
2. その TinyGo で、m5stack-monchi の全部入り (WiFi、TLS、文字起こし、返事、PSRAM) を CoreS3 で動かし、段階 1b と段階 2 の成功条件を確かめる。
3. 最後に TinyGo に PR を 2 つ出す: (a) 共通部分の切り出しと Quad ドライバー、(b) CoreS3 のボード定義 (a のマージ後)。espradio PR #119 へのコメントも同じ時期に投稿する。

## 依存

2026-12-12 に上流の変更を取り込み、次の版に替えた。段階 1 と段階 2 の結果は、取り込む前の版 (espradio PR #119 の `b9192995`、TinyGo の `c4d18ffb`) で測ったもの。

- `tinygo.org/x/espradio`: PR #139 のコミット `227689ed` を使う。#119 は閉じられ、#139 が引き継いだ。PR がマージされたら、リリースされたバージョンに替える。
- PR #139 が使う `github.com/soypat/lneto` (soypat/lneto#376 のコミット `5029c33c`) と `github.com/soypat/lcrypto`。本体では、`lcrypto` の `replace` は不要になった。`lneto` は、上の「WiFi を複数にする」に書いたフォークへの `replace` が必要。
- `experiments/httpscheck` も同じ版を使う。`replace` は依存先から引き継がれないので、`lneto` の `replace` を `experiments/httpscheck/go.mod` にも書く。
- espradio の `go.mod` は `go 1.26.3`。段階 1 では `experiments/httpscheck/go.mod` だけがこれに従う。本体の `go.mod` は、段階 1b で本体に組み込むときに上げる。
- TinyGo 0.45.0。段階 1 は手元だけ上げる。PSRAM を使うビルド (段階 2 以降) は、上の TinyGo のフォークに `upstream/dev` の `d10d5bf3` までを取り込んだブランチ `esp32s3-quad-psram-sync` を使う。CI のイメージ (`tinygo/tinygo:0.43.0`) と README の必要なものは、本体に組み込むときに上げる。

2026-12-18 に、マージされた版に替えた。

- `tinygo.org/x/espradio`: PR #139 がマージされたので、既定のブランチのコミット `b44ba5db` を使う。
- `github.com/soypat/lneto`: espradio が指定するコミット `d121c124` を使う。soypat/lneto#369 が入っているので、フォークへの `replace` は本体と `experiments/httpscheck` の両方から外した。
- `github.com/soypat/lcrypto`: espradio が指定するコミット `4153b6ae` を使う。

## テスト

- 段階 1a と 1b は実機での検証。上の成功条件をシリアルの出力で確かめる。
- 段階 1a の本文の終端の判定 (`Content-Length`、chunked、上限超過) は、ホストの Go で動くユニットテストを `experiments/httpscheck` に置く (分割された chunk、途中で切れた本文、上限を超える本文を含む)。
- 既存の `go vet ./...`、`go test ./test/...`、`tinygo build ./firmware` が通ること。
- 段階 2 では、WAV のヘッダーと multipart の本文の組み立て、JSON の組み立てと取り出し、フォントに無い文字を落とす処理に、`test/` でユニットテストを足す (正常系、空の録音、空の応答、エラーの応答、長すぎる文、フォントに無い文字、JSON の文字列のエスケープ)。
