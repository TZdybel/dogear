import path from "node:path";
import type { Page } from "@playwright/test";
import { colour, expectList, Form, ingredients, photo } from "../support/pages.ts";
import { soup } from "../support/samples.ts";
import { dailyLimit, expect, Gate, refused, test } from "../support/test.ts";

const photos = (page: Page) => page.locator(".photo-list li");
const start = (page: Page) => page.getByRole("button", { name: "Import the recipe" });

async function choose(page: Page, files: string | string[], from: "Take a photo" | "Choose from photos" | "Other apps and files" = "Choose from photos") {
  await page.locator("#photo-button").click();
  await page.locator("#photo-sources").getByLabel(from).setInputFiles(files);
  await expect(page.locator("#photo-button")).not.toBeDisabled();
}

test("from two photos to the cookbook @desktop", async ({ page, app }) => {
  const gate = new Gate();
  app.gemini.copy(2, soup.text, gate);
  app.gemini.read("Tomato soup", soup.answer);
  await page.goto("/add");
  await page.getByRole("link", { name: "Recipe from photos" }).click();
  await expect(start(page)).toBeDisabled();
  await choose(page, photo("jpg"), "Take a photo");
  await expect(page.getByRole("button", { name: "Add another photo" })).toBeVisible();
  await choose(page, photo("heic"), "Other apps and files");
  await expect(photos(page)).toHaveCount(2);
  expect(await colour(photos(page).last().locator("img"), 0.5, 0.5)).toBe("white");
  await start(page).click();
  await expect(page.getByText("Saved. You can close Dogear, the import goes on.")).toBeVisible();
  await gate.arrived;
  await expect(page.locator(".link-title")).toHaveText("Photos of a recipe");
  await expect(page.locator(".scene-reading.scene-run")).toBeVisible();
  gate.open();
  await expect(page.getByText("Ready to review.")).toBeVisible();
  expect(app.gemini.photos).toHaveLength(2);
  await page.getByRole("link", { name: "Review", exact: true }).click();

  // The photos are next to the draft, and it asks to compare them.
  const form = new Form(page);
  await form.expectLines("500 g tomatoes", "1 onion");
  await expect(page.getByText("The AI read this from photos. Compare the amounts with them.")).toBeVisible();
  const pages = page.locator("#page-photos");
  if (!(await pages.evaluate((e: HTMLDetailsElement) => e.open))) await pages.getByText("Photos of a recipe (2)").click();
  expect(await colour(pages.locator("img").first(), 0.1, 0.5)).toBe("red");
  await expect(page.locator("#cover-preview")).toBeHidden(); // a page of a book is no picture of the dish
  await form.save();
  await expectList(ingredients(page), "500 g tomatoes", "1 onion");
  await expect(page.locator(".photo .no-pic")).toBeVisible();
  await page.locator(".notes").getByText("Original text").click();
  await expect(page.locator(".notes details")).toContainText("serve it with bread");
  await page.goto("/review");
  await expect(page.getByText("Nothing here yet.")).toBeVisible();
});

test("several at once, remove one, and no more than five", async ({ page, app }) => {
  app.gemini.copy(5, soup.text);
  app.gemini.read("Tomato soup", soup.answer);
  await page.goto("/photos");
  await choose(page, [photo("jpg"), photo("png"), photo("webp")]);
  await expect(photos(page)).toHaveCount(3);
  const names = () => page.locator(".photo-list input").evaluateAll((all) => all.map((e) => (e as HTMLInputElement).value));
  const [first, , third] = await names();
  await page.getByRole("button", { name: "Remove photo 2" }).click();
  expect(await names()).toEqual([first, third]);

  // Android may close the page while the camera is open.
  await page.reload();
  await expect(photos(page)).toHaveCount(2);
  expect(await names()).toEqual([first, third]);

  await page.locator("#photo-button").click();
  await page.locator("#photo-sources").getByLabel("Choose from photos").setInputFiles([photo("jpg"), photo("jpg"), photo("jpg"), photo("jpg")]);
  await expect(page.getByText("One recipe can have 5 photos at most.")).toBeVisible();
  await expect(photos(page)).toHaveCount(5);
  await expect(page.locator("#photo-button")).toBeHidden();
  await start(page).click();
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await page.goto("/photos"); // the next recipe starts without them
  await expect(photos(page)).toHaveCount(0);
});

test("a file that is no picture", async ({ page, allowed }) => {
  allowed.push(/415/);
  await page.goto("/photos");
  await choose(page, photo("jpg"));
  await choose(page, path.join(import.meta.dirname, "../package.json"), "Other apps and files");
  await expect(page.getByText("This file is not a picture that Dogear can read.")).toBeVisible();
  await expect(photos(page)).toHaveCount(1);
  await expect(start(page)).toBeEnabled();
});

async function send(page: Page) {
  await page.goto("/photos");
  await choose(page, photo("jpg"));
  await start(page).click();
}

test("the AI refuses to copy a book, but tells the recipe", async ({ page, app }) => {
  // Dogear asks once more by itself, and then for the recipe.
  app.gemini.copy(1, refused);
  app.gemini.copy(1, refused);
  app.gemini.copy(1, soup.answer);
  await send(page);
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await new Form(page).expectLines("500 g tomatoes", "1 onion");
  await expect(page.locator("#page-photos")).toBeVisible();
  await expect(page.locator("#original")).toHaveCount(0); // nobody has copied it
});

test("the AI refuses altogether, and reads them on the next try", async ({ page, app }) => {
  for (let n = 0; n < 4; n++) app.gemini.copy(1, refused);
  await send(page);
  await expect(page.getByText("The AI refused to read the photos.")).toBeVisible();
  app.gemini.copy(1, soup.text);
  app.gemini.read("Tomato soup", soup.answer);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByText("Ready to review.")).toBeVisible();
});

test("photos without text, and the text by hand", async ({ page, app }) => {
  app.gemini.copy(1, "");
  await send(page);
  await expect(page.getByText("The AI found no text on the photos.")).toBeVisible();
  await page.getByRole("link", { name: "Paste text" }).click();
  await expect(page.locator("#page-photos")).toBeVisible();
  app.gemini.read("Tomato soup", soup.answer);
  await page.locator("#text").fill(soup.text);
  await page.locator("main form.box button[type=submit]").click();
  await expect(page.getByText("Ready to review.")).toBeVisible();
});

test("after the limit of a day, the photos are not read again", async ({ page, app }) => {
  app.gemini.copy(1, soup.text);
  app.gemini.read("Tomato", dailyLimit);
  await send(page);
  await expect(page.getByText("Today's limit of free AI requests is used up.")).toBeVisible();
  expect(app.gemini.photos).toHaveLength(1);
});

test.describe("without a key", () => {
  test.use({ setup: { key: false } });
  test("photos are not offered", async ({ page }) => {
    await page.goto("/add");
    await expect(page.getByRole("link", { name: "Recipe from photos" })).toHaveCount(0);
    await page.goto("/photos");
    await expect(page.getByText("Links are only saved for now.")).toBeVisible();
    await expect(page.locator("main form")).toHaveCount(0);
  });
});
