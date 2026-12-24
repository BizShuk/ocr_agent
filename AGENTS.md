# ocr_agent — 技術脈絡 (Technical Context)

本檔記錄結構、分層與關鍵決策。功能、task type 與 CLI 用法由 [README.md](README.md) 單一擁有。

## 目錄結構 (Directory Layout)

```tree
ocr_agent/
├── main.go                 # config.Default + 內嵌 config/example/settings.example.json -> cmd.ExecuteContext
├── config/example/settings.example.json  # `ocr_agent config default` 的 seed: 1 個 classify + 3 個 date task 與其 description (全 minimax / MiniMax-M3) + pdf.entities
├── config/example/.env.example          # .env seed: PDF 密碼環境變數名稱, 值留空
├── cmd/                    # cobra: 旗標、tasks 設定解析、輸出; 不做歸檔決策
│   ├── root.go             # RootCmd, 掛 gosdk ConfigCmd、各 type subcommand 與 run
│   ├── typecmd.go          # newTypeCmd: 一個 type 一個 subcommand, 以 --source 選一個 task
│   ├── classify.go         # ClassifyCmd
│   ├── date.go             # DateCmd
│   ├── run.go              # RunCmd: 遍歷 tasks[], 依設定順序
│   ├── pdf/                # `pdf` 子命令群: run (pdf.entities 批次解密)、decrypt、qpdf 操作; Entity 設定解析
│   └── internal/           # cmd 共用的設定、執行迴圈與檔案列舉
│       ├── task.go         # Task (直接 decode tasks[])、驗證、FindTask (type + --source)、provider 建構
│       ├── run.go          # RunTask: 一個 task 逐圖執行 (進度 stdout, 失敗 stderr); RunEach: run 用的遍歷
│       └── files.go        # source 掃描與 --file 驗證
├── svc/                    # 領域邏輯, 不 import cobra / viper
│   ├── imagefile/          # 影像載入 (HEIC -> JPEG via sips)
│   ├── reader/             # 文件 -> 給模型的 Part: vision、pdftotext、pp-structurev3; 依 reader 副檔名列舉檔案
│   ├── task/               # Contract (type 規則)、Prompt 組成、mv agentSDK tool、Pipeline (每圖一次 model call)
│   ├── date/               # date 欄位驗證 (含民國年)
│   ├── target/             # targets 清單驗證、{yyyy}/{mm} 解析、Root
│   ├── filing/             # 不覆寫的目的地挑選、Move、image + sidecar 原子提交
│   └── pdf/                # 單檔 qpdf 操作: IsEncrypted、DecryptInPlace 等 (保留 mtime 與權限)
│       ├── batch/          # 資料夾: glob 篩選、逐檔解密、Summary 統計
│       └── pdftest/        # 測試用明文 / 加密 PDF 產生器
├── scripts/run.sh          # run:setup: 建 ~/.config/ocr_agent/{data,logs}、tmp/config symlink、補齊 seed key
├── pkg/                    # 本地 OCR HTTP server (:8324): server.py、Dockerfile、config/models.json、scripts/
├── docker-compose.yml      # 容器版, 與 host 模式搶 :8324
├── ecosystem.config.js     # Model Server OCR - Always, optional: true
└── docs/                   # terminology、memory、specs
```

相依方向：`cmd -> svc/task -> svc/{target,date,filing,reader,imagefile}`、`svc/reader -> svc/imagefile`，`svc/target -> svc/filing`；
`cmd/pdf -> svc/pdf/batch -> svc/pdf`，與影像歸檔路徑互不 import。
`svc/` 只拿到已解析好的值 (provider、路徑)，對 viper 一無所知。

## 關鍵決策 (Key Decisions)

### 設定是 tasks 清單

`tasks[]` 每個 object 是一個完整 task：`name`、`description`、`type`、`provider`、`model`、`timeout`、`source`、`targets`（另有選填 `base_url`、`reader`）。
`viper.UnmarshalKey` 直接 decode 進 `cmd/internal.Task` 與 `target.Target`（mapstructure tag），`resolve` 就地驗證並展開路徑；沒有平行的 entry struct。
這取代了舊版的 `domain.<name>` map、寫死在 code 的 prompt 與 `domain.<name>.target`。

`type` 對應 `svc/task.Contract`，是唯一寫在 code 的部分：

