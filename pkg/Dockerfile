# OCR image reading server (CPU inference, ONNXRuntime).
#
# Weights are NOT baked into the image: they live in ~/.cache/ocr/models
# bind-mounted from the host into /models, so the container and native
# launcher (scripts/serve-host.sh) share one single download.
FROM python:3.11-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        curl \
        libgomp1 \
        libgl1 \
        libglib2.0-0 \
    && rm -rf /var/lib/apt/lists/*

RUN pip install --no-cache-dir \
    rapidocr_onnxruntime \
    fastapi \
    "uvicorn[standard]" \
    python-multipart \
    pillow

WORKDIR /app
COPY server.py .

EXPOSE 8324
CMD ["python", "server.py", "serve"]
