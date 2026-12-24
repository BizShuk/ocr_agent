# ocr_agent — 文件影像 OCR 歸檔代理 (Document OCR Agent)

> 用視覺模型 (vision model) 依設定中的 task 判讀文件影像，由模型挑選目的資料夾並搬移。
> Reads document images per configured task and moves each into a model-chosen folder.
> 另含 `pdf` 子命令群：就地移除銀行與保險對帳單 PDF 的開啟密碼，方便歸檔與後續 OCR。

## 1. 定位 (Purpose)

`ocr_agent` 是取代 `~/projects/default` 內 `collections receipt` 的獨立 CLI。資料仍放在
`~/projects/default/pkg/receipts/`，工具本身不再與 archive repo 綁在一起。

設定是一份 `tasks` 清單，每個 object 是一個完整的 task：`name`、`description`（要模型做什麼）、
`type`（搬什麼）、`reader`（怎麼讀文件）、`provider` / `model` / `timeout`（問誰）、`source`（讀哪裡）、`targets`（可以搬去哪裡）。

## 2. Task 類型 (Task Types)

| `type` / subcommand | 讀 `source` | `metadata` 要求 | 搬到所選 target 的檔案 |
| --- | --- | --- | --- |
| `classify` | 遞迴 | 自由的 JSON object，只記在 log | 原檔 |
| `date` | flat | 必須有 `date`（`YYYY-MM-DD`，民國年 +1911，不可未來）；文件沒印日期時填 `"N/A"` | 原檔 + `metadata` 當 `.json` sidecar，進 target 的 `{yyyy}/{mm}` |

每張影像一次模型呼叫，用該 task 的 model：送出影像、組好的 prompt 與 agentSDK 的 `mv` tool。
prompt 由 task `description` + target 清單 + 該 type 的結果格式組成；模型以一次
`mv({"target": "<name>", "metadata": {...}})` 回答。`target` 是 target name 的 enum，模型只能挑名稱，
搬哪個檔與實際路徑由程式決定。模型沒有呼叫 `mv` 時檔案留在原處，log 印出模型的說明。

日期格式：新加坡、台灣、香港、馬來西亞的收據一律 **DD/MM/YYYY**（`12/01/2026` 是 1 月 12 日），
美國才是 MM/DD/YYYY。這條規則寫在 `date` 型別的結果格式裡，適用於每個 date task。

文件上完全沒有日期時（例如只顯示金額的轉帳截圖），模型填 `"N/A"`；程式改用**照片本身的時間戳**
歸檔，並在 sidecar 的 `date_source` 記錄 `"file_mtime"`（文件上有日期時記 `"document"`），
讓日後讀 sidecar 的人分得清日期的來源。

### 讀取方式 (Readers)

`reader` 決定模型收到的是影像還是在本機抽好的文字；分類與 metadata 一律由 task 的 model 完成。

| `reader` | 讀的檔案 | 模型收到 | 需要 |
| --- | --- | --- | --- |
| `vision`（預設） | jpg、png、webp、heic | 影像 | vision model |
| `pdftotext` | pdf（有文字層） | 保留版面的文字 | `brew install poppler` |
| `pp-structurev3` | 上述影像與 pdf（含掃描檔） | Markdown 與表格 | `uv tool install --python 3.11 --with paddlepaddle 'paddleocr[doc-parser]'` |

- task 只處理它的 reader 讀得了的檔案，同資料夾的其他檔案不動。
- `pdftotext` 不做 OCR：沒有文字層的掃描 PDF 該檔失敗，改用 `pp-structurev3`。加密 PDF 先以 `ocr_agent pdf run` 解密。
- `pp-structurev3` 以 CPU 執行，合成單頁樣本約 10 秒、記憶體約 2.5 GB；首次執行會下載模型權重到 `~/.paddlex`。
- 後兩者只送文字，model 不需要支援影像。

預設 seed 的每個 task 都用 `pp-structurev3`；設定檔省略 `reader` 時為 `vision`。

同一 type 可以有多個 task。預設 seed 有一個 classify 與三個 date task：

```text
inbox   (classify): receipts/tmp --> general/tmp | medical/tmp | special/tmp
general (date)    : general/tmp  --> general/{yyyy}/{mm}  (+ sidecar)
medical (date)    : medical/tmp  --> medical/{yyyy}/{mm}  (+ sidecar)
special (date)    : special/tmp  --> special/{yyyy}/{mm}  (+ sidecar)
```

## 3. 使用方式 (Usage)

所有指令預設 `dry-run`：會呼叫模型並解析目的地，但不建資料夾、不搬檔、不寫 sidecar；加 `--apply` 才執行。
進度與摘要寫 stdout，單張失敗與最終錯誤寫 stderr。

