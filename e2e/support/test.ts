// What every test starts with: a Dogear of its own, and checks at the end that nobody
// has to write.
import { writeFileSync } from "node:fs";
import path from "node:path";
import { type BrowserContext, test as base, expect, type Page } from "@playwright/test";
import { Dogear, type Setup } from "./dogear.ts";

export { expect };
export * from "./gemini.ts";
export { Gate } from "./listen.ts";
export { film } from "./posts.ts";
export type { Dogear } from "./dogear.ts";

export type Options = {
  setup: Partial<Setup>;
  /** The list of links loads itself again every half a second instead of every five. */
  hurry: boolean;
};

type Fixtures = Options & {
  app: Dogear;
  /** Words in the browser's console, and errors in Dogear's log, that this test causes on purpose. */
  allowed: RegExp[];
};

// Known and harmless: WebKit on Linux about a setting for the keyboard, Chrome over
// plain HTTP, and WebKit after a screenshot, for which Playwright adds a style that our
// policy blocks.
const harmless = [/interactive-widget/, /Cross-Origin-Opener-Policy/, /not cross-origin isolated/, /Refused to apply a stylesheet/];

/** The same request for the list, cut off on the side of Dogear. */
const cutOff = /template=links err=.*(broken pipe|connection reset)/;

export const test = base.extend<Fixtures>({
  setup: [{}, { option: true }],
  hurry: [true, { option: true }],
  // biome-ignore lint/correctness/noEmptyPattern: Playwright reads the names of fixtures from here
  allowed: async ({}, use) => { await use([]); },

  app: async ({ setup, allowed }, use, info) => {
    const app = new Dogear({ https: false, key: true, language: "en", units: "metric", env: {}, ...setup });
    await app.open();
    await use(app);
    await app.close();
    if (info.status !== info.expectedStatus) await info.attach("Dogear's log", { body: app.log, contentType: "text/plain" });
    const errors = app.log.split("\n").filter((line) => line.includes("level=ERROR") && !cutOff.test(line) && !allowed.some((a) => a.test(line)));
    expect.soft(errors, "errors in Dogear's log").toEqual([]);
    expect.soft(app.log.includes(app.gemini.key) || app.log.includes(app.homeAssistant.token), "a key is in the log").toBe(false);
    expect.soft(app.gemini.unexpected, "questions to the AI that the test did not expect").toEqual([]);
    expect.soft(app.gemini.left, "answers of the AI that nobody asked for").toEqual([]);
    expect.soft(app.web.unexpected, "addresses that the test did not expect").toEqual([]);
    expect.soft(app.proxy.refused, "addresses outside Dogear that a page wanted to reach").toEqual([]);
  },

  baseURL: async ({ app }, use) => { await use(app.url); },
  proxy: async ({ app }, use) => { await use({ server: `http://127.0.0.1:${app.proxy.port}` }); },

  context: async ({ context, allowed, hurry, browserName }, use, info) => {
    const cover = browserName === "chromium" && process.env.DOGEAR_E2E_COVER;
    const watched = cover ? watchScripts(context) : undefined;
    if (hurry) {
      // Before htmx reads the page.
      await context.addInitScript(() => document.addEventListener("readystatechange", () => {
        document.querySelector("[hx-trigger='every 5s']")?.setAttribute("hx-trigger", "every 500ms");
      }));
    }
    // Whoever leaves the list of links while it loads itself again cuts that request off.
    // htmx calls it an error, and app.js keeps it from people too. An answer that is an
    // error is another event and still counts.
    await context.addInitScript(() => {
      const usual = console.error;
      console.error = (...words: unknown[]) => {
        const { elt } = (words.at(-1) ?? {}) as { elt?: Element };
        if (elt?.id !== "links" || !String(words[0]).startsWith("htmx: htmx:error:")) usual.apply(console, words);
      };
    });
    const said: string[] = [];
    context.on("console", (m) => { if (["error", "warning"].includes(m.type())) said.push(m.text()); });
    context.on("weberror", (e) => said.push(String(e.error())));
    await use(context);
    for (const page of context.pages()) await whole(page);
    if (cover) writeFileSync(path.join(cover, `${info.testId}.json`), JSON.stringify(await watched?.()));
    expect.soft(said.filter((text) => ![...harmless, ...allowed].some((a) => a.test(text))), "words in the browser's console").toEqual([]);
  },
});

/** Nothing on a page may be wider than the screen, and nothing may be there twice. */
export async function whole(page: Page) {
  if (!page.url().startsWith("http")) return;
  const wider = await page.evaluate(() => {
    const over = document.documentElement.scrollWidth - innerWidth;
    if (over <= 0) return "";
    const widest = [...document.body.querySelectorAll("*")].filter((e) => e.getBoundingClientRect().right > innerWidth + 1).map((e) => `${e.tagName}.${e.getAttribute("class")}`);
    return `${over}px: ${widest.slice(0, 5).join(", ")}`;
  });
  expect.soft(wider, `${page.url()} is wider than the screen`).toBe("");
  // Such as after htmx has put a part of a page into itself.
  const twice = await page.evaluate(() => [...document.querySelectorAll("[id]")].map((e) => e.id).filter((id, n, all) => all.indexOf(id) !== n));
  expect.soft(twice, `the same id twice on ${page.url()}`).toEqual([]);
}

/** Notes what of app.js and back.js runs, for coverage.ts. A page forgets it when it is left, so it is asked all the time. */
function watchScripts(context: BrowserContext) {
  const all: unknown[] = [];
  let over = false;
  const watching: Promise<void>[] = [];
  const watch = async (page: Page) => {
    const session = await context.newCDPSession(page);
    await session.send("Profiler.enable");
    await session.send("Profiler.startPreciseCoverage", { callCount: true, detailed: true });
    while (!page.isClosed()) {
      const last = over;
      const { result } = await session.send("Profiler.takePreciseCoverage");
      all.push(...result.filter((script) => /\/(app|back)\.js/.test(script.url)));
      if (last) return;
      await new Promise((done) => setTimeout(done, 30));
    }
  };
  context.on("page", (page) => watching.push(watch(page).catch(() => { /* it was closed */ })));
  return async () => { over = true; await Promise.all(watching); return all; };
}
