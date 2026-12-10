# OCR 模型規格與硬體資源選型指南 (OCR Models & Hardware Guide)

本文件整理當前主流 OCR 模型之架構類型、應用場景與硬體資源消耗（磁碟、記憶體載入與動態推論尖峰），作為 `@pkg/ocr` 元件擴充與部署架構的選型參考。

---

## 全景規格與資源對照表 (Resource & Architecture Matrix)

| Model | 模型類型 / 架構 | 詳細作用與適用場景 | 權重大小 (Disk) | 靜態載入記憶體 (RAM) | 動態推論尖峰 (Peak RAM / VRAM) |
| --- | --- | --- | --- | --- | --- |
| **`ppocr-v4-zh`** | Mobile 輕量版<br/>*(DBNet + SVTR_LCNet)* | 針對簡體中文日常場景（標牌、證件、印刷單據）的即時文字偵測與辨識，適合 CPU 或邊緣運算環境。 | ~15 – 20 MB | ~150 – 300 MB | ~500 MB – 1 GB |
| **`ppocr-v3-cht`** | Mobile 繁中版<br/>*(繁體字典較大)* | 專為繁體中文最佳化的輕量模型，支援繁體印刷體、招牌以及常見直排（Vertical Text）文字辨識。 | ~15 – 25 MB | ~150 – 300 MB | ~500 MB – 1 GB |
| **`ppocr-v4-server-zh`** | Server 高精度版<br/>*(ResNet 骨幹)* | 伺服器端高精度辨識，具備更深的特徵提取能力，適合對準確率與召回率要求極高、硬體充裕的雲端任務。 | ~120 – 160 MB | ~500 – 800 MB | ~1.5 GB – 3 GB+ |
| **`rapidocr-builtin`** | ONNX Runtime Mobile 預設套件 | 跨平台輕量嵌入式 OCR，免安裝 PaddlePaddle 框架即可快速部署，適合打包進 Desktop App 或 Docker 服務。 | ~15 – 20 MB | ~100 – 250 MB | ~300 – 800 MB |
| **`PaddleOCR (PP-OCRv4)`** | 標準深度學習 Pipeline<br/>*(DBNet + SVTR)* | 中文 OCR 業界首選標準，整合方向分類、文字偵測與識別，專門應對身分證件、發票單據等高 Throughput 即時服務。 | ~15 – 160 MB | ~200 – 800 MB | ~500 MB – 3 GB |
| **`EasyOCR`** | PyTorch 架構<br/>*(CRAFT + ResNet/LSTM)* | 通用多語言開源套件，支援 80+ 語言混排，主要用於快速 PoC 原型開發或深度綁定 PyTorch 生態的專案。 | ~80 – 120 MB | ~800 MB – 1.5 GB | ~1.5 GB – 3 GB |
| **`Tesseract OCR (LSTM)`** | 傳統影像處理 + LSTM<br/>*(純 C++)* | 老牌離線 OCR 引擎，適合乾淨、標準掃描規格的印刷黑白公文與圖書數位化，多用於維護傳統無 GPU 離線系統。 | ~20 – 60 MB | ~50 – 150 MB | ~100 – 400 MB<br/>*(純 CPU)* |
| **`MinerU (PDF-Extract-Kit)`** | 多模型 Pipeline<br/>*(LayoutLM / YOLO + OCR)* | 專為複雜多欄排版、書籍與論文設計的文件解析工具，能自動過濾頁首頁尾，並提取公式與表格轉為 Markdown (RAG 必備)。 | ~2 GB – 5 GB | ~3 GB – 5 GB | ~6 GB – 12 GB+ |
| **`Surya`** | Vision Transformer<br/>*(SegFormer + Donut)* | 現代多語言文件 OCR，提供行級（Line-level）文字檢測、精確 Bounding Box 與閱讀順序排序（Reading Order Sorting）。 | ~1 GB – 2.5 GB | ~1.5 GB – 3 GB | ~4 GB – 8 GB |
| **`GOT-OCR2.0`** | End-to-End OCR 基礎模型<br/>*(~580M 參數)* | 端到端統一架構，無須串聯多個檢測模組，直接將一般文本、密集表格、樂譜與幾何圖形一體化輸出為 Markdown 或 LaTeX。 | ~1.2 GB – 1.5 GB | ~1.5 GB – 2.5 GB | ~3 GB – 6 GB |
| **`Qwen2.5-VL / MiniCPM-V`** | Vision-Language Model<br/>*(VLM, 2B–7B+)* | 視覺語言大模型，對極端模糊、手寫字、古籍印章具備強大常識糾錯能力；可透過 Prompt 達成「辨識 + 欄位抽取（直接輸出 JSON）」。 | ~4 GB – 16 GB+ | ~5 GB – 16 GB | ~8 GB – 24 GB+<br/>*(VRAM)* |