```bash
ocr_agent run --apply                     # 遍歷 tasks[], 依設定順序跑全部

ocr_agent classify --apply                # 只有一個 classify task 時可省略 --source
ocr_agent date --source ~/projects/default/pkg/receipts/medical/tmp --apply
ocr_agent date --source ~/projects/default/pkg/receipts/general/tmp --file ~/Downloads/IMG_1260.JPG   # dry-run 單張

ocr_agent run --reader pdftotext          # 這次執行改用 pdftotext 讀每個 task 的 PDF
ocr_agent classify --reader pp-structurev3 --file ~/Downloads/scan.pdf
```

type subcommand 不遍歷 tasks[]：它以 `--source` 找出該 type 中 `source` 相符的那一個 task，直接用它的設定處理。
該 type 只有一個 task 時可省略 `--source`。`--file` 改處理單一檔案（仍用該 task 的設定）。`--reader` 只在這次執行取代 task 的 `reader`。
model 與 provider 只在設定檔修改。
credential 只從環境變數或 `~/.config/ocr_agent/.env` 取得。

## 4. 設定 (Configuration)

設定檔為 `~/.config/ocr_agent/settings.json`，首次以 `ocr_agent config default`（或 `npm run run:setup`）
從內嵌的 [`settings.example.json`](config/example/settings.example.json) 產生（含三個 task 的完整 description）。
`ocr_agent config --source` 顯示每個值的來源。

```json
{
  "tasks": [
    { "name": "general", "type": "date",
      "description": "Analyze this general receipt image. ... Put these fields in metadata: {\"date\": \"YYYY-MM-DD\", \"merchant\": ...}",
      "reader": "pp-structurev3",
      "provider": "minimax", "model": "MiniMax-M3", "timeout": "10m",
      "source": "~/projects/default/pkg/receipts/general/tmp",
      "targets": [ { "name": "general_archive", "description": "Extracted ordinary receipts ...", "path": "~/projects/default/pkg/receipts/general/{yyyy}/{mm}" } ] }
  ]
}
```

