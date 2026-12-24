---
name: ocr_agent
description: >
    Use when starting the OCR HTTP server in ~/projects/tools/ocr_agent with
    pnpm, reading text from an image on port 8324, or running the ocr_agent
    filing CLI, including when inf-model points here to start it. Triggers on: "dev:ocr", "8324", "ppocr", "/v1/ocr",
    "ocr_agent run", "ocr_agent classify", "ocr_agent date", "start ocr",
    "pdftotext", "PP-StructureV3".
    PDF password removal and qpdf operations live in the ocr_agent-pdf skill.
---

# ocr_agent

這個 repo 有兩條互不呼叫的路徑. 從圖片讀出文字走 HTTP server `:8324`. 依 task 把影像歸檔走 Go CLI `ocr_agent`. CLI 問的是 task 設定的 provider, 不打 `:8324`.
認字的請求形狀, model 與怎麼讀回應由 **REQUIRED SUB-SKILL:** `inf-model` 擁有 (`references/ocr.md`). 本技能不複述.

## 認字

在 `~/projects/tools/ocr_agent`:

```bash
pnpm run dev:ocr
curl -fsS -m 3 http://127.0.0.1:8324/health
```

`dev:ocr` 跑 `pkg/scripts/serve-host.sh`, 聽 `0.0.0.0:8324`. 容器版 `pnpm run deploy:docker` 搶同一個 `8324`, 兩邊只開一個. `pnpm run deploy` 只做 `pm2 apply`, 不啟動. 常駐用 `pm2 apply --with "Model Server OCR - Always"`.

server 行程上的 CLI 只有 `serve`, `pull`, `list`. `pnpm run dev:ocr` 與 `pnpm run run:download` 已經包住前兩個. 沒有「送一張圖去認」的子命令. health 過了之後, 認字的 `curl` 以 `inf-model` 的 `references/ocr.md` 為準.

前景 Ctrl-C 停. `pnpm run stop:host` 殺 host process, `pnpm run stop:docker` 停容器.

## 歸檔 CLI

`pnpm run dev` 是 `go run .`, 不起 OCR server. `pnpm run install` 把 `ocr_agent` 放到 PATH. 預設 dry-run, 有 `--apply` 才搬檔.

```bash
pnpm run dev -- config default
pnpm run dev -- run
pnpm run dev -- classify --apply
pnpm run dev -- date --source ~/projects/default/pkg/receipts/medical/tmp
```

`--reader pdftotext` 讀有文字層的 PDF, `--reader pp-structurev3` 在本機 OCR 影像與掃描 PDF; 省略時用 task 的 `reader`, 預設 `vision`. 兩者都只換讀法, 抽出的文字仍送到 task 的 provider.

設定在 `~/.config/ocr_agent/settings.json`. provider 的 key 在環境變數或 `~/.config/ocr_agent/.env`. task 形狀, `--source` 與 `--file` 以 repo 根的 `README.md` 為準.

## 常見錯誤

- 用 `ocr_agent run` 認一張圖的字. 那條 CLI 不連 `:8324`.
- 把 `pnpm run dev` 或 `pnpm run deploy` 當成 OCR server 已起來.
- host 與 `deploy:docker` 同時佔 `8324`.
- 在這裡重寫認字的 request. 那份契約在 `inf-model`.
