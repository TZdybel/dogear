import { readFileSync } from "node:fs";
import { colour, expectList, Form, ingredients, photo } from "../support/pages.ts";
import { post, soup } from "../support/samples.ts";
import { type Dogear, expect, noRecipe, test } from "../support/test.ts";
import type { Page } from "@playwright/test";

async function add(page: Page, link: string) {
  await page.goto("/add");
  await page.getByLabel("Paste a link or the text of a recipe").fill(link);
  await page.getByRole("button", { name: "Import" }).click();
}

const link = "https://recipes.example/tomato-soup";
/** A website with a recipe for programs in its page. */
function website(app: Dogear) {
  const recipe = {
    "@context": "https://schema.org", "@type": "Recipe", name: "Tomato soup", image: "/soup.jpg", author: { name: "Ann" }, recipeYield: "2",
    recipeIngredient: ["500 g tomatoes", "1 onion"], recipeInstructions: ["Cook everything for 20 minutes.", "Blend it well and serve it with bread."],
  };
  app.web.put(link, `<title>Soup | Recipes</title><script type="application/ld+json">${JSON.stringify(recipe)}</script><p>Buy our book!</p>`);
  app.web.put("https://recipes.example/soup.jpg", { type: "image/jpeg", body: readFileSync(photo("jpg")) });
}

test("a website with a recipe and a picture @desktop", async ({ page, app }) => {
  website(app);
  app.gemini.read("500 g tomatoes", soup.answer);
  await add(page, `Look at this: ${link}?utm_source=app#comments`);
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await expect(page.locator(".link").getByRole("link", { name: "recipes.example" })).toBeVisible();
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await expect(page.locator("#cover-preview")).toBeVisible();
  await expect(page.getByLabel("Source link")).toHaveValue(link);
  await new Form(page).save();
  await expectList(ingredients(page), "500 g tomatoes", "1 onion");
  expect(await colour(page.locator(".photo img.pic"), 0.4, 0.5)).toBe("green");
  await expect(page.getByRole("link", { name: "recipes.example" })).toHaveAttribute("href", link);
  expect(app.web.asked).toEqual([link, "https://recipes.example/soup.jpg"]);
});

test("a website with only a text, behind a short link", async ({ page, app }) => {
  app.web.put("http://short.example/x", { to: "https://blog.example/soup" });
  app.web.put("https://blog.example/soup", `<title>My blog</title><main>${soup.text}</main>`);
  app.gemini.read("Tomato soup for 2 people", soup.answer);
  await add(page, "http://short.example/x");
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await expect(page.getByLabel("Source link")).toHaveValue("https://blog.example/soup");
});

