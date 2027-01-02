import { expectList, Form, ingredients } from "../support/pages.ts";
import { soup } from "../support/samples.ts";
import { badKey, dailyLimit, expect, Gate, noRecipe, test } from "../support/test.ts";
import type { Page } from "@playwright/test";

async function paste(page: Page, text: string) {
  await page.goto("/add");
  await page.getByLabel("Paste a link or the text of a recipe").fill(text);
  await page.getByRole("button", { name: "Import" }).click();
  // Whoever goes on sooner cuts the answer off. Its address is tidied at the end.
  await page.waitForURL((url) => url.pathname !== "/add" && !url.search);
}

test.describe("at the usual pace", () => {
  test.use({ hurry: false });
  test("the list tells by itself how an import goes on", async ({ page, app }) => {
    app.gemini.read("Tomato soup", soup.answer);
    await paste(page, soup.text);
    await expect(page.getByText("Ready to review.")).toBeVisible();
  });
});

test("from a pasted text to the cookbook @desktop", async ({ page, app }) => {
  const gate = new Gate();
  app.gemini.read("Tomato soup", soup.answer, gate);
  await paste(page, soup.text);
  await expect(page.getByText("Saved. You can close Dogear, the import goes on.")).toBeVisible();
  await gate.arrived;
  // The corgi runs after the ball, and comes back without a reload.
  await expect(page.locator(".scene-reading.scene-run")).toBeVisible();
  await expect(page.getByText("Reading the recipe…")).toBeVisible();
  gate.open();
  await expect(page.locator(".scene-ready")).toBeVisible();
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await expect(page.locator(".link-title")).toHaveText("Tomato soup");
  await expect(page.getByRole("link", { name: "To review: 1" })).toBeVisible();
  await page.getByRole("link", { name: "Review", exact: true }).click();

  const form = new Form(page);
  await expect(page.getByRole("heading", { name: "Review the draft" })).toBeVisible();
  await expect(page.getByText("Everything is right.")).toBeVisible();
  await form.expectLines("500 g tomatoes", "1 onion");
  await expect(page.getByRole("checkbox", { name: "Soup" })).toBeChecked();
  await expect(page.getByLabel("Servings")).toHaveValue("2");
  const original = page.locator("#original");
  if (!(await original.evaluate((e: HTMLDetailsElement) => e.open))) await original.getByText("Original text").click();
  await expect(original).toContainText("Tomato soup for 2 people");
  await form.save();
  await expectList(ingredients(page), "500 g tomatoes", "1 onion");
  await expect(page.locator("#facts")).toContainText("20 min");
  await page.locator(".notes").getByText("Original text").click();
  await expect(page.locator(".notes details")).toContainText("serve it with bread");
  await page.goto("/review");
  await expect(page.getByText("Nothing here yet.")).toBeVisible();
});

test("what is neither a link nor a recipe", async ({ page, allowed }) => {
  allowed.push(/422/);
  await paste(page, "soup");
  await expect(page.getByRole("alert")).toContainText("This is neither a link nor a recipe.");
  await expect(page.getByLabel("Paste a link")).toHaveValue("soup");
  // The field takes no more than the limit, so only a changed page can send more.
  await page.getByLabel("Paste a link").evaluate((e) => e.removeAttribute("maxlength"));
  await page.getByLabel("Paste a link").fill("soup ".repeat(2500));
  await page.getByRole("button", { name: "Import" }).click();
  await expect(page.getByRole("alert")).toContainText("This text is too long. Leave only the recipe, up to 10000 characters.");
});

test("a text without a recipe is an idea", async ({ page, app }) => {
  app.gemini.read("holiday", noRecipe);
  await paste(page, "Our holiday was lovely. We went to the sea and stayed there for a whole week.");
  await expect(page.getByText("No recipe found.")).toBeVisible();
  await expect(page.locator(".scene-failed")).toBeVisible();
  await page.getByRole("link", { name: "Save as an idea" }).click();
  const form = new Form(page);
  await form.title.fill("Something from the sea");
  await form.save();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Something from the sea");
});

test("a refused key, and once more after it is right", async ({ page, app }) => {
  app.gemini.read("Tomato", badKey);
  await paste(page, soup.text);
  await expect(page.getByText("Google does not accept the Gemini API key.")).toBeVisible();
  app.gemini.read("Tomato", soup.answer);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByText("The import has started.")).toBeVisible();
  await expect(page.getByText("Ready to review.")).toBeVisible();
});

