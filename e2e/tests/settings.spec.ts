import { more } from "../support/pages.ts";
import { expect, test } from "../support/test.ts";

test.beforeEach(async ({ page }) => { await page.goto("/settings"); });

const saved = "Saved";

test("the language counts for everyone at once @desktop", async ({ page, browser, app, contextOptions }) => {
  await page.locator("#language").getByText("Polski").click();
  await expect(page.locator("#language").getByText("Zapisano")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Ustawienia");
  await expect(page).toHaveURL("/settings#language");
  const other = await browser.newContext({ ...contextOptions, proxy: { server: `http://127.0.0.1:${app.proxy.port}` }, baseURL: app.url });
  const phone = await other.newPage();
  await phone.goto("/add");
  await expect(phone.locator("html")).toHaveAttribute("lang", "pl");
  await expect(phone.getByRole("heading", { level: 1 })).toHaveText("Dodaj przepis");
  await other.close();
  await page.locator("#language").getByText("English").click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Settings");
});

test("the button for the shopping list goes and comes back", async ({ page, app }) => {
  const id = await app.write({ title: "Soup", ingredients: ["1 onion"] });
  const button = page.getByRole("switch", { name: "“Add to shopping list” on recipe pages" });
  await expect(button).toBeChecked();
  await button.click();
  await expect(page.locator("#shopping-list").getByText(saved, { exact: true })).toBeVisible();
  await expect(button).not.toBeChecked();
  await page.goto(`/recipes/${id}`);
  await expect(page.getByRole("heading", { name: "Ingredients" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Add to shopping list" })).toHaveCount(0);
  expect((await app.send("GET", `/recipes/${id}/shopping`)).status).toBe(404);
  await page.goto("/settings");
  await button.click();
  await expect(page.locator("#shopping-list").getByText(saved, { exact: true })).toBeVisible();
  await expect(button).toBeChecked();
  await page.goto(`/recipes/${id}`);
  await expect(page.getByRole("link", { name: "Add to shopping list" })).toBeVisible();
});

test("Home Assistant: what is wrong stands next to the field", async ({ page, allowed }) => {
  allowed.push(/422/);
  const part = page.locator("#shopping-list");
  await expect(part).toContainText("Nothing is sent without a token.");
  await page.getByLabel("To-do list or script").fill("Shopping List");
  await page.getByLabel("Home Assistant's address").fill("192.168.1.10");
  await part.getByRole("button", { name: "Save" }).click();
  await expect(part).toContainText("Write the name as Home Assistant shows it");
  await expect(part).toContainText("Write only the address, starting with http:// or https://");
  await expect(page.getByLabel("To-do list or script")).toHaveValue("Shopping List");
  await expect(page.getByLabel("To-do list or script")).toHaveAttribute("aria-invalid", "true");
  await page.getByLabel("To-do list or script").fill("todo.shopping");
  await page.getByLabel("Home Assistant's address").fill("http://192.168.1.10:8123");
  await part.getByRole("button", { name: "Save" }).click();
  await expect(part.getByText(saved, { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("To-do list or script")).toHaveValue("todo.shopping");
});

test("the Gemini model", async ({ page, app, allowed }) => {
  allowed.push(/422/);
  const part = page.locator("#imports"), field = page.getByLabel("Gemini model");
  await field.fill("no such/model");
  await part.getByRole("button", { name: "Save" }).click();
  await expect(part).toContainText("This can't be the name of a model.");
  await field.fill("gemini-1.0-gone");
  await part.getByRole("button", { name: "Save" }).click();
  await expect(part).toContainText("Google has no Gemini model with this name that can read recipes.");
  app.gemini.models.add("gemini-9-new");
  await field.fill("gemini-9-new");
  await part.getByRole("button", { name: "Save" }).click();
  await expect(part.getByText(saved, { exact: true })).toBeVisible();
  await expect(field).toHaveValue("gemini-9-new");
});

test("the corgi is a choice of each phone", async ({ page, app }) => {
  const id = await app.write({ title: "Soup" });
  await page.getByText("Dango", { exact: true }).click();
  await expect(page.locator(".logo img")).toHaveAttribute("src", /dango/); // the page after it was saved
  await expect(page.getByRole("radio", { name: "Dango" })).toBeChecked();
  await page.goto(`/recipes/${id}`);
  await expect(page.locator(".photo .no-pic img")).toHaveAttribute("src", /dango/);
  await page.locator("#dog-ear").click();
  await page.locator("#rate").getByRole("button", { name: "10", exact: true }).click();
  await page.locator("#dog-ear").click();
  await expect(page.locator("#rate .mood img")).toHaveAttribute("src", /dango-starry/);
  expect((await app.send("GET", "/")).text).toContain("tori.svg"); // another phone
  await page.goto("/settings");
  await page.getByText("Tori", { exact: true }).click();
  await expect(page.locator(".logo img")).toHaveAttribute("src", /tori/); // the page after it was saved
  await expect(page.getByRole("radio", { name: "Tori" })).toBeChecked();
});

test("the theme follows the phone until someone picks the other one @desktop", async ({ page }) => {
  const background = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor + getComputedStyle(document.documentElement).backgroundColor);
  const bar = () => page.locator("meta[name=theme-color]").evaluateAll((all) => [...new Set(all.map((m) => (m as HTMLMetaElement).content))]);
  await page.emulateMedia({ colorScheme: "light" });
  const light = await background();
  await page.emulateMedia({ colorScheme: "dark" });
  const dark = await background();
  expect(dark).not.toBe(light);
  await more(page, "Light theme");
  expect(await background()).toBe(light);
  expect(await bar()).toEqual(["#f6f4f4"]);
  await page.goto("/");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  expect(await background()).toBe(light);
  await more(page, "Dark theme"); // as the phone has it, so it follows the phone again
  expect(await background()).toBe(dark);
  await page.reload();
  await expect(page.locator("html")).not.toHaveAttribute("data-theme", /./);
  await page.emulateMedia({ colorScheme: "light" });
  expect(await background()).toBe(light);
  await more(page, "Dark theme");
  await page.reload();
  expect(await background()).toBe(dark);
});

test("what Dogear does by itself, and versions", async ({ page }) => {
  await expect(page.getByText(/Latest: \d\d:\d\d\. Dogear keeps the last seven/)).toBeVisible();
  await expect(page.getByText("yt-dlp 2026.01.02")).toBeVisible();
  await expect(page.getByText("Dogear e2e")).toBeVisible();
});

test("the guide for iPhones is only on iPhones", async ({ page }, info) => {
  await expect(page.getByRole("heading", { name: "iPhone" })).toHaveCount(info.project.name === "iphone" ? 1 : 0);
});
