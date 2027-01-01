import { expect, film, Gate, test } from "../support/test.ts";
import { pasta } from "../support/samples.ts";
import type { Page } from "@playwright/test";

test.use({ setup: { https: true } });

/** Browsers without a window give no lock, so the tests bring their own. Returns how many are held. */
async function locks(page: Page) {
  await page.addInitScript(() => {
    const locks = { held: 0, taken: 0, last: undefined as undefined | { release?: () => Promise<void> } };
    Object.assign(window, { locks });
    Object.defineProperty(navigator, "wakeLock", { configurable: true, value: { request: async () => {
      locks.held++;
      locks.taken++;
      const lock = new EventTarget() as EventTarget & { release?: () => Promise<void> };
      lock.release = async () => { locks.held--; lock.dispatchEvent(new Event("release")); };
      locks.last = lock;
      return lock;
    } } });
  });
  return (what: "held" | "taken" = "held") => page.evaluate((w) => (window as unknown as { locks: { held: number; taken: number } }).locks[w], what);
}

test("keep the screen on", async ({ page, app }) => {
  const held = await locks(page);
  const id = await app.write({ title: "Soup" });
  await page.goto(`/recipes/${id}`);
  const box = page.getByRole("switch", { name: "Keep screen on" });
  await expect(box).not.toBeChecked();
  expect(await held()).toBe(0);
  await box.click();
  await expect.poll(() => held()).toBe(1);
  await page.reload(); // the phone remembers it
  await expect(box).toBeChecked();
  await expect.poll(() => held()).toBe(1);
  // The browser takes the lock away while the page is hidden. Then it is asked again.
  await page.evaluate(async () => {
    await (window as unknown as { locks: { last: { release: () => Promise<void> } } }).locks.last.release();
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await expect.poll(() => held()).toBe(1);
  await box.click();
  await expect.poll(() => held()).toBe(0);
  await page.reload();
  await expect(box).not.toBeChecked();
});

test("cooking mode and timers keep the screen on", async ({ page, app }) => {
  const held = await locks(page);
  const id = await app.write({ title: "Soup", steps: ["Simmer for 20 minutes."] });
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Cook", exact: true }).click();
  await expect.poll(() => held()).toBe(1);
  await expect(page.getByText("The screen may turn off")).toBeHidden();
  await page.getByRole("button", { name: "Timer 20 min" }).click();
  await page.getByRole("button", { name: "Leave cooking mode" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  expect(await held()).toBe(1); // for the timer
  await page.goto("/");
  await expect.poll(() => held()).toBe(1);
  await page.getByRole("region", { name: "Timers" }).getByRole("link").click();
  await page.getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "Leave cooking mode" }).click();
  await expect.poll(() => held()).toBe(0);
  await expect(page.getByRole("switch", { name: "Keep screen on" })).not.toBeChecked();
});

test("the browser refuses to keep the screen on", async ({ page, app, allowed }) => {
  allowed.push(/could not keep the screen on/);
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "wakeLock", { configurable: true, value: { request: async () => { throw new DOMException("battery", "NotAllowedError"); } } });
  });
  const id = await app.write({ title: "Soup", steps: ["Cook."] });
  await page.goto(`/recipes/${id}`);
  const box = page.getByRole("switch", { name: "Keep screen on" });
  await box.click();
  await expect(box).not.toBeChecked();
  await page.getByRole("button", { name: "Cook", exact: true }).click();
  await expect(page.getByText("The screen may turn off")).toBeVisible();
});

test("the screen stays on while a video is sent", async ({ page, app, allowed }) => {
  allowed.push(/415/);
  const held = await locks(page);
  const gate = new Gate();
  app.gemini.watch("This is a video.", pasta.watched, gate);
  await page.goto("/add");
  await page.locator("input[type=file]").setInputFiles({ name: "no.mp4", mimeType: "video/mp4", buffer: Buffer.from("no film") });
  await expect(page.locator("#toast")).toContainText("This file is not a video");
  expect([await held("taken"), await held()]).toEqual([1, 0]);
  await page.locator("input[type=file]").setInputFiles({ name: "film.mp4", mimeType: "video/mp4", buffer: film() });
  await expect(page.getByText("Watching the video…")).toBeVisible();
  await gate.arrived;
});

test("copy the shopping list in a browser without a share menu @desktop", async ({ page, app }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "share", { configurable: true, value: undefined });
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (text: string) => { document.documentElement.dataset.copied = text; } } });
  });
  const id = await app.write({ title: "Soup", ingredients: ["1 onion"] });
  await page.goto(`/recipes/${id}/shopping`);
  await page.getByRole("button", { name: "Copy" }).click();
  await expect(page.locator("#toast")).toHaveText("Copied. Paste it where you keep your list.");
  await expect(page.locator("html")).toHaveAttribute("data-copied", "Soup\n- 1 onion");
});

test("no note about browser-only mode, and safe cookies", async ({ page, context }) => {
  await page.goto("/");
  await expect(page.getByText("Browser-only mode")).toHaveCount(0);
  await page.goto("/settings");
  await expect(page.locator("#https")).toHaveCount(0);
  await page.getByText("Dango", { exact: true }).click();
  await expect(page.locator(".logo img")).toHaveAttribute("src", /dango/); // the page after it was saved
  await page.emulateMedia({ colorScheme: "light" });
  await page.getByRole("button", { name: "More" }).click();
  await page.locator("#more").getByText("Dark theme").click();
  const cookies = await context.cookies();
  expect(cookies.map((c) => [c.name, c.value, c.secure]).sort()).toEqual([["corgi", "dango", true], ["theme", "dark", true]]);
});

test("only Dogear's own name opens it", async ({ page, app, allowed }) => {
  allowed.push(/421/);
  app.proxy.names.add("evil.example");
  const answer = await page.goto("https://evil.example/");
  expect(answer?.status()).toBe(421);
  await expect(page.getByText("Wrong address. Open Dogear at its own address.")).toBeVisible();
});

test.describe("without HTTPS", () => {
  test.use({ setup: { https: false } });
  test("the switch for the screen is hidden, and only names at home open Dogear", async ({ page, app, allowed }) => {
    allowed.push(/421/);
    const id = await app.write({ title: "Soup" });
    await page.goto(`/recipes/${id}`);
    await expect(page.locator("#wake-row")).toBeHidden();
    await expect(page.locator("link[rel=manifest]")).toHaveCount(0);
    app.proxy.names.add("evil.example");
    expect((await page.goto("http://evil.example/"))?.status()).toBe(421);
    await expect(page.getByText("Dogear has no domain yet, so it opens only at this computer's address")).toBeVisible();
  });
});
