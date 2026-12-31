// A made-up yt-dlp: a small script that finds what to say about a post in a folder.
import { chmodSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";

const script = `#!/bin/sh
here="$(dirname "$0")"
for link; do :; done # the address is the last argument
id="$(echo "$link" | sed -E 's|/$||; s|.*/||')"
echo "$link" >> "$here/asked"
post="$here/posts/$id"
if [ -f "$post.error" ]; then cat "$post.error" >&2; exit 1; fi
case " $* " in
*" --dump-single-json "*) cat "$post.json" ;;
*) if [ -f "$post.mp4" ]; then cp "$post.mp4" video.mp4; else echo "ERROR: No video formats found!" >&2; exit 1; fi ;;
esac
`;

/** The beginning of an MP4 file. Nothing in Dogear looks further. */
export function film(size = 2000): Buffer {
  const file = Buffer.alloc(size);
  file.writeUInt32BE(24, 0);
  file.write("ftypisom", 4);
  return file;
}

export class Posts {
  readonly folder: string;
  constructor(folder: string) {
    this.folder = folder;
    mkdirSync(path.join(folder, "posts"), { recursive: true });
    writeFileSync(path.join(folder, "yt-dlp"), script);
    chmodSync(path.join(folder, "yt-dlp"), 0o755);
    writeFileSync(path.join(folder, "VERSION"), "2026.01.02\n");
    writeFileSync(path.join(folder, "asked"), "");
    // If the tests run as root, Dogear starts yt-dlp as another user.
    chmodSync(path.join(folder, "asked"), 0o666);
    chmodSync(path.dirname(folder), 0o755);
  }
  #file(id: string, end: string) { return path.join(this.folder, "posts", id + end); }
  put(id: string, post: { description: string; uploader?: string; thumbnail?: string; video?: boolean }) {
    writeFileSync(this.#file(id, ".json"), JSON.stringify(post));
    if (post.video) writeFileSync(this.#file(id, ".mp4"), film());
  }
  /** What yt-dlp says instead, such as "ERROR: This account is private". */
  fail(id: string, words: string) { writeFileSync(this.#file(id, ".error"), words + "\n"); }
  get asked() { return readFileSync(path.join(this.folder, "asked"), "utf8").split("\n").filter(Boolean); }
}