- `classify`：`Recursive`；`metadata` 自由、只記 log；搬原檔。
- `date`：`Dated`；`metadata.date` 必須有效（`svc/date.Parse`，民國年 +1911、不可未來）；搬原檔 + `metadata` sidecar；`{yyyy}/{mm}` 由 date 填入。

一個 type 一個 subcommand（`newTypeCmd`），同一 type 可有多個 task（seed：date 有 general / medical / special）。
subcommand 不遍歷清單：`FindTask(type, --source)` 取出 `source` 相符的唯一 task 直接交給 `RunTask`；該 type 只有一個 task 時 `--source` 可省略。
因此 `LoadTasks` 要求同 type 內 `source` 唯一。`run` 才遍歷 `tasks[]`（`RunEach` → 每個 `RunTask`），沒有依 type 分派的 switch。
model / provider 沒有 CLI 覆寫：task 設定是唯一來源。

### 每圖一次 model call，mv 是 agentSDK tool

`svc/task.Pipeline` 在建構時組好 prompt（`Prompt`：description + target 清單 + contract 的 metadata 格式）與 `mv` 的 `ToolSpec`；
每張影像送一次 `ModelRequest{prompt, 影像, Tools: [mv]}`。

- `mv` 是 `core.Tool`：schema 由 `tool.SchemaFor[MvArgs]` 反射，再把 `target` 收斂成 target name 的 enum；`Call` 走 `tool.CallWithRawMessage`（required 驗證、decode）；派送用 `tool.Registry.Call`。
- `MvArgs` 只有 `target` 與 `metadata`；要搬的檔永遠是當下這張影像，模型無法指定 source 或路徑。
- 沒有 `mv` 呼叫 = 留在原處；未知 target、缺 date、多次呼叫 = 該檔失敗。dry-run 照常呼叫模型並解析目的地，只略過搬移。
- agentSDK 的 builtin `mv`（任意路徑）不用：它不處理 `_2` 同名後綴與 sidecar 的原子提交；名稱同為 `mv` 但不會進同一個 registry。

### Reader 是文件到模型的唯一入口

`svc/reader.Reader` 把一個檔案變成一個 `core.Part`（影像或文字），`Pipeline` 不分辨是哪一種；新增讀法只加一個 reader。

- 設定 `tasks[].reader`，預設 `vision`；`--reader` 單次覆寫，因為同一個 source 會混放照片與 PDF，而同 type 的 `source` 必須唯一。
- `pdftotext` 與 `paddleocr` 都是外部 process，與 `qpdf`、`sips` 同一做法。PP-StructureV3 不放進 `:8324` server：預設模型峰值超過 11 GB，逐檔執行結束即釋放。
- 固定用 `PP-OCRv5_mobile_det`：合成收據樣本的輸出與 server 版相同，記憶體降到約 2.5 GB。
- 抽不到文字一律是該檔失敗，不把空文件送給模型。

### 空回應是重試，不是 skip

`Pipeline.ask` 取回回應後判斷「沒有 tool call 也沒有任何文字」：那是 provider 掉回應
（HTTP 200、`stop_reason: tool_use`、`content: null`），不是模型拒絕。這種回應重試最多 `MAX_ATTEMPTS`（3）次；
用盡仍空則該檔失敗。若當成 skip，該檔會留在原地、每晚重跑一次、每晚失敗一次，累積成本無上限。

### 日期契約 (Date Contract)

prompt 與 validator 的允許值集合必須逐欄對齊，否則某個 item 永遠歸不了檔。

- **格式**：新加坡／台灣／香港／馬來西亞一律 DD/MM/YYYY（`12/01/2026` = 1 月 12 日），美國才是 MM/DD/YYYY。
  這條寫在 `Prompt` 的 `METADATA_DATED`，適用於所有 date task；模型預設假設 MM/DD/YYYY，沒講就會讀錯。
- **逃生門**：文件上完全沒有日期時模型填 `"N/A"`；`svc/date.IsMissing` 認這個值，
  `mv.resolveDay` 改用照片時間戳（`svc/imagefile.ModTime`）當歸檔日，並在 sidecar 記 `date_source`。
- **缺 date 欄位仍是錯誤**：模型沒給 `date` 這個欄位不是「文件沒印日期」，是模型沒遵守格式，照樣失敗。
- **未來日期仍是錯誤**：validator 不放寬；放寬會讓真的未來日期也過關。日期讀錯要靠 prompt 規則修，不靠寬容 validator。
- `date_source` 記在 sidecar：`document` = 文件上印的，`file_mtime` = 照片時間戳。讀 sidecar 的人分得清日期來源。

