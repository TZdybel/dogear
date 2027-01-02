import { expectList, Form, ingredients } from "../support/pages.ts";
import { type Dogear, expect, test } from "../support/test.ts";

async function cake(app: Dogear) {
  return app.write({
    title: "Cake", servings: 4, ingredients: ["2 cups flour", "1 cup milk", "225 g butter", "2 tbsp sugar", "7 g dry yeast"],
    steps: ["Bake at 180°C for 40 minutes.", "Add 100 g flour."],
  });
}

test("everything in metric, then in imperial units @desktop", async ({ page, app }) => {
  const id = await cake(app);
  await page.goto(`/recipes/${id}`);
  await expectList(ingredients(page), "240 g flour (2 cups)", "240 ml milk (1 cup)", "225 g butter", "2 tbsp sugar", "7 g dry yeast");
  await expect(page.locator(".steps li").first()).toHaveText("Bake at 180°C for 40 minutes.");

  await page.goto("/settings");
  await page.locator("#units").getByText("Imperial", { exact: true }).click();
  await expect(page.locator("#units").getByText("Saved", { exact: true })).toBeVisible();
  await expect(page.getByRole("radio", { name: "Imperial" })).toBeChecked();

  await page.goto(`/recipes/${id}`);
  await expectList(ingredients(page), "8½ oz flour (2 cups)", "8 fl oz milk (1 cup)", "8 oz butter", "2 tbsp sugar", "7 g dry yeast");
  await expect(page.locator(".steps li").first()).toHaveText("Bake at 350°F for 40 minutes.");
  await expect(page.getByText("Amounts in the steps are as written.")).toBeVisible();
  for (let n = 5; n <= 8; n++) {
    await page.getByRole("link", { name: "More servings" }).click();
    await expect(page.locator("output")).toHaveText(`${n} servings`);
  }
  await expectList(ingredients(page), "17 oz flour (4 cups)", "16 fl oz milk (2 cups)", "1 lb butter", "4 tbsp sugar", "½ oz dry yeast");
  await page.goto(`/recipes/${id}/shopping`);
  await expectList(page.locator(".shop-items li:visible"), "8½ oz flour", "8 fl oz milk", "8 oz butter", "2 tbsp sugar", "7 g dry yeast");
});

test("lines that nobody touches stay as they are in both units", async ({ page, app }) => {
  const id = await cake(app);
  await app.set({ units: "imperial" });
  await page.goto(`/recipes/${id}/edit`);
  const form = new Form(page);
  await form.expectLines("8½ oz flour (2 cups)", "8 fl oz milk (1 cup)", "8 oz butter", "2 tbsp sugar", "7 g dry yeast");
  await form.expectSteps("Bake at 350°F for 40 minutes.", "Add 100 g flour.");
  await form.title.fill("Better cake");
  await form.save();
  await app.set({ units: "metric" });
  await page.reload();
  await expectList(ingredients(page), "240 g flour (2 cups)", "240 ml milk (1 cup)", "225 g butter", "2 tbsp sugar", "7 g dry yeast");
  await expect(page.locator(".steps li").first()).toHaveText("Bake at 180°C for 40 minutes.");
});

test("change the weight or the cups of a line", async ({ page, app }) => {
  const id = await cake(app);
  await page.goto(`/recipes/${id}/edit`);
  const form = new Form(page);
  await form.lines.nth(0).getByRole("textbox").fill("300 g flour (2 cups)"); // the cups go
  await form.lines.nth(1).getByRole("textbox").fill("240 ml milk (2 cups)"); // the volume follows
  await form.lines.nth(2).getByRole("textbox").fill("10 oz butter"); // any units can be typed
  await form.save();
  await expectList(ingredients(page), "300 g flour", "480 ml milk (2 cups)", "280 g butter", "2 tbsp sugar", "7 g dry yeast");
});

test("the units change while a form is open", async ({ page, app }) => {
  const id = await cake(app);
  await page.goto(`/recipes/${id}/edit`);
  const form = new Form(page);
  await form.lines.nth(3).getByRole("textbox").fill("3 tbsp sugar");
  await app.set({ units: "imperial" });
  await form.save();
  await expectList(ingredients(page), "8½ oz flour (2 cups)", "8 fl oz milk (1 cup)", "8 oz butter", "3 tbsp sugar", "7 g dry yeast");
  await app.set({ units: "metric" });
  await page.reload();
  await expectList(ingredients(page), "240 g flour (2 cups)", "240 ml milk (1 cup)", "225 g butter", "3 tbsp sugar", "7 g dry yeast");
});

test.describe("in Polish", () => {
  test.use({ setup: { language: "pl", units: "" }, locale: "pl-PL" });
  test("a szklanka, a comma and the forms of names", async ({ page }) => {
    await page.goto("/recipes/new");
    await page.getByLabel("Nazwa", { exact: true }).fill("Placki");
    const lines = page.locator("#ingredient-rows textarea");
    await lines.nth(0).fill("2 szklanki mąki");
    await lines.nth(1).fill("1,5 łyżki cukru");
    await lines.nth(2).fill("250 ml mleka");
    await page.locator("[name=servings]").fill("2");
    await page.getByRole("button", { name: "Zapisz" }).click();
    await expect(page.getByText("Przepis zapisany.")).toBeVisible();
    await expectList(ingredients(page), "300 g mąki (2 szklanki)", "1½ łyżki cukru", "250 ml mleka");
    await page.locator("#servings-more").click();
    await expect(page.locator("output")).toHaveText("3 porcje");
    await page.locator("#servings-more").click();
    await expectList(ingredients(page), "600 g mąki (4 szklanki)", "3 łyżki cukru", "500 ml mleka");
  });
  test("recipes keep their language when the interface changes", async ({ page, app }) => {
    const id = await app.write({ title: "Placki", ingredients: ["2 szklanki mąki"] });
    await page.goto("/settings");
    await page.locator("#language").getByText("English").click();
    await expect(page.locator("#language").getByText("Saved", { exact: true })).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await page.goto(`/recipes/${id}`);
    await expect(page.getByRole("heading", { name: "Ingredients" })).toBeVisible();
    // English has imperial units until someone chooses.
    await expectList(ingredients(page), "10½ uncji mąki (2 szklanki)");
    await page.getByRole("link", { name: "Edit" }).click();
    await new Form(page).save();
    await expectList(ingredients(page), "10½ uncji mąki (2 szklanki)");
  });
});