| Key `tasks[].*` | 必要 | 說明 |
| --- | --- | --- |
| `name` | 是 | task 名稱，清單內唯一；用於 log |
| `description` | 是 | 要模型判讀或擷取什麼（欄位、規則）；程式會再附上 target 清單與回答格式 |
| `type` | 是 | `classify` 或 `date`；決定 subcommand、掃描方式與搬什麼 |
| `reader` | 否 | `vision`（預設）、`pdftotext` 或 `pp-structurev3`，見 [讀取方式](#讀取方式-readers) |
| `provider` | 是 | agentsdk registry 的 provider 名稱：`ollama`、`minimax`、`anthropic` … |
| `model` | 是 | 該 provider 的 model，必須支援 tool call；`reader` 為 `vision` 時還須是 vision model |
| `timeout` | 否 | 單次 HTTP timeout，預設 `10m` |
| `source` | 是 | 讀取影像的 folder；`~` 會展開；同 type 內唯一，subcommand 的 `--source` 以它選 task |
| `targets` | 是 | 至少一個；見下表 |
| `base_url` | 否 | endpoint 覆寫；留空時用 provider 自身的環境變數（`OPENAI_BASE_URL`、`MINIMAX_BASE_URL`）或預設 |

| Key `tasks[].targets[].*` | 必要 | 說明 |
| --- | --- | --- |
| `name` | 是 | 模型在 `mv` 呼叫中使用的名稱，task 內唯一 |
| `description` | 是 | 什麼文件該放這裡；模型只憑它挑選 |
| `path` | 是 | 目的 folder；`~` 會展開；`{yyyy}` / `{mm}` 由 `date` 填入，classify task 選到這種 target 時該檔失敗 |

限制：classify task 的 target 不可位於自己的 `source` 之內（遞迴掃描會重複分類）；選到檔案目前所在的 folder 時該檔失敗。
`tasks` 是陣列，只能在設定檔修改；遠端 provider 的 credential 走該 provider 的環境變數，例如 `MINIMAX_API_KEY`。

## 5. 歸檔規則 (Filing Rules)

- 檔名保留原名；同名時加 `_2`、`_3`；image 與同 stem 的 `.json` sidecar 都不覆寫。
- `date` task 的 sidecar 是 `mv` 的 `metadata`（`date` 已正規化成西元），另加 `original_filename`、`renamed_to`、`date_source`。
- 模型回覆的 `date` 若為 `"N/A"`（文件沒印日期），歸檔日改用照片時間戳，`date_source` 記 `file_mtime`；其餘記 `document`。
- provider 可能回 HTTP 200 但 `content` 為 null（payload 被上游丟掉）。這種空回應會重試最多 3 次；
  仍空則該檔失敗，不會被當成「模型沒選 target」而留在原地每晚重跑。
- 任一檔案失敗時該 task 以 exit code `1` 結束，但會繼續處理其他檔案與其他 task。
- sidecar 寫入失敗時，影像會搬回原 `source`。

## 6. 排程 (Scheduling)

pm2 排程由資料 repo `~/projects/default/ecosystem.config.js` 擁有，每個 task 一個 one-shot cron（`ocr_agent <type> --source <dir> --apply`），或一個 `ocr_agent run --apply`：
`ocr-classify` 05:00、`ocr-general` 06:20、`ocr-medical` 06:40，log 寫到 `~/.config/ocr_agent/logs/`。

## 7. 隱私與安全 (Privacy & Safety)

- Provider 是每個 task 的隱私分界：`ollama` 走本機 `localhost:11434`，影像不出本機；
  `minimax` 等遠端 provider `每張影像都會上傳`；用 `pdftotext` / `pp-structurev3` 時影像留在本機，但抽出的`全文仍會上傳`。選用遠端 provider 是使用者的明確決定，不由工具或 agent 代選。
- `source` 與 target `path` 內是不可任意刪除的真實紀錄；未經明確要求不執行 `--apply`。
- 不把 NRIC、完整卡號等敏感資訊放進檔名。

## 8. PDF 密碼解除 (PDF Unlock)

`ocr_agent pdf` 就地移除 PDF 的開啟密碼 (open password)：解密後以`同名`寫回`同一個資料夾`，保留原本的修改時間。
不呼叫任何模型，引擎是外部的 `qpdf`（`brew install qpdf`）。

### 機構批次解密 (Entity Batch Decrypt)

每家機構 (entity) 一組規則，寫在 `~/.config/ocr_agent/settings.json` 的 `pdf.entities`：

| Key `pdf.entities[].*` | 說明 |
| --- | --- |
| `name` | 機構代號，`pdf run -e <name>` 用它挑選 |
| `root_dir` | 機構資料夾路徑（支援 `~`），不遞迴 |
| `filename` | 檔名 glob，預設 `*.pdf`；同一資料夾不同密碼的檔案拆成多個 entity |
| `password_env` | 存放密碼的環境變數名稱，密碼本身`不寫`在 settings.json |

密碼值放在 `~/.config/ocr_agent/.env`（或 OS env），key 就是 `password_env` 的名稱（例如 `PDF_TW_ID`）。

1. `ocr_agent pdf run` 逐一處理每個 entity，列出資料夾內符合 `filename` 的 PDF；未加密的檔案略過 (skipped)。
2. 以 `password_env` 指向的密碼解密，覆寫同名檔案。
3. 密碼環境變數未設定的 entity 只列出待解密檔案，不視為失敗。
4. 任何檔案解密失敗（密碼錯誤、檔案損壞）時 exit code 為 1，原檔保持不變。

重複執行是冪等的：已解密的檔案下次會被略過。

```bash
ocr_agent config --file .env --update PDF_TW_ID=<身分證字號>   # 永豐、中信、玉山、郵局、元大共用
ocr_agent pdf run --dry-run           # 先看每個 entity 待解密的檔案
ocr_agent pdf run                     # 實際解密
ocr_agent pdf run -e ctbc             # 只跑一個 entity
```

### 手動解密與其他 PDF 操作 (Manual Decrypt & qpdf)

`decrypt` 不讀 entity 設定，直接指定資料夾與密碼。原地修改類（`encrypt` / `compress` / `linearize` / `rotate`）
就地覆寫並保留修改時間與權限；產生類（`merge` / `split`）輸出至指定路徑。

```bash
ocr_agent pdf decrypt -d ./statements -p <密碼> [-f "*_Estatement_*.pdf"] [--dry-run]
ocr_agent pdf encrypt a.pdf -p <密碼> [--owner-password <管理密碼>] [--bits 256]
ocr_agent pdf compress a.pdf b.pdf
ocr_agent pdf linearize a.pdf
ocr_agent pdf rotate a.pdf --spec +90                 # 例: +90, -90, 180:1-3
ocr_agent pdf merge a.pdf b.pdf -o merged.pdf
ocr_agent pdf split merged.pdf -o "part-%d.pdf" -n 1  # 每檔 1 頁
ocr_agent pdf check a.pdf
ocr_agent pdf info a.pdf [--json]
```

排程由 `~/projects/default/ecosystem.config.js` 的 `UnlockPDF Bank Statement - Daily` 任務執行（`ocr_agent pdf run`，`optional: true`）。

## 9. 開發 (Development)

```bash
npm run test     # go test ./...
npm run lint     # gofmt + go vet
npm run install  # go install . -> ocr_agent on PATH
brew install qpdf poppler # pdf 子命令, pdftotext reader 與測試都需要
```

技術結構見 [AGENTS.md](AGENTS.md)。
