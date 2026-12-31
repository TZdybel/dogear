import { more, read } from "../support/pages.ts";
import { type Dogear, expect, test } from "../support/test.ts";

async function fill(app: Dogear) {
  await app.write({ title: "Żurek z jajkiem", categories: ["soup"], rating: 9 });
  await app.write({ title: "Apple pie", categories: ["dessert", "baking"], prep: 30, cook: 60, rating: 6 });
  await app.write({ title: "Tomato soup", categories: ["soup"] });
}

const cards = ".card strong";

test("an empty cookbook says how to begin", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByText("Your cookbook is empty. Tap + to write the first recipe.")).toBeVisible();
  await page.getByRole("link", { name: "Add a recipe" }).click();
  await expect(page.getByRole("heading", { name: "Add a recipe" })).toBeVisible();
});

test("search while typing, without accents @desktop", async ({ page, app }) => {
  await fill(app);
  await page.goto("/");
  await expect(page.locator(cards)).toHaveText(["Tomato soup", "Apple pie", "Żurek z jajkiem"]);
  const search = page.getByRole("searchbox");
  await search.pressSequentially("zurek");
  await expect(page.locator(cards)).toHaveText(["Żurek z jajkiem"]);
  await expect(page).toHaveURL("/?q=zurek");
  await page.reload();
  await expect(search).toHaveValue("zurek");
  await expect(page.locator(cards)).toHaveText(["Żurek z jajkiem"]);
  await search.fill("nothing like this");
  await expect(page.getByText("No recipe matches.")).toBeVisible();
  await page.getByRole("link", { name: "Show all" }).click();
  await expect(page.locator(cards)).toHaveCount(3);
  await expect(page).toHaveURL("/");
});

test("search from another page", async ({ page, app }) => {
  await fill(app);
  await page.goto("/recipes/2");
  await page.getByRole("searchbox").fill("soup");
  await page.getByRole("searchbox").press("Enter");
  await expect(page.locator(cards)).toHaveText(["Tomato soup"]);
});

test("category and rating together", async ({ page, app }) => {
  await fill(app);
  await page.goto("/");
  const categories = page.getByRole("group", { name: "Categories" });
  expect(await read(categories.locator("label"))).toEqual(["All", "Soups", "Desserts", "Baking"]); // only those in use
  await categories.getByText("Soups").click();
  await expect(page.locator(cards)).toHaveText(["Tomato soup", "Żurek z jajkiem"]);

  await page.getByRole("button", { name: "Rating" }).click();
  await page.locator("#filters").getByText("Not rated").click();
  await expect(page.locator(cards)).toHaveText(["Tomato soup"]);
  await page.locator("#filters").getByText("Best (8 or more)").click();
  await page.getByRole("button", { name: "Done" }).click();
  await expect(page.locator("#filters")).toBeHidden();
  await expect(page.locator(cards)).toHaveText(["Żurek z jajkiem"]);
  await expect(page).toHaveURL(/category=soup.*rating=8|rating=8.*category=soup/);

  await categories.getByText("All").click();
  await expect(page.locator(cards)).toHaveText(["Żurek z jajkiem"]);
  await page.getByRole("button", { name: "Rating" }).click();
  await page.locator("#filters").getByText("5 or more").click();
  await expect(page.locator(cards)).toHaveText(["Apple pie", "Żurek z jajkiem"]);
});

test("a card tells the time or the category, and the rating", async ({ page, app }) => {
  await fill(app);
  await page.goto("/");
  await expect(page.locator(".card", { hasText: "Apple pie" })).toContainText("1 h 30 min");
  await expect(page.locator(".card", { hasText: "Tomato soup" })).toContainText("Soup");
  await expect(page.locator(".card", { hasText: "Żurek" }).locator(".fold.top")).toContainText("9");
  await expect(page.locator(".card", { hasText: "Apple pie" }).locator(".fold:not(.top)")).toContainText("6");
  await expect(page.locator(".card", { hasText: "Tomato soup" }).locator(".fold")).toHaveCount(0);
});

test("back from a recipe to the same search and the same place", async ({ page, app }) => {
  for (let n = 1; n <= 24; n++) await app.write({ title: `Soup number ${n}`, categories: ["soup"] });
  await app.write({ title: "Cake" });
  await page.goto("/");
  await page.getByRole("searchbox").fill("soup");
  await expect(page.locator(cards)).toHaveCount(24);
  await expect(page).toHaveURL("/?q=soup");
  const card = page.locator(".card", { hasText: "Soup number 3" }).last();
  await card.scrollIntoViewIfNeeded();
  const before = await page.evaluate(() => scrollY);
  expect(before).toBeGreaterThan(100);
  await card.getByRole("link").click();
  await expect(page.getByRole("heading", { name: "Soup number 3", exact: true })).toBeVisible();
  await page.locator(".recipe-top").getByRole("link", { name: "Back" }).click();
  await expect(page).toHaveURL("/?q=soup");
  await expect(page.getByRole("searchbox")).toHaveValue("soup");
  await expect.poll(async () => Math.abs((await page.evaluate(() => scrollY)) - before)).toBeLessThan(30);

  // After a stop elsewhere, the arrow leads to the same search all the same.
  await card.getByRole("link").click();
  await page.getByRole("link", { name: "Edit" }).click();
  await page.locator(".actions").getByRole("link", { name: "Cancel" }).click();
  await page.locator(".recipe-top").getByRole("link", { name: "Back" }).click();
  await expect(page).toHaveURL("/?q=soup");
});

test("the bar leads to every page @desktop", async ({ page, isMobile }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Add a recipe" }).click();
  await expect(page).toHaveURL("/add");
  await page.getByRole("link", { name: "To review" }).click();
  await expect(page).toHaveURL("/review");
  await expect(page.getByRole("link", { name: "To review" })).toHaveAttribute("aria-current", "true");
  await more(page, "Trash");
  await expect(page.getByText("The trash is empty.")).toBeVisible();
  await more(page, "Settings");
  await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();
  if (isMobile) await page.getByRole("link", { name: "Back" }).click(); // there is no room for "Recipes"
  else await page.getByRole("link", { name: "Recipes" }).click();
  await expect(page).toHaveURL("/");
});

test("the note about browser-only mode goes for good", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByText("Browser-only mode: Android phones can't install Dogear")).toBeVisible();
  await page.getByRole("link", { name: "Why, and how to change it" }).click();
  await expect(page.getByRole("heading", { name: "Browser-only mode" })).toBeInViewport();
  await page.goto("/");
  await page.getByRole("button", { name: "Close this note" }).click();
  await expect(page.getByText("Browser-only mode")).toHaveCount(0);
  await page.reload();
  await expect(page.getByText("Browser-only mode")).toHaveCount(0);
});

for (const address of ["/nothing", "/recipes/99", "/recipes/99/edit", "/review/99", "/recipes/x"]) {
  test(`no such page: ${address}`, async ({ page, allowed }) => {
    allowed.push(/404/);
    const answer = await page.goto(address);
    expect(answer?.status()).toBe(404);
    await expect(page.getByText("There is no such page.")).toBeVisible();
    await page.getByRole("link", { name: "Recipes" }).last().click();
    await expect(page).toHaveURL("/");
  });
}
