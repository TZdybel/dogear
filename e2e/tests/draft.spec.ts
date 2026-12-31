import { expectList, Form, ingredients } from "../support/pages.ts";
import { pasta, post, soup, waiting } from "../support/samples.ts";
import { type Dogear, expect, test } from "../support/test.ts";
import { copy } from "../support/zip.ts";
import type { Page } from "@playwright/test";

/** Waits until an import is over, and returns the address of its draft. */
async function ready(app: Dogear, id = 1) {
  await expect.poll(async () => (await app.send("GET", "/review")).text, { intervals: [50] }).toMatch(new RegExp(`link-ready[^>]*id="import-${id}"`));
  return `/review/${id}`;
}

/** A draft with a guess and values from a video. */
async function heard(app: Dogear, watched = pasta.watched) {
  app.posts.put("7300000000000000001", { description: pasta.text, video: true });
  app.gemini.read("garlic pasta", pasta.answer);
  app.gemini.watch("garlic pasta", watched);
  await app.send("POST", "/share", [["text", post.tiktok]]);
  return ready(app);
}

const count = (page: Page, kind: "video" | "guessed") => page.locator(`#says [data-count=${kind}]`);

test("check the lines of a draft one by one @desktop", async ({ page, app }) => {
  // Without the garlic it is still a whole recipe, so nothing is missing.
  const watched = structuredClone(pasta.watched);
  watched.sections[0].ingredients[2].optional = true;
  await page.goto(await heard(app, watched));
  const form = new Form(page), says = page.locator("#says"), corgi = says.locator("img");
  await expect(says).toContainText("I'm not sure about these values.");
  await expect(corgi).toHaveAttribute("src", /tori\.svg/);
  await expect(count(page, "video")).toHaveText("2");
  await expect(count(page, "guessed")).toHaveText("1");

  // Confirm one, change another, and remove the third.
  await form.lines.nth(1).getByText("That's right").click();
  await expect(count(page, "video")).toHaveText("1");
  await form.lines.nth(2).getByRole("textbox").fill("4 cloves garlic");
  await expect(form.lines.nth(2)).toHaveClass(/edited/);
  await expect(says.getByText("Dashes: guessed")).toBeHidden();
  await form.steps.nth(0).getByText("That's right").click();
  await expect(says.getByText("Everything is right.")).toBeVisible();
  await expect(corgi).toHaveAttribute("src", /tori-happy/);
  // Changing it back brings the mark back.
  await form.lines.nth(2).getByRole("textbox").fill("3 cloves garlic (optional)");
  await expect(count(page, "guessed")).toHaveText("1");
  await expect(corgi).toHaveAttribute("src", /tori\.svg/);
  await form.lines.nth(2).getByRole("textbox").fill("4 cloves garlic");

  await page.getByText("9", { exact: true }).click(); // of the rating
  await form.save();
  await expectList(ingredients(page), "200 g pasta", "50 g butter", "4 cloves garlic");
  await expect(page.locator(".unchecked")).toHaveCount(0);
  await expect(page.locator("#rating > p")).toContainText("9 out of 10");
});

test("a draft that lacks something is not praised", async ({ page, app }) => {
  await page.goto(await heard(app));
  const form = new Form(page), says = page.locator("#says");
  for (const row of [form.lines.nth(1), form.lines.nth(2), form.steps.nth(0)]) await row.getByText("That's right").click();
  await expect(says.getByText("I'm not sure about these values.")).toBeHidden();
  await expect(says).toContainText("Missing: some amounts (garlic).");
  await expect(says).not.toContainText("Everything is right.");
  await expect(says.locator("img")).toHaveAttribute("src", /tori\.svg/);
});

test("a removed line isn't counted any more", async ({ page, app }) => {
  await page.goto(await heard(app));
  const form = new Form(page);
  await form.press(form.lines.nth(2), "Remove");
  await expect(page.locator("#says").getByText("Dashes: guessed")).toBeHidden();
  await form.press(form.lines.nth(1), "Move up");
  await expect(form.lines.nth(0)).toHaveClass(/unchecked video/);
  await expect(count(page, "video")).toHaveText("2");
});

