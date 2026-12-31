import { expectList, more } from "../support/pages.ts";
import { type Dogear, expect, test } from "../support/test.ts";
import type { Page } from "@playwright/test";

const write = (app: Dogear) => app.write({
  title: "Apple pie", servings: 4,
  ingredients: ["Dough:", "300 g flour", "100 g butter (cold)", "Topping:", "50 g butter", "2 eggs", "250 g ground beef (5% fat)", "1 pinch salt", "100 ml water"],
});
const items = (page: Page) => page.locator(".shop-items li");
const count = (page: Page) => page.locator("#shopping-count strong");

test("the list of a recipe @desktop", async ({ page, app }) => {
  const id = await write(app);
  await page.goto(`/recipes/${id}?servings=8`);
  await page.getByRole("link", { name: "Add to shopping list" }).click();
  await expect(page.getByText("8 servings")).toBeVisible();
  // The same thing is one line, and most brackets are gone.
  await expectList(items(page), "600 g flour", "300 g butter", "4 eggs", "500 g ground beef, 5% fat", "2 pinches salt", "200 ml water");
  await expect(count(page)).toHaveText("4/6"); // salt and water are at home
  await items(page).filter({ hasText: "salt" }).click();
  await items(page).filter({ hasText: "eggs" }).click();
  await items(page).filter({ hasText: "flour" }).click();
  await expect(count(page)).toHaveText("3/6");
  await page.getByRole("link", { name: "Back" }).click();
  await expect(page.locator("output")).toHaveText("8 servings");
});

test("copy the list where there is no share menu @desktop", async ({ page, app }) => {
  const id = await write(app);
  await page.goto(`/recipes/${id}/shopping`);
  await items(page).filter({ hasText: "beef" }).click();
  await page.getByRole("button", { name: "Copy" }).click();
  await expect(page.locator("#toast")).toHaveText("Copied. Paste it where you keep your list.");
  await page.goto("/add");
  const field = page.getByLabel("Paste a link");
  await field.focus();
  await page.keyboard.press("ControlOrMeta+v");
  await expect(field).toHaveValue("Apple pie\n- 300 g flour\n- 150 g butter\n- 2 eggs");
});

test("nothing is ticked", async ({ page, app }) => {
  const id = await app.write({ title: "Water", ingredients: ["1 l water"] });
  await page.goto(`/recipes/${id}/shopping`);
  await expect(count(page)).toHaveText("0/1");
  await page.getByRole("button", { name: "Copy" }).click();
  await expect(page.locator("#toast")).toHaveText("Nothing is ticked.");
});

test.describe("over HTTPS", () => {
  test.use({ setup: { https: true } });
  test("share the list", async ({ page, app }) => {
    // No browser of a test has a share menu.
    await page.addInitScript(() => {
      Object.defineProperty(navigator, "share", { configurable: true, value: async (data: ShareData) => { document.documentElement.dataset.shared = JSON.stringify(data); throw new DOMException("closed", "AbortError"); } });
    });
    const id = await write(app);
    await page.goto(`/recipes/${id}/shopping`);
    await page.getByRole("button", { name: "Share" }).click();
    const shared = JSON.parse((await page.locator("html").getAttribute("data-shared")) ?? "");
    expect(shared).toEqual({ title: "Apple pie", text: "Apple pie\n- 300 g flour\n- 150 g butter\n- 2 eggs\n- 250 g ground beef, 5% fat" });
    await expect(page.locator("#toast")).toBeHidden(); // closing the menu is no mistake
  });
});

