// Render one board in headless Chrome over CDP, save a reference PNG and the extracted layer JSON.
// Usage: node render.mjs <index.html> <width> <height> <out.json> <out.png>
import { spawn } from 'node:child_process';
import { readFileSync, writeFileSync, mkdtempSync, rmSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { join, dirname } from 'node:path';

const [file, width, height, outJson, outPng] = process.argv.slice(2);
const W = +width, H = +height;
const CHROME = process.env.CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const port = 9300 + Math.floor(Math.random() * 500);
const prof = mkdtempSync(join(dirname(outJson), 'chrome-'));
const chrome = spawn(CHROME, ['--headless=new', `--remote-debugging-port=${port}`, `--user-data-dir=${prof}`,
  '--allow-file-access-from-files', '--hide-scrollbars', '--no-first-run', '--no-default-browser-check', 'about:blank'], { stdio: 'ignore' });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let target;
for (let i = 0; i < 50 && !target; i++) {
  try { target = (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()).find((t) => t.type === 'page'); } catch { await sleep(200); }
}
const ws = new WebSocket(target.webSocketDebuggerUrl);
await new Promise((r) => ws.addEventListener('open', r));
let id = 0; const pending = new Map();
ws.addEventListener('message', (e) => { const m = JSON.parse(e.data); if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); } });
const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });

await send('Emulation.setDeviceMetricsOverride', { width: W, height: H, deviceScaleFactor: 1, mobile: false });
await send('Page.enable');
await send('Page.navigate', { url: pathToFileURL(file).href });
await sleep(4000);
await send('Runtime.evaluate', { expression: 'document.fonts.ready.then(()=>1)', awaitPromise: true });
const ev = await send('Runtime.evaluate', { expression: readFileSync(new URL('./extract.js', import.meta.url), 'utf8'), returnByValue: true });
if (ev.result.exceptionDetails) { console.error(JSON.stringify(ev.result.exceptionDetails).slice(0, 2000)); process.exit(1); }
writeFileSync(outJson, ev.result.result.value);
const shot = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: true, clip: { x: 0, y: 0, width: W, height: H, scale: 1 } });
writeFileSync(outPng, Buffer.from(shot.result.data, 'base64'));
console.log(outJson, JSON.parse(ev.result.result.value).length, 'items');
ws.close(); chrome.kill();
await sleep(300); try { rmSync(prof, { recursive: true, force: true }); } catch {}
