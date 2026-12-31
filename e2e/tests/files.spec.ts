import { readFileSync } from "node:fs";
import path from "node:path";
import { gzipSync } from "node:zlib";
import { colour, expectList, ingredients, photo } from "../support/pages.ts";
import { soup, waiting } from "../support/samples.ts";
import { Dogear } from "../support/dogear.ts";
import { expect, test } from "../support/test.ts";
import { copy, unzip, zip } from "../support/zip.ts";
import type { Page } from "@playwright/test";

async function load(page: Page, name: string, buffer: Buffer) {
  await page.goto("/settings");
  await page.locator("input[name=copy]").setInputFiles({ name, mimeType: "application/octet-stream", buffer });
}

async function download(page: Page, button: string) {
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: button }).click()]);
  return { name: file.suggestedFilename(), data: readFileSync(await file.path()) };
}

/** Two copies are the same but for the numbers, the names of pictures and the time. */
const same = (file: Buffer) => unzip(file)["dogear.json"].toString()
  .replace(/"exported_at":"[^"]*"/, "").replace(/"id": \d+/g, "").replace(/pictures\/[0-9a-f]{32}/g, "pictures/x");

test("a copy of everything goes to another Dogear @desktop", async ({ page, app, browser, contextOptions }) => {
  const cover = await app.picture(readFileSync(photo("jpg")));
  const cake = await app.write({ title: "Cake", ingredients: ["Dough:", "2 cups flour", "3 eggs"], steps: ["Bake at 180°C."], categories: ["baking"], servings: 4, rating: 9, cover, source: "https://www.example.com/cake" });
  await app.send("POST", `/recipes/${cake}/notes`, [["notes", "Good!"]]);
  const old = await app.write({ title: "Old" });
  await app.send("POST", `/recipes/${old}/trash`, []);
  await app.sendFile("/settings/copy", "copy", copy({ to_review: [waiting(1)] }));
  await page.goto("/settings");
  const file = await download(page, "Download ZIP");
  expect(file.name).toMatch(/^dogear-\d{4}-\d\d-\d\d\.zip$/);

  const other = new Dogear(app.setup);
  await other.open();
  const context = await browser.newContext({ ...contextOptions, proxy: { server: `http://127.0.0.1:${other.proxy.port}` }, baseURL: other.url });
  try {
    const there = await context.newPage();
    await load(there, file.name, file.data);
    await expect(there.getByText("Copy loaded. New recipes: 2. New links and drafts: 1.")).toBeVisible();
    expect(same((await other.send("GET", "/export")).body)).toBe(same(file.data));
    await load(there, file.name, file.data); // twice is safe
    await expect(there.getByText("New recipes: 0. New links and drafts: 0. Already here: 3.")).toBeVisible();
    await there.goto("/");
    await there.getByRole("link", { name: "Cake" }).click();
    await expectList(ingredients(there), "240 g flour (2 cups)", "3 eggs");
    await expect(there.getByRole("textbox", { name: "Notes" })).toHaveValue("Good!");
    expect(await colour(there.locator(".photo img.pic"), 0.4, 0.5)).toBe("green");
    await there.goto("/trash");
    await expect(there.locator(".trash li")).toContainText("Old");
  } finally {
    await context.close();
    await other.close();
  }
});

const picture = readFileSync(photo("png"));
const egg = { note: "2 eggs" };
const apps: Record<string, { file: string; data: () => Buffer; said: string }> = {
  Mealie: {
    file: "mealie.zip", said: "Recipes from Mealie loaded. New recipes: 1.",
    data: () => zip({
      "recipes/omelette/omelette.json": JSON.stringify({ slug: "omelette", name: "Omelette", recipe_ingredient: [egg, { quantity: 10, unit: { name: "g" }, food: { name: "butter" } }], recipe_instructions: [{ text: "Fry." }], recipe_category: [{ name: "Breakfast" }] }),
      "recipes/omelette/images/original.webp": picture,
    }),
  },
  Paprika: {
    file: "all.paprikarecipes", said: "Recipes from Paprika loaded. New recipes: 1.",
    data: () => zip({ "Omelette.paprikarecipe": gzipSync(JSON.stringify({ name: "Omelette", ingredients: "2 eggs\n10 g butter", directions: "Fry.", description: "", rating: 0, categories: ["Breakfast"], photos: [], photo_large: null, photo_data: picture.toString("base64") })) }),
  },
  "Recipe Keeper": {
    file: "keeper.zip", said: "Recipes from Recipe Keeper loaded. New recipes: 1.",
    data: () => zip({
      "recipes.html": `<!DOCTYPE html><html><body><div class="recipe-details"><meta content="1" itemprop="recipeId"><h2 itemprop="name">Omelette</h2>Courses: <span itemprop="recipeCourse">Breakfast</span>
        <div class="recipe-ingredients" itemprop="recipeIngredients"><p>2 eggs</p><p>10 g butter</p></div><div itemprop="recipeDirections"><p>1. Fry.</p></div>
        <div class="recipe-photos-div"><img src="images/1_0.png" class="recipe-photos"></div><meta content="images/1_0.png" itemprop="photo0"></div></body></html>`,
      "images/1_0.png": picture,
    }),
  },
  Tandoor: {
    file: "tandoor.zip", said: "Recipes from Tandoor loaded. New recipes: 1.",
    data: () => {
      const line = (amount: number, unit: string | null, name: string, plural = name) => ({ food: { name, plural_name: plural }, unit: unit && { name: unit }, amount, note: "", is_header: false, no_amount: false });
      const recipe = { name: "Omelette", keywords: [{ name: "Breakfast" }], steps: [{ name: "", instruction: "Fry.", ingredients: [line(2, null, "egg", "eggs"), line(10, "g", "butter")], time: 0 }] };
      return zip({ "1.zip": zip({ "recipe.json": JSON.stringify(recipe), "image.png": picture }) });
    },
  },
  "Nextcloud Cookbook": {
    file: "Recipes.zip", said: "Recipes from Nextcloud Cookbook loaded. New recipes: 1.",
    data: () => zip({
      "Recipes/Omelette/recipe.json": JSON.stringify({ "@context": "http://schema.org", "@type": "Recipe", id: "17", name: "Omelette", printImage: true, imageUrl: "/apps/x", recipeCategory: "Breakfast", recipeYield: 1, tool: [], nutrition: [], recipeIngredient: ["2 eggs", "10 g butter"], recipeInstructions: ["Fry."], dateCreated: "2021-01-30T14:58:58+0000", dateModified: "2022-01-30T14:58:58+0000" }),
      "Recipes/Omelette/full.jpg": picture,
    }),
  },
};

