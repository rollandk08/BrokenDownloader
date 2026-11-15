import assert from "node:assert/strict";
import { test } from "node:test";
import { directFileName, guardedDownload } from "../lib/direct-file.ts";

test("recognizes final file links while leaving page and unsafe filenames in the browser", () => {
  assert.equal(directFileName("https://example.test/download/My%20File.zip?signature=abc"), "My File.zip");
  assert.equal(directFileName("https://example.test/object", "setup.msi"), "setup.msi");
  for (const url of ["https://example.test/file/share", "https://example.test/a%2Fb.zip", "https://u:p@example.test/a.zip", "http://example.test/a.zip", "blob:https://example.test/a.zip"])
    assert.equal(directFileName(url), undefined, url);
  assert.equal(guardedDownload("Download Anyway (3.2 GB)"), true);
  assert.equal(guardedDownload("Descargar archivo"), false);
});
