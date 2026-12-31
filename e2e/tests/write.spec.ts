import { expectList, Form, ingredients } from "../support/pages.ts";
import { expect, test } from "../support/test.ts";

test("write a recipe by hand @desktop", async ({ page }) => {
  await page.goto("/add");
  await page.getByRole("link", { name: "Write it by hand" }).click();
  const form = new Form(page);
  await form.write({ title: "Carrot cake", lines: ["250 g flour", "3 eggs"], steps: ["Mix everything.", "Bake at 180°C for 45 minutes."] });
  await form.add("Section", "Icing");
  await form.add("Ingredient", "200 g cream cheese");
  await page.getByText("Baking", { exact: true }).click();
  await page.getByText("Dessert", { exact: true }).click();
  await page.getByLabel("Servings").fill("8");
  await page.getByLabel("Work, min").fill("20");
  await page.getByLabel("Cooking, min").fill("75");
  await page.getByLabel("Source link").fill("https://www.example.com/cake");
  await form.save();

  await expect(page.getByRole("heading", { name: "Carrot cake" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Icing" })).toBeVisible();
  await expectList(ingredients(page), "250 g flour", "3 eggs", "200 g cream cheese");
  await expectList(page.locator(".steps li"), "Mix everything.", "Bake at 180°C for 45 minutes.");
  await expect(page.locator(".steps mark")).toHaveText(["180°C", "45 minutes"]);
  await expect(page.locator("#facts")).toContainText("20 min");
  await expect(page.locator("#facts")).toContainText("1 h 15 min");
  await expect(page.locator("#facts")).toContainText("Dessert, baking");
  await expect(page.locator("output")).toHaveText("8 servings");
  await expect(page.getByRole("link", { name: "example.com" })).toHaveAttribute("href", "https://www.example.com/cake");
  // The message is gone after a reload.
  await expect(page).toHaveURL("/recipes/1");
  await page.reload();
  await expect(page.getByText("Recipe saved.")).toHaveCount(0);
});

test("only the name is required", async ({ page, allowed }) => {
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.saveButton.click();
  await expect(page).toHaveURL("/recipes/new"); // the browser asks for the name
  expect(await form.title.evaluate((e: HTMLInputElement) => e.validity.valueMissing)).toBe(true);

  allowed.push(/422/);
  await form.write({ title: "   ", lines: ["1 onion"] }); // spaces are a name only for the browser
  await form.saveButton.click();
  await expect(page.getByRole("alert")).toContainText("Give the recipe a name.");
  await form.expectLines("1 onion");
  await form.title.fill("Onion");
  await form.save();
  await expectList(ingredients(page), "1 onion");
});

test("what can't be saved comes back as it was typed", async ({ page, allowed }) => {
  allowed.push(/422/);
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.write({ title: "Soup", lines: ["2 carrots"], steps: ["Cook."] });
  await page.getByLabel("Servings").fill("0");
  await page.getByText("Soup", { exact: true }).click();
  await form.saveButton.click();
  await expect(page.getByRole("alert")).toContainText("Servings and times must be whole numbers.");
  await expect(page.getByLabel("Servings")).toHaveValue("0");
  await expect(page.getByRole("checkbox", { name: "Soup" })).toBeChecked();
  await page.getByLabel("Servings").fill("2");
  await page.getByLabel("Source link").fill("my grandmother");
  await form.saveButton.click();
  await expect(page.getByRole("alert")).toContainText("The source must be a link");
  await expect(page.getByLabel("Source link")).toHaveValue("my grandmother");
  await form.expectLines("2 carrots");
  await form.expectSteps("Cook.");
  await page.getByLabel("Source link").fill("");
  await form.save();
  await expect(page.locator("output")).toHaveText("2 servings");
});

test("numbers that are no numbers don't leave the page", async ({ page }) => {
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.title.fill("Soup");
  await page.getByLabel("Cooking, min").fill("half an hour");
  await form.saveButton.click();
  await expect(page).toHaveURL("/recipes/new");
  expect(await page.getByLabel("Cooking, min").evaluate((e: HTMLInputElement) => e.validity.patternMismatch)).toBe(true);
});

test("move and remove lines", async ({ page, app }) => {
  const id = await app.write({ title: "Salad", ingredients: ["1 cucumber", "2 tomatoes", "Dressing:", "1 tbsp olive oil"], steps: ["Cut.", "Mix.", "Serve."] });
  await page.goto(`/recipes/${id}/edit`);
  const form = new Form(page);
  await form.expectLines("1 cucumber", "2 tomatoes", "Dressing", "1 tbsp olive oil");
  await form.press(form.lines.nth(1), "Move up");
  await form.expectLines("2 tomatoes", "1 cucumber", "Dressing", "1 tbsp olive oil");
  await expect(form.lines.nth(0).getByRole("textbox")).toBeFocused(); // the cursor goes with the line
  await form.press(form.lines.nth(0), "Move up"); // it is the first one
  await form.press(form.lines.nth(1), "Move down");
  await form.expectLines("2 tomatoes", "Dressing", "1 cucumber", "1 tbsp olive oil");
  await form.press(form.lines.nth(3), "Move down"); // it is the last one
  await form.press(form.lines.nth(3), "Remove");
  await form.press(form.steps.nth(2), "Move up");
  await form.press(form.steps.nth(0), "Remove");
  await form.expectSteps("Serve.", "Mix.");
  await form.save();
  await expectList(ingredients(page), "2 tomatoes", "1 cucumber");
  await expect(page.getByRole("heading", { name: "Dressing" })).toBeVisible();
  await expectList(page.locator(".steps li"), "Serve.", "Mix.");
});

test("Enter starts the next line and Backspace joins the lines again", async ({ page }) => {
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.write({ title: "Dough", lines: ["500 g flour"] });
  await page.keyboard.press("Enter");
  await expect(form.lines.nth(1).getByRole("textbox")).toBeFocused();
  await page.keyboard.type("1 egg");
  await form.expectLines("500 g flour", "1 egg");

  // In the middle of a line, the rest goes along.
  const first = form.lines.nth(0).getByRole("textbox");
  await first.fill("2 eggs 1 onion");
  await first.evaluate((e: HTMLTextAreaElement) => e.setSelectionRange(6, 6));
  await page.keyboard.press("Enter");
  await form.expectLines("2 eggs", "1 onion", "1 egg");
  await page.keyboard.type("3 ");
  await form.expectLines("2 eggs", "3 1 onion", "1 egg");

  // Backspace in an empty line goes back to the one before.
  await form.lines.nth(2).getByRole("textbox").fill("");
  await page.keyboard.press("Backspace");
  await expect(form.lines).toHaveCount(3);
  await expect(form.lines.nth(1).getByRole("textbox")).toBeFocused();

  // After the name of a section comes an ingredient.
  await form.add("Section", "Filling");
  await page.keyboard.press("Enter");
  await expect(form.lines).toHaveCount(5);
  await expect(form.lines.nth(4)).toHaveAttribute("data-kind", "ingredient");
  await expect(form.lines.nth(4).getByRole("textbox")).toBeFocused();
  // An empty line below is used instead of a new one.
  await form.lines.nth(1).getByRole("textbox").focus();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(form.lines).toHaveCount(5);
  await expect(form.lines.nth(2).getByRole("textbox")).toBeFocused();
});

test("a pasted list becomes one line for each item", async ({ page }) => {
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.title.fill("Pancakes");
  const paste = (text: string) => page.evaluate((t) => {
    const data = new DataTransfer();
    data.setData("text", t);
    const event = new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true });
    document.activeElement?.dispatchEvent(event);
    return event.defaultPrevented;
  }, text);
  await form.add("Ingredient", "");
  expect(await paste("- 200 g flour\r\n• 2 eggs\n\n* 300 ml milk\n")).toBe(true);
  await form.expectLines("200 g flour", "2 eggs", "300 ml milk");
  expect(await paste("1 pinch salt")).toBe(false); // one line goes in as usual
  await form.add("Step", "");
  await paste("1. Mix.\n2) Rest for 10 minutes.\n3. Fry.");
  await form.expectSteps("Mix.", "Rest for 10 minutes.", "Fry.");
  await form.save();
  await expectList(ingredients(page), "200 g flour", "2 eggs", "300 ml milk");
});

test("long texts fit and are kept", async ({ page }) => {
  const word = "Donaudampfschifffahrtsgesellschaftskapitän ";
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.write({ title: "x".repeat(250), lines: [word.repeat(6)], steps: [word.repeat(60)] });
  await expect(form.title).toHaveValue("x".repeat(200)); // no more fits into the field
  await form.save();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("x".repeat(200));
  await expect(page.locator(".steps li")).toContainText(word.repeat(60).trim());
});

test("two people change the same recipe", async ({ page, app, context, allowed }) => {
  allowed.push(/422/);
  const id = await app.write({ title: "Pizza", ingredients: ["300 g flour"] });
  await page.goto(`/recipes/${id}/edit`);
  const other = await context.newPage();
  await other.goto(`/recipes/${id}/edit`);
  await other.getByLabel("Name", { exact: true }).fill("Pizza by the other one");
  await new Form(other).save();

  const form = new Form(page);
  await form.title.fill("My pizza");
  await form.saveButton.click();
  await expect(page.getByRole("alert")).toContainText("Someone else changed this recipe while you were editing.");
  await expect(form.title).toHaveValue("My pizza");
  await form.save();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("My pizza");
});
