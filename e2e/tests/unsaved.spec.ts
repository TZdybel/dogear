// Android may close the app while someone writes. What was typed stays on the phone.
import { expectList, Form, ingredients } from "../support/pages.ts";
import { expect, test } from "../support/test.ts";

const back = "Your unsaved text is back.";
/** What the phone keeps of forms. */
const kept = () => Object.keys(localStorage).filter((key) => key.startsWith("dogear.draft."));

test("unsaved text comes back, with everything in the form", async ({ page }) => {
  await page.goto("/recipes/new");
  let form = new Form(page);
  await form.write({ title: "Lasagne", lines: ["12 sheets lasagne", "500 g minced beef"], steps: ["Make the sauce.", "Bake."] });
  await form.add("Section", "Béchamel");
  await page.getByText("Dinner", { exact: true }).click();
  await page.getByLabel("Servings").fill("6");
  await expect.poll(() => page.evaluate(kept)).toEqual(["dogear.draft./recipes"]);

  await page.goto("/");
  await page.goto("/recipes/new");
  form = new Form(page);
  await expect(page.getByText(back)).toBeVisible();
  await expect(form.title).toHaveValue("Lasagne");
  await form.expectLines("12 sheets lasagne", "500 g minced beef", "Béchamel");
  await expect(form.lines.last()).toHaveAttribute("data-kind", "section");
  await form.expectSteps("Make the sauce.", "Bake.");
  await expect(page.getByRole("checkbox", { name: "Dinner" })).toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Soup" })).not.toBeChecked();
  await expect(page.getByLabel("Servings")).toHaveValue("6");

  await form.save();
  await expect(page.locator("output")).toHaveText("6 servings");
  expect(await page.evaluate(kept)).toEqual([]);
  await page.goto("/recipes/new");
  await expect(form.title).toHaveValue("");
  await expect(page.getByText(back)).toBeHidden();
});

test("unsaved text can be discarded", async ({ page, app }) => {
  const id = await app.write({ title: "Bread", ingredients: ["500 g flour"] });
  await page.goto(`/recipes/${id}/edit`);
  const form = new Form(page);
  await form.title.fill("Bread, no, rolls");
  await expect.poll(() => page.evaluate(kept)).toHaveLength(1);
  await page.reload();
  await expect(form.title).toHaveValue("Bread, no, rolls");
  await page.getByRole("button", { name: "Discard it" }).click();
  await expect(form.title).toHaveValue("Bread");
  await expect(page.getByText(back)).toBeHidden();
  expect(await page.evaluate(kept)).toEqual([]);
});

test("Cancel forgets what was typed", async ({ page, app }) => {
  const id = await app.write({ title: "Bread" });
  await page.goto(`/recipes/${id}/edit`);
  await new Form(page).title.fill("Rolls");
  await expect.poll(() => page.evaluate(kept)).toHaveLength(1);
  await page.locator(".actions").getByRole("link", { name: "Cancel" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Bread");
  await page.getByRole("link", { name: "Edit" }).click();
  await expect(new Form(page).title).toHaveValue("Bread");
});

test("text that is as it was isn't kept", async ({ page, app }) => {
  const id = await app.write({ title: "Bread" });
  await page.goto(`/recipes/${id}/edit`);
  const form = new Form(page);
  await form.title.fill("Rolls");
  await expect.poll(() => page.evaluate(kept)).toHaveLength(1);
  await form.title.fill("Bread");
  await expect.poll(() => page.evaluate(kept)).toHaveLength(0);
});

test("text for an older version of a recipe isn't used", async ({ page, app, context }) => {
  const id = await app.write({ title: "Bread" });
  await page.goto(`/recipes/${id}/edit`);
  await new Form(page).title.fill("My bread");
  await expect.poll(() => page.evaluate(kept)).toHaveLength(1);
  const other = await context.newPage();
  await other.goto("/recipes/1");
  await app.send("POST", `/recipes/${id}`, [["title", "Their bread"], ["revision", await page.locator("[name=revision]").inputValue()]]);
  await page.goto(`/recipes/${id}/edit`);
  await expect(new Form(page).title).toHaveValue("Their bread");
  await expect(page.getByText(back)).toBeHidden();
});

test("nothing is lost if saving fails", async ({ page, app, allowed }) => {
  allowed.push(/Failed to load|network|connection/i);
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.write({ title: "Goulash", lines: ["600 g beef"] });
  await app.stop();
  const failed = page.waitForEvent("requestfailed");
  await form.saveButton.click();
  await failed;
  await expect(page.getByText("Dogear can't be reached.", { exact: false })).toBeVisible();
  await expect(form.title).toHaveValue("Goulash"); // the form is still there
  await expect(form.saveButton).toBeEnabled();
  await app.start();
  await page.goto("/recipes/new");
  await expect(page.getByText(back)).toBeVisible();
  await expect(form.title).toHaveValue("Goulash");
  await form.expectLines("600 g beef");
  await form.save();
  await expectList(ingredients(page), "600 g beef");
});

test("two taps on Save make one recipe", async ({ page }) => {
  await page.goto("/recipes/new");
  const form = new Form(page);
  await form.title.fill("Only one");
  await form.saveButton.evaluate((button: HTMLButtonElement) => { button.click(); button.click(); });
  await expect(page.getByText("Recipe saved.")).toBeVisible();
  await page.goto("/");
  await expect(page.locator(".card")).toHaveCount(1);
});

test("going back after saving doesn't offer the old form again", async ({ page }) => {
  await page.goto("/");
  await page.goto("/recipes/new");
  await new Form(page).title.fill("Only once");
  await new Form(page).save();
  await page.goBack();
  await expect(page).toHaveURL("/");
  await expect(page.locator(".card")).toHaveCount(1);
});
