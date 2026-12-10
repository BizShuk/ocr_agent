# OCR — 本地影像文字辨識服務 (Image Reading Tool)

基於 RapidOCR (ONNXRuntime) 的多模型可抽換式 OCR 服務。與 `inf` 中的 `funasr` (語音辨識) 及 `ct2` (神經翻譯) 同構：容器與 host 原生啟動兩種路徑共用同一套 `server.py` 與 `~/.cache/ocr/models` 權重目錄。

特別針對中文 (繁體正體與簡體) 深度最佳化，支援動態模型抽換、自動語言路由與文字座標輸出。

---

## 什麼是 OCR 模型？ (What are Models?)

在光學字元辨識 (OCR) 領域中，「模型」是指經過大量圖像與標註資料訓練出來的**深度神經網路權重結構**。

一個現代生產級的 OCR 系統通常由三階段專職子模型串聯組成：

```mermaid
flowchart LR
    Img["輸入影像 (Image)"] --> Det["1. 文字偵測 (Detection)<br/>DBNet (找出文字方框)"]
    Det --> Cls["2. 角度分類 (Classifier)<br/>MobileNet (校正 0°/180°)"]
    Cls --> Rec["3. 文字辨識 (Recognition)<br/>SVTR / CRNN + 字典 (文字解碼)"]
    Rec --> Out["文字與座標 (Text & Boxes)"]
```

1. **文字偵測模型 (Text Detection, 如 DBNet / PP-OCRv4 Det)**:
   - 負責在整張圖片中定位文字所在的四邊形/多邊形區域 (Bounding Boxes)。
2. **文字方向分類模型 (Direction Classifier, 如 Cls)**:
   - 判斷切下來的文字行是否顛倒 (0° 或 180°)，並進行自動旋轉校正。
3. **文字識別模型 (Text Recognition, 如 SVTR / CRNN / Transformer)**:
   - 將文字切片像素序列映射為字符機率分佈，並結合**字字典集 (Character Dictionary)** 解碼為 Unicode 文字。

### 為什麼繁體中文與簡體中文需要不同模型？

- **字符集容量與字頻差異**:
  - **簡體中文 (`zh-CN`)**: 以通用規範漢字表與 GB2312/GB18030 為主，常用字典約收錄 6,600 多字。
  - **繁體中文 (`zh-TW` / `zh-HK`)**: 涵蓋 Big5、香港增補字符集 (HKSCS) 及常用國字標準字體，字典需要涵蓋 12,000 字以上。
- **筆畫複雜度與字形歧義**:
  - 繁體字筆畫更為密集（例如「鬱」、「龜」、「靈」），若使用專為簡體訓練的識別模型，模型容易出現筆畫沾黏混淆，或直接強制將繁體字映射到簡體字形（例如「發」辨識成「发」、「體」辨識成「体」）。
- **專屬繁體字典 (`chinese_cht_dict.txt`) 與權重**:
  - 本服務提供 `ppocr-v3-cht`，搭載 12,000+ 繁體字專用字典與識別權重，確保香港、台灣繁體正體字在筆畫精細度與用字上的百分之百保真。

---

## 模型從哪裡下載？ (Where are Models Downloaded From?)

本服務的模型由 `config/models.json` 聲明配置，主要來源包含：

1. **Hugging Face Hub**:
   - `SWHL/RapidOCR`: RapidAI 官方維護之 ONNX 模型儲存庫（包含 PP-OCRv4 偵測器、簡體/英文辨識器、高精 Server 模型）。
   - `cycloneboy/chinese_cht_PP-OCRv3_rec_infer`: 專門針對繁體中文微調輸出之 ONNX 權重與 `chinese_cht_dict.txt`。
2. **PaddleOCR 官方模型倉庫 (Baidu BOS CDN)**:
   - 百度飛槳官方發佈之標準模型與多語言模型庫 (`paddleocr.bj.bcebos.com`)。
3. **ModelScope (魔搭社群)**:
   - 阿里雲開源模型中心鏡像源。

下載後的權重集中存放在 `${HOME}/.cache/ocr/models/<model-name>/`，Docker 容器透過 bind mount 映射至 `/models`，兩端共用同一下載成果。

