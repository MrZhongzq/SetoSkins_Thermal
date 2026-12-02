// 开发用: 在电脑浏览器里跑 WebUI, ksu.exec 经 adb 转发到真机以 root 执行。
// 用法: node tests/webui/bridge.js [端口=8765]   设备 serial 取 SETO_DEVICE 或 out/.device
// 只监听 127.0.0.1: 这个服务能在手机上执行任意 root 命令, 绝不能暴露到局域网。
"use strict";
const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");
const { spawn } = require("node:child_process");

const ROOT = path.resolve(__dirname, "..", "..");
const WEBROOT = path.join(ROOT, "SetoSkins", "webroot");
const PORT = Number(process.argv[2] || 8765);
let DEVICE = "";

const SHIM = `<script>
window.ksu = { exec(cmd, opts, cb) {
  fetch("/__exec", { method: "POST", body: cmd })
    .then(r => r.json()).then(j => window[cb](j.errno, j.stdout, j.stderr))
    .catch(e => window[cb](1, "", String(e)));
} };
</script>`;

const TYPES = { ".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css" };

function execOnDevice(cmd) {
  return new Promise((resolve) => {
    const p = spawn("adb", ["-s", DEVICE, "shell", "-T", "su"], { windowsHide: true });
    let stdout = "", stderr = "";
    p.stdout.on("data", (d) => (stdout += d));
    p.stderr.on("data", (d) => (stderr += d));
    // Windows 上的 adb shell 即使加 -T 也会把 \n 转成 \r\n, 还原成 ksu.exec 的原样输出
    const lf = (t) => t.replace(/\r\n/g, "\n");
    p.on("close", (code) => resolve({ errno: code ?? 1, stdout: lf(stdout), stderr: lf(stderr) }));
    p.stdin.end(cmd + "\n");
  });
}

// 只接受本页发起的请求: Host 必须是 127.0.0.1/localhost:端口 (防 DNS rebinding),
// Origin 必须同源 (浏览器里任何网页都能对 127.0.0.1 发 simple POST, 不校验就等于把手机 root 交出去)
function isAllowedRequest(req, port) {
  const host = req.headers.host || "";
  const origin = req.headers.origin;
  const allowed = [`127.0.0.1:${port}`, `localhost:${port}`];
  if (!allowed.includes(host)) return false;
  return origin !== undefined && allowed.some((h) => origin === `http://${h}`);
}

function main() {
  DEVICE = process.env.SETO_DEVICE || fs.readFileSync(path.join(ROOT, "out", ".device"), "utf8").trim();
  http.createServer(async (req, res) => {
    if (req.method === "POST" && req.url === "/__exec") {
      if (!isAllowedRequest(req, PORT)) { res.writeHead(403); res.end(); return; }
      let body = "";
      req.on("data", (d) => (body += d));
      req.on("end", async () => {
        const r = await execOnDevice(body);
        console.log(`[exec errno=${r.errno}] ${body.slice(0, 160).replace(/\n/g, " ")}`);
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify(r));
      });
      return;
    }
    const rel = decodeURIComponent(req.url.split("?")[0]).replace(/^\/+/, "") || "index.html";
    const file = path.resolve(WEBROOT, rel);
    if (!file.startsWith(WEBROOT) || !fs.existsSync(file)) { res.writeHead(404); res.end(); return; }
    let data = fs.readFileSync(file);
    if (rel === "index.html") data = Buffer.from(data.toString("utf8").replace("<script", SHIM + "\n<script"));
    res.writeHead(200, { "Content-Type": TYPES[path.extname(file)] || "application/octet-stream" });
    res.end(data);
  }).listen(PORT, "127.0.0.1", () => console.log(`WebUI bridge: http://127.0.0.1:${PORT}/  device=${DEVICE}`));
}

if (require.main === module) main();
module.exports = { isAllowedRequest };
