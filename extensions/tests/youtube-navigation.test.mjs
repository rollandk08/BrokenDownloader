import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const source = await readFile(new URL("../.output/chrome-mv3/background.js", import.meta.url), "utf8");
const previous = "https://www.youtube.com/watch?v=oldVideo001&list=RDtest";
const current = "https://www.youtube.com/watch?v=newVideo002&list=RDtest";

test("lists and queues formats in a Mix even when sender.url still refers to the original video", async () => {
  const event = { addListener() {} };
  const calls = [];
  let handler;
  let reads = 0;
  const streamURL = "https://fixture.googlevideo.com/videoplayback?sabr=1&id=new-stream";
  const choice = { url: current, stream: "youtube:160:140:mp4", label: "MP4 · 144p" };
  const chrome = {
    runtime: {
      id: "fixture-extension",
      onMessage: { addListener(fn) { handler = fn; } },
      onInstalled: event, onStartup: event,
      async sendNativeMessage(_host, request) {
        calls.push(request);
        return { version: 1, id: request.id, ok: true, result: request.operation === "add" ? [{ id: "fake-job" }] : [choice] };
      },
    },
    tabs: { onRemoved: event, async get() { return { url: ++reads < 3 ? previous : current }; } },
    permissions: { onAdded: event, onRemoved: event, async contains() { return true; } },
    alarms: { onAlarm: event },
    contextMenus: { onClicked: event },
    scripting: { async executeScript() { return [{ result: { videoId: "newVideo002", streamURL, formats: [{ itag: 160 }] } }]; } },
    storage: {
      local: { async get() { return {}; } },
      session: { async get(key) {
        assert.equal(key, "youtube-playback-42:stream:new-stream");
        return { [key]: { at: Date.now(), url: streamURL, body: "fixture" } };
      } },
    },
  };
  runInNewContext(source, { chrome, URL, crypto: { randomUUID }, navigator: { userAgent: "fixture" }, setTimeout, clearTimeout, console });
  const sender = { id: chrome.runtime.id, frameId: 0, tab: { id: 42 }, url: previous };
  const message = payload => new Promise(resolve => assert.equal(handler(payload, sender, resolve), true));
  const formats = await message({ type: "youtube-inspect", url: current });
  assert.equal(formats.ok, true, formats.error);
  assert.equal(formats.choices[0].stream, choice.stream);
  const queued = await message({ type: "media-download", url: current, stream: choice.stream });
  assert.equal(queued.ok, true, queued.error);
  assert.equal(calls.at(-1).operation, "add");
  assert.equal(calls.at(-1).payload.urls[0], current);
  assert.equal(calls.filter(call => call.operation === "youtube.capture").every(call => call.payload.videoId === "newVideo002"), true);

  const rejected = await message({ type: "youtube-inspect", url: "https://example.test/watch?v=newVideo002" });
  assert.equal(rejected.ok, false);
  assert.equal(calls.length, 3);
});
