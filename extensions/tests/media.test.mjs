import assert from "node:assert/strict";
import { test } from "node:test";
import { hlsManifest, mediaFile, videoResolution } from "../lib/media.ts";

const page = "https://example.test/videos/";

test("recognizes HLS by path or declared MIME without treating DASH or fragments as playlists", () => {
  assert.equal(hlsManifest("stream.m3u8?token=abc", page), page + "stream.m3u8?token=abc");
  assert.equal(hlsManifest("endpoint", page, "application/vnd.apple.mpegurl"), page + "endpoint");
  assert.equal(hlsManifest("dash.mpd", page), null);
  assert.equal(hlsManifest("segment.m4s", page), null);
});

test("recognizes exposed video and audio formats and preserves signed query strings", () => {
  assert.deepEqual(mediaFile("clip.MP4?sig=abc#t=5", page), {
    url: "https://example.test/videos/clip.MP4?sig=abc", format: "MP4",
  });
  assert.equal(mediaFile("/audio/track", page, "audio/webm; codecs=opus")?.format, "WebM");
  assert.equal(mediaFile("track.flac", page)?.format, "FLAC");
});

test("rejects streaming manifests, fragments, local sources and credentials", () => {
  for (const source of ["playlist.m3u8", "manifest.mpd", "stream.m4s", "init.cmfa", "blob:https://example.test/42", "file:///foo.mp4", "https://user:pass@example.test/clip.mp4"])
    assert.equal(mediaFile(source, page), null, source);
  assert.equal(mediaFile("unlabelled", page), null);
  assert.equal(mediaFile("file.mp4", page, "application/vnd.apple.mpegurl"), null);
});

test("uses actual dimensions or published labels without inventing quality", () => {
  assert.equal(videoResolution(1280, 720, "1080p"), "1280 × 720");
  assert.equal(videoResolution(0, 0, "1080p"), "1080p");
  assert.equal(videoResolution(undefined, undefined, "high"), "");
});