for (const [name, sample] of Object.entries(apps)) {
  test(`recipes from ${name}`, async ({ page }) => {
    await load(page, sample.file, sample.data());
    await expect(page.locator(".flash")).toHaveText(sample.said);
    await page.goto("/?category=breakfast");
    await page.getByRole("link", { name: "Omelette" }).click();
    await expectList(ingredients(page), "2 eggs", "10 g butter");
    await expectList(page.locator(".steps li"), "Fry.");
    expect(await colour(page.locator(".photo img.pic"), 0.4, 0.5)).toBe("green");
    await load(page, sample.file, sample.data());
    await expect(page.locator(".flash")).toContainText("New recipes: 0. Already here: 1.");
  });
}

test("recipes from RecipeSage, and one that can't be read", async ({ page }) => {
  const recipe = (more: object) => ({ "@context": "http://schema.org", "@type": "Recipe", identifier: "x", recipeIngredient: ["2 eggs"], recipeInstructions: ["Fry."], ...more });
  await load(page, "recipesage.json", Buffer.from(JSON.stringify([recipe({ name: "Omelette" }), recipe({ name: "" })])));
  await expect(page.locator(".flash")).toContainText("New recipes: 1. Recipes that could not be read: 1.");
  await page.goto("/");
  await expect(page.locator(".card")).toHaveText(["Omelette"]);
});

test("files that are no recipes", async ({ page, allowed }) => {
  allowed.push(/422/);
  const toast = page.locator("#toast");
  await load(page, "x.zip", zip({ "hello.txt": "Hello" }));
  await expect(toast).toHaveText("This is not a copy made by Dogear or an export that Dogear knows, or the file is damaged. Nothing was added.");
  await load(page, "x.pdf", readFileSync(path.join(import.meta.dirname, "../package.json")));
  await expect(toast).toContainText("This is not a copy made by Dogear");
  await load(page, "new.zip", copy({ version: 99 }));
  await expect(toast).toHaveText("This copy was made by a newer version of Dogear. Update Dogear first.");
  await page.goto("/");
  await expect(page.getByText("Your cookbook is empty.")).toBeVisible();
});

test("a reverse proxy gives up while a file is loaded", async ({ page, app, allowed }) => {
  allowed.push(/504/);
  app.proxy.answer = 504;
  await load(page, "copy.zip", copy({ to_review: [waiting(1)] }));
  await expect(page.locator("#toast")).toContainText("The connection broke. Dogear probably goes on by itself.");
});

test("recipes for another app come back whole", async ({ page, app }) => {
  const cover = await app.picture(readFileSync(photo("jpg")));
  const id = await app.write({ title: "Cake", ingredients: ["200 g flour", "Icing:", "100 g sugar"], steps: ["Bake."], servings: 4, prep: 10, cover, source: "https://www.example.com/cake" });
  await app.write({ title: "Bread", ingredients: ["500 g flour"] });
  await page.goto("/settings");
  const all = await download(page, "Download recipes");
  expect(Object.keys(unzip(all.data)).filter((name) => name.endsWith("recipe.json"))).toHaveLength(2);
  await page.goto(`/recipes/${id}`);
  const one = await download(page, "Download for another app");
  const files = unzip(one.data);
  const [json] = Object.keys(files).filter((name) => name.endsWith("recipe.json"));
  expect(JSON.parse(files[json].toString())).toMatchObject({ "@type": "Recipe", name: "Cake", recipeIngredient: ["200 g flour", "## Icing", "100 g sugar"], recipeYield: 4, prepTime: "PT10M" });

  // Someone gets it and loads it into a Dogear of their own.
  await app.send("POST", `/recipes/${id}/trash`, []);
  const other = new Dogear(app.setup);
  await other.open();
  try {
    const { headers } = await other.sendFile("/settings/copy", "copy", all.data);
    expect(headers.location).toContain("loaded=2");
    expect((await other.send("GET", "/")).text).toContain("Cake");
  } finally { await other.close(); }
});

test("a loaded recipe closes the link with the same source", async ({ page, app }) => {
  app.web.put("https://www.example.com/soup", `<title>Soup</title><main>${soup.text}</main>`);
  app.gemini.read("Tomato soup", soup.answer);
  await app.send("POST", "/links", [["link", "https://www.example.com/soup"]]);
  await page.goto("/review");
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await load(page, "one.json", Buffer.from(JSON.stringify({ "@context": "https://schema.org", "@type": "Recipe", name: "Soup", url: "https://www.example.com/soup", recipeIngredient: ["1 onion"], recipeInstructions: ["Cook."] })));
  await expect(page.locator(".flash")).toContainText("New recipes: 1.");
  await page.goto("/review");
  await expect(page.getByText("Nothing here yet.")).toBeVisible();
});