test("the same link again: in the list, in the cookbook and in the trash", async ({ page, app }) => {
  website(app);
  app.gemini.read("500 g tomatoes", soup.answer);
  await add(page, link);
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await add(page, `${link}?utm_medium=mail`);
  await expect(page.getByText("This link is already here.")).toBeVisible();
  await expect(page.locator(".link")).toHaveCount(1);
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await new Form(page).save();

  await add(page, link);
  await expect(page.getByText("This recipe is already in the cookbook.")).toBeVisible();
  await page.getByRole("link", { name: "Open recipe" }).click();
  await page.getByRole("button", { name: "Move to trash" }).click();
  await expect(page.getByText("Recipe moved to the trash.")).toBeVisible();
  await add(page, link);
  await expect(page.getByText("This recipe is in the trash. You can restore it.")).toBeVisible();
  await page.getByRole("button", { name: "Restore" }).click();
  await expect(page.getByText("Recipe restored.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Tomato soup");
});

for (const [name, at, id] of [["TikTok", post.tiktok, "7300000000000000001"], ["Instagram", post.instagram, "CxYz12345"]] as const) {
  test(`a post on ${name} with the whole recipe`, async ({ page, app }) => {
    app.posts.put(id, { description: soup.text, uploader: "Ann", thumbnail: "https://pictures.example/p.png" });
    app.web.put("https://pictures.example/p.png", { type: "image/png", body: readFileSync(photo("png")) });
    app.gemini.read("Tomato soup for 2 people", soup.answer);
    await add(page, `${at}?igsh=abc&_t=1`);
    await page.getByRole("link", { name: "Review", exact: true }).click();
    await expect(page.locator("#cover-preview")).toBeVisible();
    await expect(page.getByLabel("Source link")).toHaveValue(at);
    await new Form(page).save();
    expect(app.posts.asked).toEqual([at]);
  });
}

test("a short link to a post that is here already", async ({ page, app }) => {
  app.posts.put("7300000000000000001", { description: soup.text });
  app.gemini.read("Tomato soup", soup.answer);
  await add(page, post.tiktok);
  await expect(page.getByText("Ready to review.")).toBeVisible();
  app.web.put("https://vm.tiktok.com/abc", { to: post.tiktok });
  await add(page, "https://vm.tiktok.com/abc");
  await expect(page.getByText("The same post is already here.")).toBeVisible();
});

for (const [said, shown] of [
  ["ERROR: This account is private", "The post is private."],
  ["ERROR: You need to log in to see it", "The platform shows this post only after logging in."],
  ["ERROR: HTTP Error 404: Not Found", "The post was deleted or never existed."],
] as const) {
  test(`a post that can't be read: ${shown}`, async ({ page, app }) => {
    app.posts.fail("7300000000000000001", said);
    await add(page, post.tiktok);
    await expect(page.getByText(shown)).toBeVisible();
    await expect(page.locator(".scene-failed")).toBeVisible();
  });
}

test("a platform that is closed for now is asked again later", async ({ page, app }) => {
  app.posts.fail("7300000000000000001", "ERROR: Your IP address is blocked");
  await add(page, post.tiktok);
  await expect(page.getByText("The platform does not let Dogear in right now.")).toBeVisible();
  await expect(page.getByText(/Next try: \d\d:\d\d\./)).toBeVisible();
});

for (const [name, address, shown] of [
  ["a device at home", "http://192.168.1.1/admin", "This link leads to a device in the home network, so Dogear does not open it."],
  ["this computer", "http://127.0.0.1/", "This link leads to a device in the home network"],
  ["a page that is gone", "https://gone.example/", "The post was deleted or never existed."],
  ["a website that refuses", "https://refuses.example/", "The website does not let Dogear in."],
  ["a file", "https://file.example/", "There is no readable page behind this link."],
] as const) {
  test(`${name} is no recipe`, async ({ page, app }) => {
    app.web.put("https://gone.example/", { status: 404 });
    app.web.put("https://refuses.example/", { status: 403 });
    app.web.put("https://file.example/", { type: "application/pdf", body: "%PDF" });
    await add(page, address);
    await expect(page.getByText(shown)).toBeVisible();
    expect(app.gemini.prompts).toEqual([]);
  });
}

test("a website that leads into the home network", async ({ page, app }) => {
  app.web.put("https://trick.example/", { to: "http://10.0.0.1/" });
  await add(page, "https://trick.example/");
  await expect(page.getByText("This link leads to a device in the home network")).toBeVisible();
});

test("paste the text of a link that can't be read", async ({ page, app, allowed }) => {
  allowed.push(/422/);
  app.web.put(link, { status: 403 });
  await add(page, link);
  await page.getByRole("link", { name: "Paste text" }).click();
  await expect(page.getByRole("heading", { name: "Recipe text" })).toBeVisible();
  const field = page.getByLabel("Paste or complete the recipe, in any language");
  await field.fill("Tomato soup");
  await page.getByRole("button", { name: "Make a draft" }).click();
  await expect(page.getByRole("alert")).toContainText("This text is too short to be a recipe.");
  await expect(field).toHaveValue("Tomato soup");
  app.gemini.read("Tomato soup for 2 people", soup.answer);
  await field.fill(soup.text);
  await page.getByRole("button", { name: "Make a draft" }).click();
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await expect(page.getByLabel("Source link")).toHaveValue(link);
});

test("a website without a recipe", async ({ page, app }) => {
  app.web.put(link, "<title>News</title><p>Nothing to eat here, only news of the day.</p>");
  app.gemini.read("news of the day", noRecipe);
  await add(page, link);
  await expect(page.getByText("No recipe found.")).toBeVisible();
  await expect(page.locator(".link-title")).toHaveText("News");
});

test("a website without a recipe is read again: with the button, and when it is added again", async ({ page, app }) => {
  app.web.put(link, "<title>News</title><p>Nothing to eat here, only news of the day.</p>");
  app.gemini.read("news of the day", noRecipe);
  await add(page, link);
  await expect(page.getByText("No recipe found.")).toBeVisible();
  app.gemini.read("news of the day", noRecipe);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByText("The import has started.")).toBeVisible();
  await expect(page.getByText("No recipe found.")).toBeVisible();
  website(app);
  app.gemini.read("500 g tomatoes", soup.answer);
  await add(page, link);
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await expect(page.locator(".link")).toHaveCount(1);
});

test("a link that failed is tried again: with the button, and when it is added again", async ({ page, app }) => {
  app.web.put(link, { status: 403 });
  await add(page, link);
  await expect(page.getByText("The website does not let Dogear in.")).toBeVisible();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByText("The import has started.")).toBeVisible();
  await expect(page.getByText("The website does not let Dogear in.")).toBeVisible();
  expect(app.web.asked).toEqual([link, link]);
  await page.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Removed from the list.")).toBeVisible();
  website(app);
  app.gemini.read("500 g tomatoes", soup.answer);
  await add(page, link);
  await expect(page.getByText("Ready to review.")).toBeVisible();
});

test("a link that was only saved is imported with a tap", async ({ page, app }) => {
  const { copy } = await import("../support/zip.ts");
  await app.sendFile("/settings/copy", "copy", copy({ to_review: [{ id: 1, source_url: link, status: "received", title: "", original_text: "", created_at: "2026-01-02T10:00:00Z" }] }));
  website(app);
  app.gemini.read("500 g tomatoes", soup.answer);
  await page.goto("/review");
  await expect(page.locator(".link time")).toHaveText("2026-01-02 11:00"); // in Warsaw
  await page.locator(".link").getByRole("button", { name: "Import" }).click();
  await expect(page.getByText("Ready to review.")).toBeVisible();
});
