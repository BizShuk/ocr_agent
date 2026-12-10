// pm2 (Go build, goja runtime): no require, no __dirname, no process.
//
// OCR HTTP server 的 host 模式. optional: pm2 apply 只註冊, 不啟動.
// 與容器版共用 :8324, 啟動哪一條是人的決定.
//
//   pm2 apply
//   pm2 task resume "OCR Model Server - Always"
module.exports = {
    apps: [
        // RapidOCR HTTP server on :8324. Weights live in ~/.cache/ocr/models.
        {
            name: "OCR Model Server - Always",
            namespace: "Agent",
            script: "./pkg/scripts/serve-host.sh",
            instances: 1,
            optional: true,
            env: {
                PORT: "8324",
                OCR_DEFAULT_MODEL: "ppocr-v4-zh"
            },
            max_restarts: 3
        }
    ]
};
