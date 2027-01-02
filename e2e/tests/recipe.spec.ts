import { expectList, ingredients, read } from "../support/pages.ts";
import { expect, test } from "../support/test.ts";

test("change the servings @desktop", async ({ page, app }) => {
  const id = await app.write({ title: "Pancakes", servings: 2, ingredients: ["200 g flour", "1/2 tsp salt", "2 cans tomatoes (400 g)", "2 cans beans (400 g each)", "salt to taste"], steps: ["Mix 200 g flour with water."] });
  await page.goto(`/recipes/${id}`);
  await expect(page.locator("output")).toHaveText("2 servings");
  await expectList(ingredients(page), "200 g flour", "½ tsp salt", "2 cans tomatoes (400 g)", "2 cans beans (400 g each)", "salt to taste");
  const more = page.getByRole("link", { name: "More servings" });
  await more.click();
  await expect(page.locator("output")).toHaveText("3 servings");
  await more.click();
  await expect(page.locator("output")).toHaveText("4 servings");
  await expectList(ingredients(page), "400 g flour", "1 tsp salt", "4 cans tomatoes (800 g)", "4 cans beans (400 g each)", "salt to taste");
  await expect(page.getByText("Amounts in the steps are for 2 servings.")).toBeVisible();
  await expect(page).toHaveURL(`/recipes/${id}?servings=4`);
  await page.reload();
  await expect(page.locator("output")).toHaveText("4 servings");
  const less = page.getByRole("link", { name: "Fewer servings" });
  for (const n of ["3 servings", "2 servings", "1 serving"]) {
    await less.click();
    await expect(page.locator("output")).toHaveText(n);
  }
  await expect(less).toHaveCount(0); // there is no less than one
  await expectList(ingredients(page), "100 g flour", "¼ tsp salt", "1 can tomatoes (200 g)", "1 can beans (400 g each)", "salt to taste");
});

test("a recipe without servings has times", async ({ page, app }) => {
  const id = await app.write({ title: "Dough", ingredients: ["300 g flour", "100 g butter"] });
  await page.goto(`/recipes/${id}`);
  const times = page.getByRole("group", { name: "Amounts" });
  expect(await read(times.getByRole("link"))).toEqual(["×½", "×1", "×2", "×3"]);
  const calories = async () => Number((await page.locator(".kcal b").innerText()).replace(/\D/g, ""));
  const once = await calories();
  expect(once).toBeGreaterThan(1000);
  await times.getByText("×3").click();
  await expectList(ingredients(page), "900 g flour", "300 g butter");
  await expect(times.getByText("×3")).toHaveAttribute("aria-current", "true");
  await expect.poll(calories).toBeGreaterThan(once * 2.9); // the estimate is for the whole recipe
  await expect(page.locator("#facts")).toContainText(`${await calories()} kcal`);
  await times.getByText("×½").click();
  await expectList(ingredients(page), "150 g flour", "50 g butter");
});

test("names change with the number once the AI knows them", async ({ page, app }) => {
  app.gemini.forms.egg = (n) => (n === 1 ? "egg" : "eggs");
  const id = await app.write({ title: "Egg", servings: 1, ingredients: ["1 egg"] });
  await expect(async () => {
    await page.goto(`/recipes/${id}?servings=2`);
    expect(await read(ingredients(page))).toEqual(["2 eggs"]);
  }).toPass();
});

test("rate a recipe @desktop", async ({ page, app }) => {
  const id = await app.write({ title: "Soup" });
  await page.goto(`/recipes/${id}`);
  const panel = page.locator("#rate"), row = page.locator("#rating > p");
  await expect(row).toContainText("Not rated");
  await page.getByRole("button", { name: "Rate", exact: true }).click();
  await expect(panel.getByText("How was it?")).toBeVisible();
  // The corgi shows what it would think.
  const mood = panel.locator(".mood img");
  await panel.getByRole("button", { name: "10", exact: true }).focus();
  await expect(mood).toHaveAttribute("src", /tori-starry/);
  await panel.getByRole("button", { name: "2", exact: true }).focus();
  await expect(mood).toHaveAttribute("src", /tori-sad/);
  await panel.getByRole("button", { name: "8", exact: true }).click();
  await expect(row).toContainText("8 out of 10");
  await expect(page.locator("#dog-ear.top")).toHaveText("8");

  // The corner opens the same.
  await page.locator("#dog-ear").click();
  await expect(panel.getByRole("button", { name: "8", exact: true })).toHaveAttribute("aria-pressed", "true");
  await panel.getByRole("button", { name: "5", exact: true }).click();
  await expect(page.locator("#dog-ear:not(.top)")).toHaveText("5");
  await page.reload();
  await expect(row).toContainText("5 out of 10");
  await page.getByRole("button", { name: "Change", exact: true }).click();
  await panel.getByRole("button", { name: "Clear rating" }).click();
  await expect(row).toContainText("Not rated");
  await expect(page.locator("#dog-ear")).toHaveText("+");
});

test("write notes", async ({ page, app }) => {
  const id = await app.write({ title: "Soup" });
  await page.goto(`/recipes/${id}`);
  const notes = page.getByRole("textbox", { name: "Notes" });
  await notes.fill("Less salt.\nMore <b>garlic</b>.");
  await page.locator("#notes").getByRole("button", { name: "Save" }).click();
  await expect(page.locator("#notes").getByRole("status")).toHaveText("Saved");
  await page.reload();
  await expect(notes).toHaveValue("Less salt.\nMore <b>garlic</b>.");
  await expect(page.locator("#notes").getByRole("status")).toHaveText("");
});

