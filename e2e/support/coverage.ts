// npm run coverage: what the tests never reach. It runs all tests in Chromium, and
// tells which functions of the server and which lines of app.js and back.js nothing has used.
import { execFileSync, spawnSync } from "node:child_process";
import { mkdirSync, readdirSync, readFileSync, rmSync } from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "../..");
const folder = path.resolve(import.meta.dirname, "../.build/coverage");

type Script = { url: string; functions: { ranges: { startOffset: number; endOffset: number; count: number }[] }[] };

/** Marks each letter of a script that ran, at least once in any test. */
function reached(source: string, runs: Script[]): Uint8Array {
  const all = new Uint8Array(source.length);
  for (const run of runs) {
    // An inner range counts more than the one around it.
    const one = new Uint8Array(source.length);
    const ranges = run.functions.flatMap((f) => f.ranges).sort((a, b) => a.startOffset - b.startOffset || b.endOffset - a.endOffset);
    for (const r of ranges) one.fill(r.count ? 1 : 0, r.startOffset, r.endOffset);
    for (let n = 0; n < all.length; n++) all[n] |= one[n];
  }
  return all;
}

if (process.argv[1] === import.meta.filename) {
  rmSync(folder, { recursive: true, force: true });
  mkdirSync(path.join(folder, "go"), { recursive: true });
  mkdirSync(path.join(folder, "js"));
  const { status } = spawnSync("npx", ["playwright", "test", "--project=pixel", "--project=desktop"], {
    cwd: path.dirname(import.meta.dirname), stdio: "inherit", env: { ...process.env, DOGEAR_E2E_COVER: path.join(folder, "js"), GOCOVERDIR: path.join(folder, "go") },
  });

  const profile = path.join(folder, "go.txt");
  execFileSync("go", ["tool", "covdata", "textfmt", `-i=${path.join(folder, "go")}`, `-o=${profile}`], { cwd: root });
  const functions = execFileSync("go", ["tool", "cover", `-func=${profile}`], { cwd: root }).toString().trim().split("\n").map((line) => line.split(/\s+/));
  console.log("\nFunctions of the server that no test reaches:");
  for (const [where, name, share] of functions) if (share === "0.0%" && where.includes("/internal/server/")) console.log(`  ${name}  ${where.replace(/^.*\/internal/, "internal")}`);
  console.log(`All of Dogear: ${functions.at(-1)?.at(-1)}`);

  const runs = readdirSync(path.join(folder, "js")).flatMap((name) => JSON.parse(readFileSync(path.join(folder, "js", name), "utf8")) as Script[]);
  for (const file of ["app.js", "back.js"]) {
    const source = readFileSync(path.join(root, "web/static", file), "utf8");
    const ran = reached(source, runs.filter((run) => run.url.includes(`/${file}`)));
    console.log(`\nLines of ${file} that no test reaches. What runs just before a page is left can be here by mistake:`);
    let at = 0;
    for (const [n, line] of source.split("\n").entries()) {
      const missed = [...line].some((letter, k) => /\w/.test(letter) && !ran[at + k]);
      if (missed) console.log(`  ${n + 1}: ${line.trim().slice(0, 140)}`);
      at += line.length + 1;
    }
  }
  process.exit(status ?? 1);
}