---

## 啟動方式 (Start)

```bash
# 1. Host 本地執行 (自動建立 venv，監聽 127.0.0.1:8324)
pnpm run dev
# 或指定環境變數
OCR_DEFAULT_MODEL=ppocr-v3-cht ./scripts/serve-host.sh

# 2. Docker Compose (在 inf 根目錄)
pnpm run deploy:ocr
pnpm run destroy:ocr

# 3. 預先下載指定模型 (亦可在初次請求時自動即時下載)
./scripts/download.sh ppocr-v4-zh
./scripts/download.sh ppocr-v3-cht
./scripts/download.sh all
```

---

## API 端點規格 (API Endpoints)

| 方法 | 路徑 | 說明 |
| --- | --- | --- |
| `POST` | `/v1/ocr` | 圖片檔案上傳辨識 (Multipart/form-data) |
| `POST` | `/v1/ocr/json` | Base64 或圖片 URL 辨識 (JSON) |
| `GET` | `/v1/models` | 列出所有支援模型與下載狀態 (OpenAI 相容) |
| `GET` | `/health` | 健康檢查 (已載入模型、裝置狀態) |

### 1. 圖片檔案上傳辨識

```bash
# 一般簡體/英文辨識
curl -X POST http://localhost:8324/v1/ocr \
  -F "file=@sample.png"

# 指定繁體中文模型
curl -X POST http://localhost:8324/v1/ocr \
  -F "file=@taiwan_doc.jpg" \
  -F "model=ppocr-v3-cht"

# 或透過 language 提示自動路由至繁體模型 (zh-TW, zh-HK, cht)
curl -X POST http://localhost:8324/v1/ocr \
  -F "file=@hk_receipt.jpg" \
  -F "language=zh-TW" \
  -F "response_format=verbose_json"
```

回傳範例 (`response_format=json`):
```json
{
  "model": "ppocr-v3-cht",
  "text": "中華民國外交部領事事務局\n護照申辦須知",
  "lines": [
    {"text": "中華民國外交部領事事務局", "confidence": 0.9821},
    {"text": "護照申辦須知", "confidence": 0.9904}
  ],
  "duration": 0.145
}
```

### 2. 模型清單 (`GET /v1/models`)

```bash
curl -s http://localhost:8324/v1/models | jq .
```

---

## 模型清單 (Model Catalog)

| 模型 ID | 類型 | 適用語言 | 大小 | 說明 |
| --- | --- | --- | --- | --- |
| `ppocr-v4-zh` | 輕量端側 | 簡體中文 (`zh-CN`), 英文 (`en`) | ~16 MB | 🏆 **預設通用首選**：速度最快、記憶體耗能極低 |
| `ppocr-v3-cht` | 專用辨識 | 繁體中文 (`zh-TW`, `zh-HK`), 英文 | ~16 MB | 🇹🇼 **繁體中文首選**：搭載 12,000+ 繁體 Big5 字表，杜絕缺字與筆劃誤判 |
| `ppocr-v4-server-zh` | 服務器級 | 簡體中文, 英文 | ~100 MB | **高精度推薦**：較大參數量，適合證件、表格與複雜報表 |
| `rapidocr-builtin` | 內建 | 簡體中文, 英文 | - | RapidOCR 套件內建模組，不需下載外部權重 |

完整業界模型架構、記憶體載入與動態推論資源對照見 [docs/models.md](docs/models.md)。

---

## 環境變數 (Environment Variables)

| 變數 | 預設值 | 說明 |
| --- | --- | --- |
| `OCR_MODELS_DIR` | `~/.cache/ocr/models` | 權重檔案存放目錄 (容器內為 `/models`) |
| `OCR_MODELS_FILE` | `config/models.json` | 模型定義與下載設定來源 |
| `OCR_DEFAULT_MODEL` | `ppocr-v4-zh` | 請求未指定時採用的預設模型 |
| `OCR_DEVICE` | `cpu` | 推論硬體 (ONNXRuntime CPU 最佳化) |
| `OCR_HOST` / `OCR_PORT` | `0.0.0.0` / `8324` | 服務監聽 IP 與埠號 (對齊 `port-usage` public 段) |
