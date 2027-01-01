import path from "node:path";
import { colour, Form, photo } from "../support/pages.ts";
import { expect, test } from "../support/test.ts";
import type { Page } from "@playwright/test";

async function choose(page: Page, from: "Take a photo" | "Choose from photos" | "Other apps and files", file: string) {
  await page.locator("#cover-button").click();
  await page.locator("#cover-sources").getByLabel(from).setInputFiles(file);
}

const cover = (page: Page) => page.locator("[name=cover]");
const placed = (page: Page) => cover(page).inputValue().then((name) => name.replace(".jpg", "").split("-").slice(1).map(Number));

for (const [from, kind] of [["Take a photo", "jpg"], ["Choose from photos", "png"], ["Other apps and files", "webp"], ["Choose from photos", "heic"]] as const) {
  test(`${from}: a ${kind}`, async ({ page }) => {
    await page.goto("/recipes/new");
    const form = new Form(page);
    await form.title.fill("With a picture");
    await expect(page.locator(".extras .no-pic")).toBeVisible();
    await choose(page, from, photo(kind));
    await expect(page.locator("#cover-preview")).toBeVisible();
    await expect(page.locator("#cover-sources")).toBeHidden();
    await expect(page.getByRole("button", { name: "Change the picture" })).toBeEnabled();
    await form.save();
    // The recipe has the whole photo or its middle, the cookbook the middle.
    await expect.poll(() => colour(page.locator(".photo img.pic"), 0.4, 0.5)).toBe("green");
    await page.goto("/");
    expect(await colour(page.locator(".card img.pic"), 0.5, 0.3)).toBe("green");
    expect(await colour(page.locator(".card img.pic"), 0.5, 0.5)).toBe("white");
  });
}

test("move and zoom the picture @desktop", async ({ page, app }) => {
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.title.fill("Red");
  await choose(page, "Choose from photos", photo("jpg"));
  const square = page.locator("#placer");
  await expect(square).toBeVisible();
  await square.scrollIntoViewIfNeeded();
  await expect(cover(page)).toHaveValue(/^[0-9a-f]{32}\.jpg$/);

  // To the right with a finger, so that its left side shows.
  const box = await square.boundingBox();
  if (!box) throw new Error("the square is not there");
  await page.mouse.move(box.x + 20, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width - 5, box.y + box.height / 2, { steps: 5 });
  await page.mouse.up();
  await page.mouse.move(box.x + 30, box.y + 30); // without a finger on it nothing moves
  const [x] = await placed(page);
  expect(x).toBeLessThan(400);

  // To the edge and not further, with the keys.
  await square.focus();
  for (let n = 0; n < 40; n++) await page.keyboard.press("ArrowRight");
  expect((await placed(page))[0]).toBe(333); // the middle of a square as high as the photo
  await page.keyboard.press("ArrowLeft");
  expect((await placed(page))[0]).toBeGreaterThan(333);
  await page.keyboard.press("ArrowRight");

  await page.getByRole("slider", { name: "Zoom" }).fill("2");
  expect((await placed(page))[2]).toBe(500);
  for (let n = 0; n < 60; n++) await page.keyboard.press("ArrowRight"); // the slider has the cursor now
  await square.focus();
  for (let n = 0; n < 60; n++) await page.keyboard.press("ArrowRight");
  for (let n = 0; n < 60; n++) await page.keyboard.press("ArrowDown");
  const [left, top] = await placed(page);
  expect(left).toBeLessThan(200);
  expect(top).toBeLessThan(260);
  await form.save();
  await page.goto("/");
  for (const at of [0.1, 0.5, 0.9]) expect(await colour(page.locator(".card img.pic"), at, 0.5)).toBe("red");

  // The form shows it where it was left.
  const before = (await app.send("GET", "/recipes/1/edit")).text.match(/name="cover" value="([^"]+)"/)?.[1];
  await page.goto("/recipes/1/edit");
  await expect(cover(page)).toHaveValue(before ?? "");
  await form.save();
  await page.goto("/");
  expect(await colour(page.locator(".card img.pic"), 0.5, 0.5)).toBe("red");
});

test("zoom with two fingers @chromium-only", async ({ page, context }) => {
  await page.goto("/recipes/new");
  await choose(page, "Choose from photos", photo("jpg"));
  const square = page.locator("#placer");
  await square.scrollIntoViewIfNeeded();
  const box = await square.boundingBox();
  if (!box) throw new Error("the square is not there");
  const fingers = await context.newCDPSession(page);
  const at = (apart: number) => [-apart, apart].map((d, id) => ({ x: box.x + box.width / 2 + d, y: box.y + box.height / 2, id }));
  await fingers.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: at(20) });
  for (const apart of [30, 40, 50, 60]) await fingers.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: at(apart) });
  await fingers.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  const [, , size] = await placed(page);
  expect(size).toBeLessThan(400); // three times as large
  expect(Number(await page.getByRole("slider", { name: "Zoom" }).inputValue())).toBeGreaterThan(2.5);
});

test("change and remove the picture", async ({ page, app }) => {
  const { readFileSync } = await import("node:fs");
  const id = await app.write({ title: "Cake", cover: await app.picture(readFileSync(photo("jpg"))) });
  await page.goto(`/recipes/${id}/edit`);
  const form = new Form(page);
  const first = await cover(page).inputValue();
  await choose(page, "Choose from photos", photo("webp"));
  await expect(cover(page)).not.toHaveValue(first);
  await expect(cover(page)).not.toHaveValue("");
  await page.getByRole("button", { name: "Remove picture" }).click();
  await expect(page.locator("#cover-preview")).toBeHidden();
  await expect(page.getByRole("button", { name: "Add a picture" })).toBeVisible();
  await form.save();
  await expect(page.locator(".photo .no-pic")).toBeVisible();
});

test("a file that is no picture", async ({ page, allowed }) => {
  allowed.push(/415/);
  await page.goto("/recipes/new");
  await choose(page, "Other apps and files", path.join(import.meta.dirname, "../package.json"));
  await expect(page.getByRole("alert")).toContainText("This file is not a picture that Dogear can read.");
  await expect(page.locator("#cover-preview")).toBeHidden();
  await expect(page.getByRole("button", { name: "Add a picture" })).toBeEnabled();
  await expect(new Form(page).saveButton).toBeEnabled();
});

test("a picture that can't be sent", async ({ page, app, allowed }) => {
  allowed.push(/Failed to load|network|connection/i);
  await page.goto("/recipes/new");
  await app.stop();
  await choose(page, "Choose from photos", photo("jpg"));
  await expect(page.getByRole("alert")).toContainText("The picture could not be sent.");
  await expect(new Form(page).saveButton).toBeEnabled();
});

test("a picture comes back with unsaved text", async ({ page }) => {
  await page.goto("/recipes/new");
  await new Form(page).title.fill("Cake");
  await choose(page, "Choose from photos", photo("jpg"));
  await expect(cover(page)).not.toHaveValue("");
  const name = await cover(page).inputValue();
  await expect.poll(() => page.evaluate(() => localStorage.getItem("dogear.draft./recipes"))).toContain(name);
  await page.reload();
  await expect(cover(page)).toHaveValue(name);
  await expect(page.locator("#cover-preview")).toBeVisible();
  await expect.poll(() => page.locator("#placer img").evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(1200);
});
