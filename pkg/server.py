#!/usr/bin/env python3
"""OCR 影像文字辨識服務 (Image Reading Tool) — 多模型抽換、繁簡中文支援。

架構設計與 inf 的 funasr / ct2 同構：
1. 模型目錄由 config/models.json 宣告驅動，新增或抽換模型只需編輯 JSON。
2. 容器與 host 原生啟動共用 ~/.cache/ocr/models 目錄，下載只需執行一次。
3. 支援簡體中文 (PP-OCRv4) 與繁體中文 (PP-OCRv3 繁體專用字典與權重) 快速切換。

HTTP 端點:
    POST /v1/ocr         支援 Multipart file 上傳或 JSON Base64/URL 影像辨識
    GET  /v1/models      列出可用模型 catalog、支援語言與下載/就緒狀態
    GET  /health         健康檢查 (liveness, loaded models, device)

CLI:
    python server.py serve                  # 啟動服務 (預設 0.0.0.0:8324)
    python server.py pull <model-name>      # 預載或下載指定模型權重
    python server.py list                   # 列出所有模型狀態
"""

import argparse
import base64
import io
import json
import logging
import os
import sys
import time
import urllib.request
from pathlib import Path
from typing import Any, Dict, List, Optional

logging.basicConfig(
    level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s: %(message)s"
)
logger = logging.getLogger("ocr")

COMPONENT_DIR = Path(__file__).resolve().parent
MODELS_DIR = Path(
    os.environ.get("OCR_MODELS_DIR", Path.home() / ".cache" / "ocr" / "models")
)
MODELS_FILE = Path(
    os.environ.get("OCR_MODELS_FILE", COMPONENT_DIR / "config" / "models.json")
)
def load_catalog() -> Dict[str, Any]:
    """讀取 models.json 模型配置表。"""
    if not MODELS_FILE.exists():
        logger.warning("Models file not found at %s", MODELS_FILE)
        return {"models": {}}
    with open(MODELS_FILE, encoding="utf-8") as f:
        return json.load(f)


CATALOG = load_catalog()
DEFAULT_MODEL = os.environ.get(
    "OCR_DEFAULT_MODEL", CATALOG.get("default_model", "ppocr-v4-zh")
)
DEVICE = os.environ.get("OCR_DEVICE", "cpu")

MODEL_REGISTRY: Dict[str, Any] = {}

MODEL_CONFIGS = {
    name: cfg
    for name, cfg in CATALOG.get("models", {}).items()
    if cfg.get("enabled", True)
}


def is_model_downloaded(model_name: str) -> bool:
    """檢查模型所需檔案是否已存在於本地磁碟。"""
    if model_name not in MODEL_CONFIGS:
        return False
    cfg = MODEL_CONFIGS[model_name]
    if cfg.get("use_builtin", False):
        return True
    target_dir = MODELS_DIR / model_name
    files = cfg.get("files", {})
    if not files:
        return True
    return all((target_dir / fname).exists() for fname in files)


def download_file(url: str, dest: Path) -> None:
    """從網路下載單一權重或字表檔案。"""
    dest.parent.mkdir(parents=True, exist_ok=True)
    temp_dest = dest.with_suffix(dest.suffix + ".tmp")
    logger.info("Downloading %s -> %s ...", url, dest.name)
    headers = {"User-Agent": "inf-ocr/1.0"}
    req = urllib.request.Request(url, headers=headers)
    with urllib.request.urlopen(req, timeout=60) as resp, open(temp_dest, "wb") as out:
        chunk_size = 1024 * 1024
        downloaded = 0
        while True:
            chunk = resp.read(chunk_size)
            if not chunk:
                break
            out.write(chunk)
            downloaded += len(chunk)
    temp_dest.rename(dest)
    logger.info("Downloaded %s (%.2f MB)", dest.name, downloaded / (1024 * 1024))


def ensure_model_downloaded(model_name: str) -> None:
    """確保模型檔案已備妥，未下載時自動抓取。"""
    if model_name not in MODEL_CONFIGS:
        raise ValueError(
            f"Unknown model '{model_name}'. Available: {list(MODEL_CONFIGS)}"
        )
    cfg = MODEL_CONFIGS[model_name]
    if cfg.get("use_builtin", False):
        return

    target_dir = MODELS_DIR / model_name
    target_dir.mkdir(parents=True, exist_ok=True)

    for filename, url in cfg.get("files", {}).items():
        file_path = target_dir / filename
        if not file_path.exists():
            download_file(url, file_path)