test("the limit of a day is used up", async ({ page, app }) => {
  app.gemini.read("Tomato", dailyLimit);
  await paste(page, soup.text);
  await expect(page.getByText("Today's limit of free AI requests is used up.")).toBeVisible();
  await expect(page.getByText(/Next try: .*0[89]:0\d|Next try: .*10:0\d/)).toBeVisible(); // midnight in California
  await expect(page.locator(".scene-queued")).toBeVisible();
});

test("answers that can't be used", async ({ page, app }) => {
  // Dogear asks once more by itself.
  app.gemini.read("Tomato", "Here is your recipe!");
  app.gemini.read("Tomato", "{");
  await paste(page, soup.text);
  await expect(page.getByText("The AI gave an unusable answer.")).toBeVisible();
  await page.getByRole("link", { name: "Write by hand" }).click();
  await expect(page.locator("#original")).toContainText("Tomato soup for 2 people");
});

test("two texts, one after the other", async ({ page, app }) => {
  const first = new Gate(), second = new Gate();
  app.gemini.read("Tomato soup", soup.answer, first);
  app.gemini.read("Onion soup", { ...soup.answer, title: "Onion soup" }, second);
  await paste(page, soup.text);
  await first.arrived;
  await paste(page, soup.text.replace("Tomato soup", "Onion soup"));
  await expect(page.getByText("Waiting its turn.")).toBeVisible();
  await expect(page.locator(".link").first()).toContainText("Reading the recipe…"); // it stays on top
  first.open();
  await second.arrived;
  await expect(page.locator(".scene-ready")).toBeVisible(); // first she comes back with this one
  second.open();
  await expect(page.getByText("Ready to review.")).toHaveCount(2);
  await expect(page.getByRole("link", { name: "To review: 2" })).toHaveCount(1); // of the page as it was opened
});

test("remove a text and take it back", async ({ page, app }) => {
  app.gemini.read("Tomato", soup.answer);
  await paste(page, soup.text);
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await page.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Removed from the list.")).toBeVisible();
  await expect(page.locator(".link")).toHaveCount(0);
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(page.locator(".link")).toHaveCount(1);
  await expect(page.locator(".link")).toContainText("Tomato soup");
});

test.describe("without a key", () => {
  test.use({ setup: { key: false } });
  const off = "Links are only saved for now.";
  test("links are saved and texts are not", async ({ page, allowed }) => {
    allowed.push(/422/);
    await paste(page, soup.text);
    await expect(page.getByRole("alert")).toContainText(off);
    await expect(page.locator("input[type=file]")).toHaveCount(0);
    await paste(page, "https://recipes.example/soup");
    await expect(page.locator(".notice")).toContainText(off);
    await expect(page.locator(".link")).toContainText("https://recipes.example/soup");
    await expect(page.locator(".link").getByRole("button")).toHaveText(["Remove"]);
    await page.getByRole("link", { name: "Write by hand" }).click();
    const form = new Form(page);
    await form.title.fill("Soup from the link");
    await form.save();
    await expect(page.getByRole("link", { name: "recipes.example" })).toHaveAttribute("href", "https://recipes.example/soup");
  });
});

test.describe("in Polish", () => {
  test.use({ setup: { language: "pl", units: "" } });
  test("a text in English becomes a Polish draft", async ({ page, app }) => {
    const { answer, ingredient } = await import("../support/test.ts");
    app.gemini.read("Pancakes", answer("Naleśniki", [
      ingredient("2 cups flour", 2, "cup_us", "mąka", { name_after_amount: "mąki", cup_grams: 120 }),
      ingredient("3 eggs", 3, "piece", "jajko", { name_after_amount: "jajka" }),
    ], ["Wymieszaj mąkę z jajkami i odstaw ciasto na 30 minut.", "Smaż na rozgrzanej patelni z obu stron, aż się zarumienią."]));
    await page.goto("/add");
    await page.locator("#link").fill("Pancakes\nYou need 2 cups flour and 3 eggs.\nMix the flour with the eggs and let it rest for 30 minutes.\nFry on a hot pan on both sides until golden.");
    await page.locator("main form.box button[type=submit]").click();
    await page.locator(".link a.button", { hasText: "Sprawdź" }).click();
    await new Form(page).expectLines("240 g mąki (2 szklanki amerykańskie)", "3 jajka");
    await page.getByRole("button", { name: "Zapisz" }).click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Naleśniki");
  });
});