test.describe("with Home Assistant", () => {
  // The token is the one of the made-up Home Assistant.
  test.use({ setup: { env: { DOGEAR_HA_TOKEN: "e2e-not-a-real-token-9876543210" } } });

  test("set it up and send a list to a to-do list", async ({ page, app }) => {
    const id = await write(app);
    await page.goto(`/recipes/${id}/shopping`);
    await expect(page.getByRole("button", { name: "Send to Home Assistant" })).toHaveCount(0);
    await more(page, "Settings");
    await page.getByLabel("To-do list or script").fill("todo.shopping");
    await page.getByLabel("Home Assistant's address").fill(app.homeAssistant.address);
    await page.locator("#shopping-list").getByRole("button", { name: "Save" }).click();
    await expect(page.locator("#shopping-list").getByText("Saved", { exact: true })).toBeVisible();

    await page.goto(`/recipes/${id}/shopping`);
    await items(page).filter({ hasText: "beef" }).click();
    await page.getByRole("button", { name: "Send to Home Assistant" }).click();
    await expect(page.locator("#shopping-status")).toHaveText("Sent 3 items to Home Assistant.");
    expect(app.homeAssistant.calls).toEqual([
      { action: "todo/add_item", data: { entity_id: "todo.shopping", item: "flour", description: "300 g" } },
      { action: "todo/add_item", data: { entity_id: "todo.shopping", item: "butter", description: "150 g" } },
      { action: "todo/add_item", data: { entity_id: "todo.shopping", item: "2 eggs" } },
    ]);
  });

  test("a script gets the whole list", async ({ page, app }) => {
    await app.set({ shopping_list: "script.shopping", ha_url: app.homeAssistant.address });
    const id = await app.write({ title: "Dough", ingredients: ["300 g flour", "100 g butter"] });
    await page.goto(`/recipes/${id}/shopping?times=2`);
    await page.getByRole("button", { name: "Send to Home Assistant" }).click();
    await expect(page.locator("#shopping-status")).toHaveText("Sent 2 items to Home Assistant.");
    expect(app.homeAssistant.calls).toEqual([{ action: "script/shopping", data: {
      items: [{ name: "flour", quantity: "600 g", text: "600 g flour" }, { name: "butter", quantity: "200 g", text: "200 g butter" }],
      recipe: "Dough", url: `http://dogear.local/recipes/${id}`,
    } }]);
  });

  test("what can go wrong", async ({ page, app }) => {
    await app.set({ shopping_list: "todo.shopping", ha_url: app.homeAssistant.address });
    const id = await write(app);
    await page.goto(`/recipes/${id}/shopping`);
    const send = page.getByRole("button", { name: "Send to Home Assistant" }), status = page.locator("#shopping-status");
    app.homeAssistant.refuse = { status: 400, after: 2 };
    await send.click();
    await expect(status).toHaveText("Home Assistant didn't accept the list. Check that todo.shopping exists. 2 items went through before that.");
    app.homeAssistant.refuse = { status: 401 };
    await send.click();
    await expect(status).toHaveText("Home Assistant refused Dogear's token.");
    app.homeAssistant.refuse = { status: 500 };
    await send.click();
    await expect(status).toHaveText("Home Assistant couldn't run todo.shopping. Its log says why.");
    await app.homeAssistant.stop();
    await send.click();
    await expect(status).toHaveText("Couldn't reach Home Assistant.");
    for (const text of ["flour", "butter", "eggs", "beef"]) await items(page).filter({ hasText: text }).click();
    await send.click();
    await expect(status).toHaveText("Nothing is ticked.");
  });

  test("the recipe changes while the list is open", async ({ page, app }) => {
    await app.set({ shopping_list: "todo.shopping", ha_url: app.homeAssistant.address });
    const id = await app.write({ title: "Dough", ingredients: ["300 g flour"] });
    await page.goto(`/recipes/${id}/shopping`);
    const revision = (await app.send("GET", `/recipes/${id}/edit`)).text.match(/name="revision" value="(\d+)"/)?.[1] ?? "";
    await app.send("POST", `/recipes/${id}`, [["title", "Dough"], ["revision", revision], ["row_kind", "ingredient"], ["row_id", ""], ["row_text", "500 g sugar"]]);
    const send = page.getByRole("button", { name: "Send to Home Assistant" });
    await send.click();
    await expect(page.locator("#shopping-status")).toContainText("The list has changed since you opened it.");
    await expectList(items(page), "500 g sugar");
    expect(app.homeAssistant.calls).toEqual([]);
    await send.click();
    await expect(page.locator("#shopping-status")).toHaveText("Sent 1 item to Home Assistant.");
    expect(app.homeAssistant.calls).toHaveLength(1);
  });
});