def load_model(model_name: str):
    """延遲載入模型實例至記憶體。"""
    if model_name in MODEL_REGISTRY:
        return MODEL_REGISTRY[model_name]

    if model_name not in MODEL_CONFIGS:
        raise ValueError(
            f"Unknown model '{model_name}'. Available: {list(MODEL_CONFIGS)}"
        )

    ensure_model_downloaded(model_name)
    cfg = MODEL_CONFIGS[model_name]

    try:
        from rapidocr_onnxruntime import RapidOCR
    except ImportError:
        try:
            from rapidocr import RapidOCR
        except ImportError as e:
            raise RuntimeError(
                "RapidOCR engine not installed. Run: pip install rapidocr_onnxruntime"
            ) from e

    logger.info("Initializing OCR engine for '%s' ...", model_name)
    t0 = time.time()

    if cfg.get("use_builtin", False):
        engine = RapidOCR()
    else:
        target_dir = MODELS_DIR / model_name
        det_path = target_dir / cfg["det_file"] if "det_file" in cfg else None
        rec_path = target_dir / cfg["rec_file"] if "rec_file" in cfg else None
        cls_path = target_dir / cfg["cls_file"] if "cls_file" in cfg else None
        keys_path = target_dir / cfg["keys_file"] if "keys_file" in cfg else None

        init_kwargs = {}
        if det_path and det_path.exists():
            init_kwargs["det_model_path"] = str(det_path)
        if rec_path and rec_path.exists():
            init_kwargs["rec_model_path"] = str(rec_path)
        if cls_path and cls_path.exists():
            init_kwargs["cls_model_path"] = str(cls_path)
        if keys_path and keys_path.exists():
            init_kwargs["rec_keys_path"] = str(keys_path)

        engine = RapidOCR(**init_kwargs)

    elapsed = time.time() - t0
    logger.info("Model '%s' initialized in %.2fs", model_name, elapsed)
    MODEL_REGISTRY[model_name] = engine
    return engine


def resolve_model_name(requested_model: Optional[str], language: Optional[str]) -> str:
    """依據指定模型或語言提示解析最終採用的模型名稱。"""
    if requested_model and requested_model in MODEL_CONFIGS:
        return requested_model

    # 語言路由智慧切換：若請求包含繁體特徵，自動推薦繁體中文模型
    if language:
        lang_lower = language.lower()
        if any(
            t in lang_lower
            for t in ["zh-tw", "zh-hk", "zh-mo", "cht", "traditional", "繁體", "正體"]
        ):
            if "ppocr-v3-cht" in MODEL_CONFIGS:
                return "ppocr-v3-cht"
        elif any(s in lang_lower for s in ["zh-cn", "sim", "simplified", "簡體"]):
            if "ppocr-v4-zh" in MODEL_CONFIGS:
                return "ppocr-v4-zh"

    if DEFAULT_MODEL in MODEL_CONFIGS:
        return DEFAULT_MODEL
    return next(iter(MODEL_CONFIGS.keys()))


def perform_ocr(
    engine, image_bytes: bytes
) -> Dict[str, Any]:
    """執行 OCR 並結構化輸出結果。"""
    t0 = time.time()
    result, elapse_list = engine(image_bytes)
    duration = round(time.time() - t0, 3)

    if not result:
        return {
            "text": "",
            "lines": [],
            "blocks": [],
            "duration": duration,
        }

    lines = []
    blocks = []
    text_pieces = []

    for item in result:
        # RapidOCR 回傳: [box, text, score]
        # box 格式為 4 個角座標: [[x1, y1], [x2, y2], [x3, y3], [x4, y4]]
        box = item[0]
        text = str(item[1]).strip()
        score = round(float(item[2]), 4)

        if text:
            text_pieces.append(text)
            lines.append({"text": text, "confidence": score})
            blocks.append({"box": box, "text": text, "confidence": score})

    full_text = "\n".join(text_pieces)
    return {
        "text": full_text,
        "lines": lines,
        "blocks": blocks,
        "duration": duration,
    }


