import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { lstat, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, parse, resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";

const debugPort = 9331;
const sourceRoot = await mkdtemp(join(tmpdir(), "superlink-gui-"));
const destinationRoot = await mkdtemp(join(process.cwd(), "superlink-gui-"));
const source = join(sourceRoot, "测试资料");
const destination = join(destinationRoot, source[0], source.slice(parse(source).root.length));
const filename = "资料.txt";
const data = "SuperLink GUI smoke test";
let app;
let socket;
let exitCode;
let nextID = 0;

try {
  await mkdir(source);
  await writeFile(join(source, filename), data);
  app = spawn(resolve("superlink-gui.exe"), [source], {
    env: {
      ...process.env,
      WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS: "--remote-debugging-port=" + debugPort,
      WEBVIEW2_USER_DATA_FOLDER: join(sourceRoot, "webview"),
    },
    stdio: "inherit",
  });
  app.on("exit", (code) => { exitCode = code; });

  const page = await until("WebView2 page", async () => {
    const response = await fetch("http://127.0.0.1:" + debugPort + "/json/list");
    const targets = await response.json();
    return targets.find((target) => target.type === "page" && target.title === "SuperLink");
  }, 45000);
  socket = new WebSocket(page.webSocketDebuggerUrl);
  await once(socket, "open", { signal: AbortSignal.timeout(5000) });

  await until("GUI ready", () => evaluate("document.querySelector('#source')?.disabled === false"));
  assert.equal(await evaluate("document.querySelector('#source').value"), source);
  await evaluate("const folder = document.querySelector('#destination'); folder.value = "
    + JSON.stringify(destinationRoot) + "; folder.dispatchEvent(new Event('input')); "
    + "window.migrationStages = []; window.runtime.EventsOn('superlink:progress', update => window.migrationStages.push(update.stage)); "
    + "document.querySelector('#primary').click()");
  await until("path preview", () => evaluate("document.querySelector('#primary').textContent === '开始迁移'"));
  assert.equal(await evaluate("document.querySelector('#preview').textContent"), destination);

  await evaluate("document.querySelector('#primary').click()");
  assert.equal(await evaluate("document.querySelector('#confirm').open"), true);
  assert.equal(await evaluate("document.querySelector('#confirm-destination').textContent"), destination);
  await evaluate("document.querySelector('#confirm [value=cancel]').click()");
  assert.equal(await evaluate("document.querySelector('#confirm').open"), false);
  await assert.rejects(lstat(destination), { code: "ENOENT" });

  await evaluate("document.querySelector('#primary').click(); document.querySelector('#confirm [value=migrate]').click()");
  await until("migration result", () => evaluate(
    "document.querySelector('#status').dataset.tone === 'success' || "
    + "document.querySelector('#status').dataset.tone === 'error'",
  ));
  const outcome = await evaluate("document.querySelector('#status').dataset.tone");
  assert.equal(outcome, "success", await evaluate("document.querySelector('#status-detail').textContent"));
  assert.deepEqual(await evaluate("window.migrationStages"), ["copying", "switching", "cleaning"]);
  assert.equal((await lstat(source)).isSymbolicLink(), true);
  assert.equal(await readFile(join(source, filename), "utf8"), data);
  assert.equal(await readFile(join(destination, filename), "utf8"), data);
  console.log("Wails opened, previewed the destination, honored cancellation, and migrated through the GUI.");
} finally {
  socket?.close();
  if (app && exitCode === undefined) {
    const stopped = once(app, "exit", { signal: AbortSignal.timeout(10000) });
    app.kill();
    await stopped;
  }
  const cleanup = { recursive: true, force: true, maxRetries: 5, retryDelay: 250 };
  await rm(sourceRoot, cleanup);
  await rm(destinationRoot, cleanup);
}

async function until(label, read, timeout = 10000) {
  const deadline = Date.now() + timeout;
  let lastError;
  while (Date.now() < deadline && exitCode === undefined) {
    try {
      const value = await read();
      if (value) return value;
    } catch (error) {
      lastError = error;
    }
    await delay(200);
  }
  throw new Error("Waiting for " + label + (exitCode === undefined ? " timed out" : " ended at exit " + exitCode), { cause: lastError });
}

function evaluate(expression) {
  const id = ++nextID;
  return new Promise((resolve, reject) => {
    const timeout = AbortSignal.timeout(5000);
    timeout.addEventListener("abort", () => reject(timeout.reason), { once: true });
    function receive(event) {
      const message = JSON.parse(event.data);
      if (message.id !== id) return;
      socket.removeEventListener("message", receive);
      if (message.error || message.result.exceptionDetails) {
        reject(new Error(JSON.stringify(message.error || message.result.exceptionDetails)));
      } else {
        resolve(message.result.result.value);
      }
    }
    socket.addEventListener("message", receive, { signal: timeout });
    socket.send(JSON.stringify({
      id,
      method: "Runtime.evaluate",
      params: { expression, returnByValue: true, awaitPromise: true },
    }));
  });
}