test("nutrition for one serving, and how it was calculated", async ({ page, app }) => {
  const id = await app.write({ title: "Dough", servings: 4, ingredients: ["400 g flour", "100 g butter (soft)", "50 ml olive oil", "2 eggs"] });
  await page.goto(`/recipes/${id}`);
  const section = page.locator("#nutrition-section");
  await expect(section).toContainText("Estimate for one serving.");
  const kcal = Number((await section.locator(".kcal b").innerText()).replace(/\D/g, ""));
  expect(kcal).toBe(680);
  const shares = (await section.locator("em").allInnerTexts()).map((t) => Number.parseInt(t, 10));
  expect(shares).toHaveLength(3);
  expect(Math.abs(shares.reduce((a, b) => a + b, 0) - 100)).toBeLessThanOrEqual(2);
  await section.getByText("How this was calculated").click();
  const lines = section.locator("details li");
  await expectList(lines, "400 g flour – 1456 kcal", "100 g butter – 717 kcal", "50 ml olive oil – 404 kcal", "2 eggs – 143 kcal");
  // More servings don't change what is in one, only how much of everything there is. The list stays open.
  await page.getByRole("link", { name: "More servings" }).click();
  await expect(page.locator("output")).toHaveText("5 servings");
  await expectList(lines, "500 g flour – 1820 kcal", "125 g butter – 896 kcal", "63 ml olive oil – 504 kcal", "2½ eggs – 179 kcal");
  await expect(section.locator(".kcal b")).toContainText(String(kcal));
});

test("the AI looks up a food that Dogear doesn't know", async ({ page, app }) => {
  app.gemini.foods["moon cheese"] = { kcal: 400, protein: 25, fat: 33, carbs: 1, grams: 1 };
  const id = await app.write({ title: "Moon", ingredients: ["100 g moon cheese", "100 g butter", "100 g grated blorb"] });
  await expect(async () => {
    await page.goto(`/recipes/${id}`);
    await expect(page.locator(".missing")).toContainText("Not counted: grated blorb.", { timeout: 500 });
  }).toPass();
  await expect(page.locator(".missing")).toContainText("This result is incomplete.");
  await expect(page.locator(".kcal")).toContainText("Incomplete");
  await page.getByText("How this was calculated").click();
  await expect(page.locator("#nutrition-section details li").first()).toContainText("400 kcal");
});

test.describe("without a key", () => {
  test.use({ setup: { key: false } });
  test("foods that Dogear doesn't know are not counted", async ({ page, app }) => {
    const id = await app.write({ title: "Moon", ingredients: ["100 g moon cheese", "100 g butter"] });
    await page.goto(`/recipes/${id}`);
    await expect(page.locator(".missing")).toContainText("Not counted: moon cheese.");
  });
});

test("to the trash and back", async ({ page, app, allowed }) => {
  // Nothing is before the recipe, so the cookbook takes its place in the history. The
  // browser goes there first, and the recipe is gone.
  allowed.push(/404/);
  const id = await app.write({ title: "Mistake" });
  await app.write({ title: "Keep" });
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Move to trash" }).click();
  await expect(page.getByText("Recipe moved to the trash.")).toBeVisible();
  await expect(page.locator(".card strong")).toHaveText(["Keep"]);
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(page.getByText("Recipe restored.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mistake");

  await page.getByRole("button", { name: "Move to trash" }).click();
  await expect(page.getByText("Recipe moved to the trash.")).toBeVisible();
  await page.goto("/trash");
  await expect(page.locator(".trash li")).toHaveCount(1);
  await expect(page.locator(".trash li")).toContainText("Mistake");
  await expect(page.locator(".trash li")).toContainText("30 days left");
  await page.getByRole("button", { name: "Restore" }).click();
  await expect(page.getByText("Recipe restored.")).toBeVisible();
  await page.goto("/trash");
  await expect(page.getByText("The trash is empty.")).toBeVisible();
});

test("a recipe that someone else has deleted", async ({ page, app, allowed }) => {
  allowed.push(/404/);
  const id = await app.write({ title: "Gone", servings: 2, ingredients: ["100 g flour"] });
  await page.goto(`/recipes/${id}`);
  await app.send("POST", `/recipes/${id}/trash`, []);
  await page.getByRole("link", { name: "More servings" }).click();
  await expect(page.locator("#toast")).toHaveText("Something went wrong. Please try again.");
  await expect(page.locator("output")).toHaveText("2 servings");
});

test("Dogear can't be reached", async ({ page, app, allowed }) => {
  allowed.push(/Failed to load|network|connection|htmx/i);
  const id = await app.write({ title: "Soup" });
  await page.goto(`/recipes/${id}`);
  await page.getByRole("textbox", { name: "Notes" }).fill("Don't lose this");
  await app.stop();
  await page.locator("#notes").getByRole("button", { name: "Save" }).click();
  await expect(page.locator("#toast")).toHaveText("Dogear can't be reached. Check that you are on your home network.");
  await expect(page.getByRole("textbox", { name: "Notes" })).toHaveValue("Don't lose this");
});