test("marks and answers come back with unsaved text", async ({ page, app }) => {
  const at = await heard(app);
  await page.goto(at);
  const form = new Form(page);
  await form.lines.nth(1).getByText("That's right").click();
  await form.lines.nth(0).getByRole("textbox").fill("250 g pasta");
  await expect.poll(() => page.evaluate(() => localStorage.getItem("dogear.draft./review/1"))).toContain("250 g pasta");
  await page.reload();
  await expect(page.getByText("Your unsaved text is back.")).toBeVisible();
  await form.expectLines("250 g pasta", "50 g butter", "3 cloves garlic");
  await expect(form.lines.nth(1).getByRole("checkbox")).toBeChecked();
  await expect(form.lines.nth(2)).toHaveClass(/unchecked guessed/);
  await expect(count(page, "video")).toHaveText("1");
  await form.save();
  await expectList(ingredients(page), "250 g pasta", "50 g butter", "~3 cloves garlic (guessed)");
});

test("agreed lines stay agreed if saving is refused", async ({ page, app, allowed }) => {
  allowed.push(/422/);
  await page.goto(await heard(app));
  const form = new Form(page);
  await form.lines.nth(1).getByText("That's right").click();
  await form.title.fill(" ");
  await form.saveButton.click();
  await expect(page.getByRole("alert")).toContainText("Give the recipe a name.");
  await form.title.fill("Pasta");
  await form.save();
  await expectList(ingredients(page), "200 g pasta", "50 g butter", "~3 cloves garlic (guessed)");
});

test("the draft says what is missing", async ({ page, app }) => {
  await app.sendFile("/settings/copy", "copy", copy({ to_review: [waiting(1)] }));
  await page.goto("/review/1");
  await expect(page.locator("#says")).toContainText("Missing: steps.");
  await expect(page.locator("#says")).not.toContainText("Everything is right.");
  const form = new Form(page);
  await form.write({ steps: ["Cook it."] });
  await form.save();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Pasta 1");
});

test("the video was watched while the draft was open", async ({ page, app, allowed }) => {
  allowed.push(/409/);
  await app.sendFile("/settings/copy", "copy", copy({ to_review: [waiting(1)] }));
  await page.goto("/review/1");
  const form = new Form(page);
  await form.title.fill("My pasta");
  app.posts.put("7300000000000000001", { description: "", video: true });
  app.gemini.watch("Pasta number 1", pasta.watched);
  await app.send("POST", "/review/1/watch", []);
  await ready(app);
  await form.saveButton.click();
  await expect(page.getByRole("alert")).toContainText("This draft changed while you were editing, because Dogear watched the video.");
  await form.expectLines("200 g pasta", "50 g butter", "3 cloves garlic");
  await form.save();
});

test("someone else has saved the draft already", async ({ page, app, context, allowed }) => {
  allowed.push(/422/);
  app.gemini.read("Tomato soup", soup.answer);
  await app.send("POST", "/links", [["link", soup.text]]);
  await page.goto(await ready(app));
  const other = await context.newPage();
  await other.goto("/review/1");
  await new Form(other).save();
  await new Form(page).saveButton.click();
  await expect(page.getByRole("alert")).toContainText("Someone else has just saved this draft.");
  await page.goto("/review/1"); // the draft is the recipe now
  await expect(page).toHaveURL("/recipes/1");
  await page.goto("/");
  await expect(page.locator(".card")).toHaveCount(1);
});

test("Cancel leads back to the list, and the draft stays", async ({ page, app }) => {
  app.gemini.read("Tomato soup", soup.answer);
  await app.send("POST", "/links", [["link", soup.text]]);
  await page.goto(await ready(app));
  await new Form(page).title.fill("Something else");
  await page.locator(".actions").getByRole("link", { name: "Cancel" }).click();
  await expect(page.locator(".link")).toContainText("Tomato soup");
});
