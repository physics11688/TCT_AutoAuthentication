# TCT AutoAuthentication — Go版（開発中）

徳山高専のネットワークで必要となるWeb認証を自動化する小さなユーティリティです。既存のPython版と異なり、Pythonや外部Goモジュールを必要としません。**802.1XのWi-Fi接続自体を設定するものではなく、接続後のWeb認証を対象**とします。利用は学校のネットワーク規程に従ってください。

> 開発版です。模擬サーバーで検証済みですが、学校の実際の認証サーバー、Windows/macOSの自動起動・資格情報ストアは未検証です。学校の認証ページがHTTP接続確認に対して返されること、正規のTLS証明書が利用できることを現地で確認してください。TLS検証を無効化する設定はありません。

## 特徴

- 認証先を `https://captive4.tokuyama.ac.jp:1003/fgtauth` のみに限定。認証情報のPOSTにリダイレクトを追従しない。
- TLS証明書をOSの信頼ストアで検証。外部の接続確認と認証後のHTTPS接続確認を分離。
- ネットワーク準備待ち、通信タイムアウト、重複起動防止、認証失敗時の15分間の再送抑制。
- WindowsはDPAPI（現在のユーザーのみ）、macOSはKeychain、Linuxはroot専用ファイル（暗号化ではない）。
- 認証情報をコマンドライン引数に渡さない。ログにユーザー名・パスワード・認証トークンを出さない。
- Windows/Linuxではイベント駆動、macOSではLaunchAgentによる120秒間隔の確認（監視プロセスの常駐なし）。
- Windowsの自動認証用バイナリはコンソールを表示しない。

## ビルド

Go 1.23以上。ビルドにGoは必要ですが、配布バイナリの実行にGoは不要です。

Windows（PowerShell）:

```powershell
go build -trimpath -ldflags '-s -w' -o scripts/tct-autoauth.exe .
go build -trimpath -ldflags '-s -w -H=windowsgui' -o scripts/tct-autoauth-run.exe .
```

macOS / Linux:

```sh
go build -trimpath -ldflags '-s -w' -o scripts/tct-autoauth .
```

## インストール

旧Python版の自動認証と並行運用しないでください。旧版の設定を控えたうえで、自動起動を停止するか、旧版をアンインストールしてください。パスワードは新しい仕組みに手入力してください。

### Windows 11

ビルドした2つの実行ファイルと `install-windows.ps1`、`uninstall-windows.ps1` を同じディレクトリに置きます。

```powershell
cd scripts
powershell -NoProfile -ExecutionPolicy Bypass -File .\install-windows.ps1
```

通常のユーザーとしてインストールします。タスク登録権限が不足している場合は、同じユーザーの管理者権限で再試行してください（学校の端末管理ポリシーを優先）。他の管理者アカウントで登録するとDPAPIの復号ができません。

インストール先: `%LOCALAPPDATA%\TCTAutoAuth`。タスク: `TCTAutoAuthGo`。ログオン、ネットワーク接続、スリープ復帰で実行します。

```powershell
& "$env:LOCALAPPDATA\TCTAutoAuth\tct-autoauth.exe" status
& "$env:LOCALAPPDATA\TCTAutoAuth\tct-autoauth.exe" configure
Get-Content "$env:LOCALAPPDATA\TCTAutoAuth\auth.log" -Tail 30
Get-ScheduledTaskInfo TCTAutoAuthGo
```

アンインストール:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File "$env:LOCALAPPDATA\TCTAutoAuth\uninstall-windows.ps1"
```

### Linux / Raspberry Pi

NetworkManagerとsystemdを使用するディストリビューションを対象とします。

```sh
sudo sh scripts/install-linux.sh
sudo tct-autoauth configure
sudo systemctl start tct-autoauth.service
journalctl -u tct-autoauth.service -n 30
```

設定は `/etc/tct-autoauth`（0700）、資格情報ファイルは0600で保存します。NetworkManagerの `up`、`connectivity-change`、`dhcp4-change`、`dhcp6-change` イベントからsystemdのoneshotサービスを起動します。インターネットの復旧後は通常の時刻同期サービスに任せます。RTCのない機器ではTLS検証に必要な時刻を別途確保してください。

```sh
sudo sh scripts/uninstall-linux.sh
```

### macOS（Intel / Apple Silicon）

ログインユーザーのKeychainを使用するので、sudoは使用しません。

```sh
sh scripts/install-macos.sh
"$HOME/Library/Application Support/TCTAutoAuth/tct-autoauth" configure
launchctl kickstart "gui/$(id -u)/jp.ac.tokuyama.tct-autoauth"
```

初回はKeychainのアクセス確認が表示される場合があります。認証情報はKeychain内に保存され、設定ファイルにパスワードは保存されません。ログイン時および120秒間隔で起動し、処理後は終了します。ネットワーク変更通知による即時起動は今後の改善項目です。

```sh
sh scripts/uninstall-macos.sh
```

## CLI

| コマンド | 説明 |
|---|---|
| `configure` | ユーザー名とパスワードを端末から入力し、設定・再設定 |
| `status` | 接続状態と対象認証ページを確認（認証情報を送らない） |
| `run` | 必要な場合のみ認証を実行 |
| `forget` | 保存した資格情報とログを削除（自動起動設定は別途削除） |
| `version` | バージョンを表示 |

接続確認には `https://www.google.com/generate_204`、認証ページの検出には `http://www.msftconnecttest.com/connecttest.txt` を使用します。学校側の通信制限や認証方式によって動かない場合があります。資格情報はこれらの確認先には送信しません。実際の認証サーバーのTLS証明書が不正な場合は、認証せず停止します。学校の正規CAが必要な場合は管理者から配布されたCAをOSの信頼ストアに登録してください。

認証送信後に成功を確認できない場合は15分間再送しません（アカウントロックを防ぐ保証ではありません）。認証を試行しない状態で復旧した場合も、このクールダウンは残ります。`configure` で再設定すると解除されます。処理を強制終了した直後は二重実行防止ロックが最大5分残ることがあります。

## テスト

```sh
go test -v ./...
go vet ./...
```

GitHub ActionsではWindows、macOS、Linuxのテストを実行し、Windows x64/ARM64、macOS x64/ARM64、Linux x64/ARM64/ARMv7向けのバイナリを作成します。

現地での確認項目: 学校外で認証が送信されない、認証前のWebページ検出、TLS検証、正しいアカウントでの認証、ログオン・再接続・スリープ復帰、パスワード再設定、アンインストール。誤った資格情報による学校サーバーへの試験は管理者の許可なく行わないでください。

## 旧版のセキュリティ上の注意

旧Python版には資格情報らしき文字列がコミットされています。実際の資格情報であった場合は変更してください。このブランチへの移行だけでは `main` やGit履歴から削除されません。

Actionsの配布アーカイブを使用する場合は、展開先で `scripts/` を付けずにインストールスクリプトを実行してください。CIはリポジトリへの反映後に実行されます。
