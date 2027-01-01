// app.js and htmx only make things nicer. Everything works with plain forms too.
import { expectList, ingredients, photo } from "../support/pages.ts";
import { pasta, soup } from "../support/samples.ts";
import { expect, film, test } from "../support/test.ts";
import { zip } from "../support/zip.ts";

test.use({ javaScriptEnabled: false });

test("search and filter", async ({ page, app }) => {
  await app.write({ title: "Soup", categories: ["soup"] });
  await app.write({ title: "Cake", categories: ["dessert"], ingredients: ["3 carrots"] });
  await page.goto("/");
  await page.getByRole("searchbox").fill("cake");
  await page.getByRole("searchbox").press("Enter");
  await expect(page.locator(".card strong")).toHaveText(["Cake"]);
  await page.getByRole("searchbox").fill("carrot");
  await page.getByRole("searchbox").press("Enter");
  await expect(page.getByRole("heading", { name: "In the ingredients" })).toBeVisible();
  await expect(page.locator(".card strong")).toHaveText(["Cake"]);
  await page.getByRole("searchbox").fill("");
  await page.getByText("Soups").click();
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.locator(".card strong")).toHaveText(["Soup"]);
});

test("write, rate, note and scale a recipe", async ({ page }) => {
  await page.goto("/recipes/new");
  await page.getByLabel("Name", { exact: true }).fill("Soup");
  await page.locator("#ingredient-rows textarea").first().fill("100 g carrots");
  await page.getByLabel("Servings").fill("1");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Recipe saved.")).toBeVisible();
  await page.getByRole("link", { name: "More servings" }).click();
  await expectList(ingredients(page), "200 g carrots");
  await expect(page.getByRole("button", { name: "Cook" })).toBeHidden(); // it needs the script
  await page.getByRole("button", { name: "Rate", exact: true }).click();
  await page.locator("#rate").getByRole("button", { name: "7", exact: true }).click();
  await expect(page.locator("#rating > p")).toContainText("7 out of 10");
  await page.getByRole("textbox", { name: "Notes" }).fill("Nice");
  await page.locator("#notes").getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("textbox", { name: "Notes" })).toHaveText("Nice");
});

test("settings have a button to save", async ({ page }) => {
  await page.goto("/settings");
  await page.locator("#units").getByText("Imperial", { exact: true }).click();
  await page.locator("#units").getByRole("button", { name: "Save" }).click();
  await expect(page.locator("#units").getByText("Saved", { exact: true })).toBeVisible();
  await page.getByText("Dango", { exact: true }).click();
  await page.locator(".corgi-switch").getByRole("button", { name: "Save" }).click();
  await expect(page.locator(".logo img")).toHaveAttribute("src", /dango/); // the page after it was saved
});

test("send files", async ({ page, app, allowed }) => {
  allowed.push(/415/);
  await page.goto("/add");
  const video = (buffer: Buffer) => page.locator("input[name=video]").setInputFiles({ name: "a.mp4", mimeType: "video/mp4", buffer });
  await video(Buffer.from("no film"));
  await page.getByRole("button", { name: "Send the video" }).click();
  await expect(page.getByRole("alert")).toContainText("This file is not a video that Dogear knows.");
  app.gemini.watch("This is a video.", pasta.watched);
  await video(film());
  await page.getByRole("button", { name: "Send the video" }).click();
  await expect(page.getByText("Saved. You can close Dogear")).toBeVisible();
  await expect.poll(() => app.gemini.left).toEqual([]);
  await page.goto("/settings");
  await page.locator("input[name=copy]").setInputFiles({ name: "a.zip", mimeType: "application/zip", buffer: zip({ "Soup/recipe.json": JSON.stringify({ "@context": "https://schema.org", "@type": "Recipe", name: "Soup", recipeIngredient: ["1 onion"], recipeInstructions: ["Cook."] }) }) });
  await page.getByRole("button", { name: "Load", exact: true }).click();
  await expect(page.locator(".flash")).toContainText("New recipes: 1.");
});

test("import photos", async ({ page, app, allowed }) => {
  allowed.push(/422/);
  await page.goto("/add");
  await page.getByRole("link", { name: "Recipe from photos" }).click();
  await page.getByRole("button", { name: "Import the recipe" }).click();
  await expect(page.getByRole("alert")).toContainText("No photo was chosen.");
  app.gemini.copy(2, soup.text);
  app.gemini.read("Tomato soup", soup.answer);
  await page.getByLabel("Photos of the recipe").setInputFiles([photo("jpg"), photo("png")]);
  await page.getByRole("button", { name: "Import the recipe" }).click();
  await expect(page.getByText("Saved. You can close Dogear")).toBeVisible();
  await expect.poll(() => app.gemini.left).toEqual([]);
});

test.describe("with Home Assistant", () => {
  test.use({ setup: { env: { DOGEAR_HA_TOKEN: "e2e-not-a-real-token-9876543210" } } });
  test("send a shopping list", async ({ page, app }) => {
    await app.set({ shopping_list: "todo.shopping", ha_url: app.homeAssistant.address });
    const id = await app.write({ title: "Soup", ingredients: ["100 g flour"] });
    await page.goto(`/recipes/${id}/shopping`);
    await expect(page.locator("[data-share]")).toBeHidden();
    await page.getByRole("button", { name: "Send to Home Assistant" }).click();
    await expect(page.locator("#shopping-status")).toHaveText("Sent 1 item to Home Assistant.");
  });
});