---

## 模型階層與選型分級 (Model Tiers)

依據運算開銷與功能複雜度，可劃分為四大層次：

```mermaid
flowchart TD
    Tier1["Tier 1: 輕量即時偵測辨識 (Mobile / Edge)<br/>ppocr-v4-zh / ppocr-v3-cht / rapidocr-builtin<br/>50-100ms · CPU 即秒回 · <1GB RAM"]
    Tier2["Tier 2: 伺服器級高精度 (Server Pipeline)<br/>ppocr-v4-server-zh / PaddleOCR / EasyOCR<br/>100-300ms · 高辨識率 · 1-3GB RAM"]
    Tier3["Tier 3: 結構化排版解析 (Document & RAG)<br/>MinerU / Surya<br/>PDF 論文排版 · 表格與公式還原 · 4-12GB RAM"]
    Tier4["Tier 4: 多模態視覺語言大模型 (VLM & E2E)<br/>GOT-OCR2.0 / Qwen2.5-VL / MiniCPM-V<br/>端到端輸出 Markdown/JSON · 手寫印章糾錯 · 需 GPU / Metal 8-24GB"]

    Tier1 --> Tier2 --> Tier3 --> Tier4
```

### 1. 輕量即時層 (Tier 1: Mobile & Edge)
- **代表模型**: `ppocr-v4-zh`, `ppocr-v3-cht`, `rapidocr-builtin`
- **特性**: 權重僅 ~15 MB，靜態載入僅需 150~300 MB，推論尖峰不到 1 GB。
- **最佳實踐**: `@pkg/ocr` 預設採用的核心架構，可在純 CPU 或 Docker 容器內極速運行，適合按鈕文字、日常截圖、收據與身分證件。

### 2. 伺服器級高精度層 (Tier 2: High Precision Server)
- **代表模型**: `ppocr-v4-server-zh`, `PaddleOCR (PP-OCRv4)`, `EasyOCR`
- **特性**: 骨幹網路換用較深之卷積層 (如 ResNet)，對模糊字元與特殊字體具備更強召回率。
- **最佳實踐**: 雲端後端批量處理、高密度發票核銷，或需要覆蓋 80+ 語言混排之原型開發。

### 3. 文件排版與結構化解析層 (Tier 3: Document Layout & RAG)
- **代表模型**: `MinerU (PDF-Extract-Kit)`, `Surya`
- **特性**: 結合 LayoutLM / YOLO 進行多欄版面分析，能主動分離頁眉、頁腳、注釋，並將表格與公式輸出為結構化資料。
- **最佳實踐**: 建立知識庫 (RAG) 預處理、學術論文與書籍數位化。

### 4. 視覺語言多模態大模型層 (Tier 4: VLM & End-to-End Foundation)
- **代表模型**: `GOT-OCR2.0`, `Qwen2.5-VL`, `MiniCPM-V`
- **特性**: 端到端直接生成 Markdown、LaTeX 或指定 JSON Schema，兼具常識推理與語境修復能力。
- **最佳實踐**: 建議搭配 Apple Silicon 原生 MLX (如 `mlx-vlm`) 或專用 GPU 伺服器以 Host 模式執行。
