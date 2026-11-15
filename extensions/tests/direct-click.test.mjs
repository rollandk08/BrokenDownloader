import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const code = await readFile(new URL("../.output/chrome-mv3/content-scripts/direct-file.js", import.meta.url), "utf8");

test("an accepted direct link stops both navigation and site handlers before dispatch", async () => {
  let click;
  let accepted = true;
  const sent = [];
  class Anchor {
    href = "https://files.example.test/archive.rar";
    target = "";
    innerText = "Descargar archivo";
    hasAttribute() { return false; }
    getAttribute() { return null; }
  }
  const win = {
    postMessage() {},
    confirm: () => accepted,
    alert(message) { assert.fail(message); },
    addEventListener(type, callback, options) {
      if (type === "click") { assert.equal(options.capture, true); click = callback; }
    },
  };
  const chrome = {
    runtime: { id: "test", async sendMessage(message) { sent.push(message); return { ok: true }; } },
    storage: { local: { async get() { return {}; } }, onChanged: { addListener() {} } },
  };
  await runInNewContext(code, {
    window: win, document: new EventTarget(), location: new URL("https://example.test/"),
    chrome, URL, AbortController, Event, CustomEvent, EventTarget, HTMLAnchorElement: Anchor,
    setTimeout, clearTimeout, console,
  });
  await Promise.resolve();
  function simulate(label) {
    const link = new Anchor();
    if (label) link.innerText = label;
    const steps = [];
    click({ isTrusted: true, cancelable: true, button: 0, composedPath: () => [link],
      preventDefault: () => steps.push("navigation"), stopImmediatePropagation: () => steps.push("site handlers"),
    });
    return steps;
  }
  assert.deepEqual(simulate(), ["navigation", "site handlers"]);
  assert.equal(sent.length, 1);
  assert.equal(sent[0].filename, "archive.rar");
  assert.deepEqual(simulate("Download Anyway"), []);
  accepted = false;
  assert.deepEqual(simulate(), []);
  assert.equal(sent.length, 1);
});
