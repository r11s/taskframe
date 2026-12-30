// Helpers of the browser tests: a small web server for frontend/, the page with the stand-in for Wails, and checks.
import assert from "node:assert/strict";
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const frontend = path.join(here, "..", "..", "frontend");
const mock = await readFile(path.join(here, "mock-wails.js"), "utf8");
const types = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png", ".json": "application/json" };

// serve starts the web server for frontend/ on a free port.
export async function serve() {
  const server = createServer(async (req, res) => {
    const url = new URL(req.url, "http://localhost");
    const file = path.join(frontend, path.normalize(decodeURIComponent(url.pathname === "/" ? "/index.html" : url.pathname)));
    if (!file.startsWith(frontend)) { res.writeHead(403).end(); return; }
    try {
      const data = await readFile(file);
      res.writeHead(200, { "Content-Type": types[path.extname(file)] || "application/octet-stream" }).end(data);
    } catch { res.writeHead(404).end(); }
  });
  await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
  return { url: `http://127.0.0.1:${server.address().port}/`, close: () => server.close() };
}

// A page with the window of TaskFrame. options: path (query), width, height, scheme, lang, mock (JavaScript that is added
// to mock-wails.js: it can change the data in s, like s.info or s.handlers), wait (ms after loading).
export async function openPage(ctx, options = {}) {
  const { browser, base } = ctx;
  const context = await browser.newContext({
    viewport: { width: options.width || 1000, height: options.height || 680 },
    locale: options.lang || "en-US",
    colorScheme: options.scheme || "light",
  });
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", e => errors.push(String(e)));
  page.on("console", m => { if (m.type() === "error") errors.push(m.text()); });
  await page.route("**/wails/runtime.js", route => route.fulfill({ contentType: "text/javascript", body: mock + (options.mock || "") }));
  await page.goto(base + (options.path || ""));
  await page.waitForTimeout(options.wait ?? 500);
  const h = {
    page, errors, context,
    text: selector => page.evaluate(s => document.querySelector(s)?.textContent, selector),
    visible: selector => page.evaluate(s => { const e = document.querySelector(s); return !!e && e.getClientRects().length > 0; }, selector),
    css: (selector, prop) => page.evaluate(([s, p]) => getComputedStyle(document.querySelector(s))[p], [selector, prop]),
    prop: (selector, prop) => page.evaluate(([s, p]) => document.querySelector(s)[p], [selector, prop]),
    calls: () => page.evaluate("__s.calls.map(c => c[0])"),
    callsFull: () => page.evaluate("__s.calls"),
    view: () => page.evaluate("document.body.dataset.view"),
    // the list on the left: group heads and tasks, as text ("  Log ✓", "  Name *" for the selected one)
    items: () => page.evaluate(() => [...document.querySelectorAll("#list .group-head, #list .item")].map(e => (e.classList.contains("item")
      ? "  " + e.querySelector(".item-title").textContent + (e.querySelector(".mark").textContent ? " " + e.querySelector(".mark").textContent : "") + (e.getAttribute("aria-current") === "true" ? " *" : "") + (e.disabled ? " (off)" : "")
      : e.textContent))),
    emit: async (name, data) => { await page.evaluate(([n, d]) => window.__emit(n, d), [name, data]); await page.waitForTimeout(120); },
    click: async (selector, wait = 120) => { await page.click(selector); await page.waitForTimeout(wait); },
    settle: (ms = 120) => page.waitForTimeout(ms),
    close: () => context.close(),
  };
  return h;
}

// Two lists are equal, with the message that names the place of the check.
export const same = (actual, expected, message) => assert.deepEqual(actual, expected, message);
export const ok = (value, message) => assert.ok(value, message);
export const is = (actual, expected, message) => assert.equal(actual, expected, message);
export const noErrors = h => assert.deepEqual(h.errors, [], "errors in the page");
