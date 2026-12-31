// ZIP files, as small as the tests need them.
import { crc32, inflateRawSync } from "node:zlib";

/** Packs files, in this order and without compression. */
export function zip(files: Record<string, string | Buffer>): Buffer {
  const local: Buffer[] = [], central: Buffer[] = [];
  let at = 0;
  for (const [name, content] of Object.entries(files)) {
    const data = Buffer.from(content), path = Buffer.from(name);
    const common = Buffer.alloc(26);
    common.writeUInt16LE(20, 0); // version
    common.writeUInt16LE(0x0800, 2); // names are UTF-8
    common.writeUInt16LE(0x21, 8); // 1980-01-01
    common.writeUInt32LE(crc32(data), 10);
    common.writeUInt32LE(data.length, 14);
    common.writeUInt32LE(data.length, 18);
    common.writeUInt16LE(path.length, 22);
    local.push(Buffer.from("PK\x03\x04", "latin1"), common, path, data);
    const rest = Buffer.alloc(14);
    rest.writeUInt32LE(at, 10);
    central.push(Buffer.from("PK\x01\x02\x14\x00", "latin1"), common, rest, path);
    at += 30 + path.length + data.length;
  }
  const directory = Buffer.concat(central), end = Buffer.alloc(18);
  const count = Object.keys(files).length;
  end.writeUInt16LE(count, 4);
  end.writeUInt16LE(count, 6);
  end.writeUInt32LE(directory.length, 8);
  end.writeUInt32LE(at, 12);
  return Buffer.concat([...local, directory, Buffer.from("PK\x05\x06", "latin1"), end]);
}

/** Unpacks a ZIP file. */
export function unzip(file: Buffer): Record<string, Buffer> {
  const out: Record<string, Buffer> = {};
  const end = file.lastIndexOf("PK\x05\x06", undefined, "latin1");
  let at = file.readUInt32LE(end + 16);
  for (let n = file.readUInt16LE(end + 10); n > 0; n--) {
    const packed = file.readUInt16LE(at + 10) === 8, size = file.readUInt32LE(at + 20);
    const [name, extra, comment] = [28, 30, 32].map((o) => file.readUInt16LE(at + o));
    const local = file.readUInt32LE(at + 42);
    const from = local + 30 + file.readUInt16LE(local + 26) + file.readUInt16LE(local + 28);
    const data = file.subarray(from, from + size);
    out[file.toString("utf8", at + 46, at + 46 + name)] = packed ? inflateRawSync(data) : Buffer.from(data);
    at += 46 + name + extra + comment;
  }
  return out;
}

/** A copy of everything, as an older or another Dogear could have made it. The names are those of internal/server/export.go. */
export function copy(all: { recipes?: object[]; to_review?: object[]; version?: number }, pictures: Record<string, Buffer> = {}): Buffer {
  const { recipes = [], to_review = [], version = 1 } = all;
  return zip({ "dogear.json": JSON.stringify({ format_version: version, made_by: { app: "Dogear" }, recipes, to_review }), ...pictures });
}