### Targets 與 placeholder

- `{yyyy}` / `{mm}` 取代舊的固定 `<target>/<YYYY>/<MM>/`；`Target.Root()` 是 placeholder 之前的固定前綴，`EnsureWithin` 以它為界。
- 遞迴掃描的 task（classify）拒絕 `Root()` 位於自己 source 之內的 target；`Resolve` 拒絕檔案目前所在的 folder（同一 task 下次會再處理）。

### Provider 由 registry 名稱決定

`cmd/internal/task.go` blank-import `agentsdk/provider/all`，以 `provider.New(name, …)` 建構 adapter。換 vendor 是改設定，不是改 code。
`LookupEnv` 是 `viper.GetString`：gosdk 已把 OS env 與 `~/.config/ocr_agent/.env` 綁進 viper，所以 `MINIMAX_API_KEY` 兩處都有效。

### 沒有 code 內建預設值

provider / model / 路徑 / description 只來自設定 (seed 由 `config default` 寫入)，缺值時錯誤訊息指出 `tasks[i] "name"` 與欄位。
code 預設只有 `timeout` 的 `10m` 與 `reader` 的 `vision`。

### PDF 解密只走 qpdf

`pdf` 子命令群由原 `upasspdf` repo 併入，不呼叫模型。

- 解密只透過外部 `qpdf`，密碼以 `--password-file=-` 從 stdin 傳入，不出現在 process 參數。
- 不用 pdfcpu：元大對帳單的 `/Perms` 標記 metadata 不加密，加密字典卻缺 `/EncryptMetadata false`，pdfcpu 一律拒絕（`invalid permissions`）且無放寬選項；qpdf 只發警告（exit 3）並正確解密。
- 覆寫流程：qpdf 寫到同資料夾 `.ocr_agent-*.pdf` 暫存檔，成功後還原權限再 rename；不用 `--replace-input`（遇警告會留下 `.~qpdf-orig`）。失敗時原檔不變。
- 密碼只透過 `password_env` 間接取得：`viper.GetString(lower(password_env))`，來源為 `.env` 或 OS env。
- 使用者提供密碼卻回 `ErrWrongPassword` 時，會再以空密碼重試一次（只設 owner 權限限制的檔案）。

## 測試 (Testing)

- `cmd/cmd_test.go` 在 agentsdk registry 註冊一個 `stub` provider（依 model 回固定的 `mv` 參數），以 `viper.Set` 建 temp 目錄的一個 classify 與兩個 date task；
  驗證 classify / date 搬到所選 target、失敗只寫 stderr、`--source` 只跑一個 task（唯一 task 可省略、多個時必填、不符時報錯）、`run` 依設定順序、target 位於遞迴 source 內被拒、與無效 task（含同 type 重複 source）錯誤。
- `svc/task` 以 stub model 驗證一次 request 帶 prompt（含 description、target 清單、格式）+ 影像 + enum 化的 `mv`、sidecar 內容、classify 不寫 sidecar、各種不搬移的情況。
- `svc/reader` 以假的 `paddleocr` script 測 PP-StructureV3，以真的 `pdftotext`（poppler）讀產生的 PDF。
- `svc/*` 測試不需要模型或真實影像；HEIC 測試會呼叫 macOS `sips`。
- `svc/pdf` 與 `svc/pdf/batch` 的加密 PDF 由 `qpdf --encrypt` 產生，因此跑測試也需要 qpdf。
- Verification 不得讀取、辨識或搬移真實收據。

## 陷阱 (Pitfalls)

- `go mod tidy` 在 `main.go` 尚未 import gosdk 時會把它移除，之後再加回會解析到舊版 (曾降到 v1.3.5)；改完 import 後確認 `go.mod` 的版本。
- package-level flag 變數在同一 process 內跨 `Execute()` 保留值；測試直接呼叫 `FindTask` + `RunTask`（或 `LoadTasks` + `RunEach`）並傳 `RunOptions`，不經 `RootCmd.Execute`。
- `cmd/internal.Task` 是 viper decode 目標，`Contract` 以 `mapstructure:"-"` 排除；新增欄位要同時加 mapstructure tag，否則靜默讀不到。
