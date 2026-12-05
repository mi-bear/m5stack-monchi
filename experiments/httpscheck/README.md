# httpscheck

CoreS3 から WiFi と TLS で api.openai.com につながるかを確かめる検証用のプログラム (`plans/0010-chatgpt.md` の段階 1a)。本体のファームウェアとは別の Go モジュールにしている。

`GET /v1/models` を 10 回送り、ステータス行、本文を最後まで読めたか、かかった時間、ヒープの使用量をシリアルに出す。API キーを渡さないときは `401 Unauthorized` が返れば成功、渡したときは `200 OK` が返れば成功とする。

## 必要なもの

- TinyGo 0.45.0 以上 (WE1 の証明書の P-384 署名の検証を IRAM で速く動かすため)
- 2.4 GHz の WiFi

## 使い方

1. 書き込む。SSID とパスワードは `-ldflags` で渡す。本体のファームウェアは上書きされる。

   ```sh
   cd experiments/httpscheck
   tinygo flash -target esp32s3-generic -ldflags="-X main.ssid=SSID -X main.password=PASSWORD" .
   ```

   API キーでも確かめるときは `-X main.apiKey=KEY` を足す。キーはファームウェアに平文で入る。シェルの履歴にも残るので、確かめたあとはキーを無効にするか、利用上限を低くした専用のキーを使う。

2. ターミナルのアプリでシリアル出力を見る。モニターを開くと本体がリセットされ、最初から出力される。

   ```sh
   tinygo monitor
   ```

3. 最後に `httpscheck done: 10 of 10 passed` と出れば成功。

4. 本体のファームウェアに戻すときは、リポジトリのルートで書き込む。

   ```sh
   tinygo flash -target esp32s3-generic ./firmware
   ```

## テスト

本文を最後まで読めたかの判定 (`httpbody`) は、ホストの Go でテストできる。

```sh
cd experiments/httpscheck
go test ./test/...
```

`-ldflags` で `main.ssid` を渡さずにビルドすると、`NetConnect` が必ず失敗するとコンパイラが判断し、そのあとの処理を削る。サイズを測るときは、ダミーの値を渡してビルドする。