def build_app():
    """建構 FastAPI 應用實例。"""
    from fastapi import FastAPI, File, Form, HTTPException, UploadFile
    from fastapi.middleware.cors import CORSMiddleware
    from fastapi.responses import JSONResponse, PlainTextResponse
    from pydantic import BaseModel

    app = FastAPI(
        title="Inf OCR Service",
        description="多模型可抽換之影像文字辨識服務 (支援繁簡中文與多語言)",
        version="1.0.0",
    )

    app.add_middleware(
        CORSMiddleware,
        allow_origins=["*"],
        allow_credentials=True,
        allow_methods=["*"],
        allow_headers=["*"],
    )

    class OCRJsonRequest(BaseModel):
        image: str  # URL or Base64 data URI
        model: Optional[str] = None
        language: Optional[str] = None
        response_format: Optional[str] = "json"  # json | verbose_json | text

    def decode_image_input(image_str: str) -> bytes:
        if image_str.startswith("http://") or image_str.startswith("https://"):
            req = urllib.request.Request(image_str, headers={"User-Agent": "inf-ocr/1.0"})
            with urllib.request.urlopen(req, timeout=15) as resp:
                return resp.read()
        if "," in image_str:
            image_str = image_str.split(",", 1)[1]
        return base64.b64decode(image_str)

    @app.post("/v1/ocr")
    async def ocr_endpoint(
        file: Optional[UploadFile] = File(None),
        model: Optional[str] = Form(None),
        language: Optional[str] = Form(None),
        response_format: Optional[str] = Form("json"),
    ):
        """處理 Multipart 檔案上傳之 OCR 請求。"""
        if not file:
            raise HTTPException(status_code=400, detail="Missing image file")

        target_model = resolve_model_name(model, language)
        try:
            image_bytes = await file.read()
            engine = load_model(target_model)
            res = perform_ocr(engine, image_bytes)
            res["model"] = target_model

            logger.info(
                "OCR done: model=%s file=%s bytes=%d chars=%d elapsed=%.3fs",
                target_model,
                file.filename,
                len(image_bytes),
                len(res["text"]),
                res["duration"],
            )

            if response_format == "text":
                return PlainTextResponse(res["text"])
            if response_format == "verbose_json":
                return JSONResponse(res)
            return JSONResponse(
                {
                    "model": target_model,
                    "text": res["text"],
                    "lines": res["lines"],
                    "duration": res["duration"],
                }
            )
        except Exception as e:
            logger.error("OCR process error: %s", e)
            raise HTTPException(status_code=500, detail=str(e)) from e

    @app.post("/v1/ocr/json")
    async def ocr_json_endpoint(payload: OCRJsonRequest):
        """處理 JSON (Base64 或 URL) 之 OCR 請求。"""
        target_model = resolve_model_name(payload.model, payload.language)
        try:
            image_bytes = decode_image_input(payload.image)
            engine = load_model(target_model)
            res = perform_ocr(engine, image_bytes)
            res["model"] = target_model

            logger.info(
                "OCR done (JSON): model=%s bytes=%d chars=%d elapsed=%.3fs",
                target_model,
                len(image_bytes),
                len(res["text"]),
                res["duration"],
            )

            if payload.response_format == "text":
                return PlainTextResponse(res["text"])
            if payload.response_format == "verbose_json":
                return JSONResponse(res)
            return JSONResponse(
                {
                    "model": target_model,
                    "text": res["text"],
                    "lines": res["lines"],
                    "duration": res["duration"],
                }
            )
        except Exception as e:
            logger.error("OCR JSON process error: %s", e)
            raise HTTPException(status_code=500, detail=str(e)) from e

    @app.get("/v1/models")
    async def list_models():
        """列出所有配置之模型清單與就緒狀態 (對齊 OpenAI / ct2 模型列表格式)。"""
        return JSONResponse(
            {
                "object": "list",
                "data": [
                    {
                        "id": name,
                        "object": "model",
                        "owned_by": "ocr",
                        "name": cfg.get("name", name),
                        "languages": cfg.get("languages", []),
                        "size": cfg.get("size", "unknown"),
                        "description": cfg.get("description", ""),
                        "ready": is_model_downloaded(name),
                        "loaded": name in MODEL_REGISTRY,
                    }
                    for name, cfg in MODEL_CONFIGS.items()
                ],
            }
        )

    @app.get("/health")
    async def health():
        """健康檢查端點。"""
        return {
            "status": "ok",
            "device": DEVICE,
            "models_loaded": list(MODEL_REGISTRY.keys()),
            "models_available": list(MODEL_CONFIGS.keys()),
            "default_model": DEFAULT_MODEL,
            "models_dir": str(MODELS_DIR),
        }

    return app


def main():
    parser = argparse.ArgumentParser(description="OCR Image Reading API Server")
    parser.add_argument(
        "command",
        nargs="?",
        default="serve",
        choices=["serve", "pull", "list"],
        help="執行命令: serve (啟動服務), pull (下載模型), list (列出模型)",
    )
    parser.add_argument("model", nargs="?", help="pull 指定的模型名稱")
    parser.add_argument("--host", default=os.environ.get("OCR_HOST", "0.0.0.0"))
    parser.add_argument(
        "--port", type=int, default=int(os.environ.get("OCR_PORT", 8324))
    )
    args = parser.parse_args()

    if args.command == "list":
        print(f"Models Directory: {MODELS_DIR}")
        print(f"{'MODEL ID':<22} {'READY':<8} {'SIZE':<10} {'LANGUAGES':<20} {'NAME'}")
        print("-" * 80)
        for name, cfg in MODEL_CONFIGS.items():
            ready = "YES" if is_model_downloaded(name) else "NO"
            langs = ",".join(cfg.get("languages", []))
            size = cfg.get("size", "-")
            print(f"{name:<22} {ready:<8} {size:<10} {langs:<20} {cfg.get('name', '')}")
        return

    if args.command == "pull":
        target = args.model or DEFAULT_MODEL
        if target == "all":
            for name in MODEL_CONFIGS:
                logger.info("Pulling model '%s'...", name)
                ensure_model_downloaded(name)
            logger.info("All models downloaded successfully.")
            return

        if target not in MODEL_CONFIGS:
            logger.error("Unknown model '%s'. Available: %s", target, list(MODEL_CONFIGS))
            sys.exit(2)
        logger.info("Pulling model '%s'...", target)
        ensure_model_downloaded(target)
        logger.info("Model '%s' is ready at %s", target, MODELS_DIR / target)
        return

    # serve
    import uvicorn

    logger.info("Starting OCR API server on http://%s:%s (device=%s)", args.host, args.port, DEVICE)
    logger.info("Configured models: %s", list(MODEL_CONFIGS.keys()))
    app = build_app()
    uvicorn.run(app, host=args.host, port=args.port)


if __name__ == "__main__":
    main()
