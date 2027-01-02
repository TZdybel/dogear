// Going back leads one level up, as in other apps on a phone, and never to a page that
// people have left. The arrow on a page and the button of the phone do the same.
import { Form, more, photo } from "../support/pages.ts";
import { post, soup } from "../support/samples.ts";
import { type Dogear, expect, test } from "../support/test.ts";
import type { Page } from "@playwright/test";

const title = (page: Page) => page.getByRole("heading", { level: 1 });
const tab = (page: Page, name: string) => page.locator(".nav").getByRole("link", { name }).click();

/** Goes back in each of the two ways. A page of its own for both, so nothing is left from the first. */
const ways: [string, (page: Page) => Promise<unknown>][] = [
  ["the arrow", (page) => page.getByRole("link", { name: "Back", exact: true }).click()],
  ["the phone", (page) => page.goBack()],
];

/** The cookbook is the last page: going back from there leaves Dogear. */
async function first(page: Page) {
  await expect(page).toHaveURL(/\/(\?q=\w+)?$/);
  await expect(page.locator("#results")).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL("about:blank");
}

const write = (app: Dogear) => app.write({ title: "Cake", servings: 2, ingredients: ["100 g flour", "2 eggs"], steps: ["Mix.", "Bake for 20 minutes."] });

async function openCake(page: Page) {
  await page.locator(".card", { hasText: "Cake" }).getByRole("link").click();
  await expect(title(page)).toHaveText("Cake");
}

for (const [name, back] of ways) {
  test.describe(name, () => {
    test("from a recipe after its shopping list @desktop", async ({ page, app }) => {
      const id = await write(app);
      await page.goto("/");
      await openCake(page);
      await page.getByRole("link", { name: "More servings" }).click();
      await expect(page).toHaveURL(`/recipes/${id}?servings=3`);
      for (let n = 0; n < 2; n++) {
        await page.getByRole("link", { name: "Add to shopping list" }).click();
        await expect(page.locator(".shop-items")).toContainText("3 eggs");
        await back(page);
        await expect(page).toHaveURL(`/recipes/${id}?servings=3`);
        await expect(page.locator("#cook-ingredients")).toContainText("3 eggs");
      }
      await back(page);
      await first(page);
    });

    test("from a recipe after it was changed", async ({ page, app }) => {
      const id = await write(app);
      await page.goto("/");
      await openCake(page);
      const form = new Form(page);
      await page.getByRole("link", { name: "Edit" }).click();
      await page.locator(".actions").getByRole("link", { name: "Cancel" }).click();
      await expect(page).toHaveURL(`/recipes/${id}`);
      for (const text of ["Apple Cake", "Plum Cake"]) {
        await page.getByRole("link", { name: "Edit" }).click();
        await form.title.fill(text);
        await form.save();
        await expect(title(page)).toHaveText(text);
      }
      await back(page);
      await expect(page.locator(".card strong")).toHaveText(["Plum Cake"]);
      await first(page);
    });

    test("from a new recipe", async ({ page }) => {
      await page.goto("/");
      await tab(page, "Add a recipe");
      await page.getByRole("link", { name: "Write it by hand" }).click();
      const form = new Form(page);
      await form.title.fill("Bread");
      await form.save();
      await back(page);
      await expect(page.locator(".card strong")).toHaveText(["Bread"]);
      await first(page);
    });

    test("from a recipe that was refused first", async ({ page, allowed }) => {
      allowed.push(/422/);
      await page.goto("/");
      await tab(page, "Add a recipe");
      await page.getByRole("link", { name: "Write it by hand" }).click();
      const form = new Form(page);
      await form.title.fill("   ");
      await form.saveButton.click();
      await expect(page.getByRole("alert")).toContainText("Give the recipe a name.");
      await form.title.fill("Bread");
      await form.save();
      await back(page);
      await first(page);
    });

    test("from a draft, and from the recipe that it became", async ({ page, app }) => {
      app.gemini.read("Tomato soup", soup.answer);
      await page.goto("/");
      await tab(page, "Add a recipe");
      await page.getByLabel("Paste a link or the text of a recipe").fill(soup.text);
      await page.getByRole("button", { name: "Import" }).click();
      await page.getByRole("link", { name: "Review", exact: true }).click();
      await expect(title(page)).toHaveText("Review the draft");
      await page.goBack();
      await expect(page).toHaveURL("/review");
      await page.getByRole("link", { name: "Review", exact: true }).click();
      await new Form(page).save();
      await back(page);
      await expect(page).toHaveURL(/\/review$/);
      await back(page);
      await expect(page.locator(".card strong")).toHaveText(["Tomato soup"]);
      await first(page);
    });

    test("from the settings after several changes", async ({ page, app }) => {
      await page.goto("/");
      await more(page, "Settings");
      for (const [part, choice] of [["#units", "Imperial"], ["#units", "Metric"], ["#units", "Imperial"]]) {
        await page.locator(part).getByText(choice, { exact: true }).click();
        await expect(page.locator(part).getByText("Saved", { exact: true })).toBeVisible();
      }
      await page.getByText("Dango", { exact: true }).click();
      await expect(page.locator(".logo img")).toHaveAttribute("src", /dango/);
      await back(page);
      await first(page);
      expect((await app.send("GET", "/settings")).text).toMatch(/value="imperial" checked/);
    });

    test("from settings that were refused", async ({ page, allowed }) => {
      allowed.push(/422/);
      await page.goto("/");
      await more(page, "Settings");
      await page.getByLabel("Gemini model").fill("no such/model");
      await page.locator("#imports").getByRole("button", { name: "Save" }).click();
      await expect(page.locator("#imports")).toContainText("This can't be the name of a model.");
      await expect(page.getByLabel("Gemini model")).toHaveValue("no such/model");
      await page.getByLabel("Gemini model").fill("");
      await page.locator("#imports").getByRole("button", { name: "Save" }).click();
      await expect(page.locator("#imports").getByText("Saved", { exact: true })).toBeVisible();
      await back(page);
      await first(page);
    });

    test("from page to page with the bar", async ({ page }) => {
      await page.goto("/");
      await tab(page, "Add a recipe");
      await tab(page, "To review");
      await more(page, "Trash");
      await more(page, "Settings");
      await tab(page, "Add a recipe");
      await page.getByRole("link", { name: "Recipe from photos" }).click();
      await expect(page).toHaveURL("/photos");
      await back(page);
      await expect(page).toHaveURL("/add");
      await back(page);
      await first(page);
    });

    test.describe("without a key", () => {
      test.use({ setup: { key: false } });
      test("from the list of links after several taps on it", async ({ page, app }) => {
        await page.goto("/");
        await tab(page, "To review");
        await app.send("POST", "/share", [["text", "https://recipes.example/a"]]);
        await app.send("POST", "/share", [["text", "https://recipes.example/b"]]);
        await page.reload();
        for (const left of [1, 0]) {
          await page.locator(".link").first().getByRole("button", { name: "Remove" }).click();
          await expect(page.getByText("Removed from the list.")).toBeVisible();
          await expect(page.locator(".link")).toHaveCount(left);
        }
        await back(page);
        await first(page);
      });
    });

    test("from a restored recipe to the trash", async ({ page, app }) => {
      await write(app);
      await page.goto("/");
      await openCake(page);
      await page.getByRole("button", { name: "Move to trash" }).click();
      await expect(page.getByText("Recipe moved to the trash.")).toBeVisible();
      await more(page, "Trash");
      await page.getByRole("button", { name: "Restore" }).click();
      await expect(page.getByText("Recipe restored.")).toBeVisible();
      await back(page);
      await expect(page.getByText("The trash is empty.")).toBeVisible();
      await back(page);
      await first(page);
    });

    test("from the recipe of a timer", async ({ page, app }) => {
      await write(app);
      await app.write({ title: "Salad", steps: ["Wash it."] });
      await page.goto("/");
      await openCake(page);
      await page.getByRole("button", { name: "Cook", exact: true }).click();
      await page.getByRole("button", { name: "Next" }).click();
      await page.getByRole("button", { name: "Timer 20 min" }).click();
      await page.getByRole("button", { name: "Leave cooking mode" }).click();
      const timer = page.getByRole("region", { name: "Timers" }).getByRole("link");
      await page.getByRole("link", { name: "Edit" }).click();
      await timer.click(); // from a page above the recipe
      await expect(page.getByText("Step 2 of 2")).toBeVisible();
      await page.getByRole("button", { name: "Leave cooking mode" }).click();
      await back(page);
      await page.getByText("Salad").click();
      await timer.click();
      await expect(page.getByText("Step 2 of 2")).toBeVisible();
      await page.getByRole("button", { name: "Leave cooking mode" }).click();
      await back(page);
      await first(page);
    });
  });
}

test("a search from another page is the cookbook", async ({ page, app }) => {
  await write(app);
  await page.goto("/");
  await openCake(page);
  await page.getByRole("searchbox").fill("cake");
  await page.getByRole("searchbox").press("Enter");
  await expect(page).toHaveURL("/?q=cake");
  await openCake(page);
  await page.goBack();
  await expect(page.getByRole("searchbox")).toHaveValue("cake");
  await first(page);
});

test.describe("with Home Assistant", () => {
  test.use({ setup: { env: { DOGEAR_HA_TOKEN: "e2e-not-a-real-token-9876543210" } } });
  test("the list for a changed recipe takes the place of the old one", async ({ page, app }) => {
    await app.set({ shopping_list: "todo.shopping", ha_url: app.homeAssistant.address });
    const id = await write(app);
    await page.goto("/");
    await openCake(page);
    await page.getByRole("link", { name: "Add to shopping list" }).click();
    await expect(page).toHaveURL(`/recipes/${id}/shopping`);
    const revision = (await app.send("GET", `/recipes/${id}/edit`)).text.match(/name="revision" value="(\d+)"/)?.[1] ?? "";
    await app.send("POST", `/recipes/${id}`, [["title", "Cake"], ["revision", revision], ["row_kind", "ingredient"], ["row_id", ""], ["row_text", "500 g sugar"]]);
    await page.getByRole("button", { name: "Send to Home Assistant" }).click();
    await expect(page.locator("#shopping-status")).toContainText("The list has changed since you opened it.");
    await page.goBack();
    await expect(page).toHaveURL(`/recipes/${id}`);
    await page.goBack();
    await first(page);
  });
});

/** As Android does it: the form is sent as a page of the app. */
async function share(page: Page, text: string) {
  await page.evaluate((words) => {
    const form = document.createElement("form"), field = document.createElement("input");
    Object.assign(form, { method: "post", action: "/share" });
    Object.assign(field, { name: "text", value: words });
    form.append(field);
    document.body.append(form);
    form.submit();
  }, text);
  await expect(page.getByText("Saved. You can close Dogear, the import goes on.")).toBeVisible();
}

test.describe("something was shared", () => {
  test.use({ setup: { key: false } });

  test("into an open Dogear @chromium-only", async ({ page, app }) => {
    await write(app);
    await page.goto("/");
    await openCake(page);
    await share(page, post.tiktok);
    await expect(page).toHaveURL("/review");
    await page.goBack();
    await first(page);
  });

  test("and nothing was open: the arrow leads to the cookbook, the phone out of Dogear", async ({ page }) => {
    await page.goto("/review");
    await page.goBack();
    await expect(page).toHaveURL("about:blank");
    await page.goto("/review");
    await page.getByRole("link", { name: "Back", exact: true }).click();
    await first(page);
  });
});

// Phones keep pages in memory, which the browsers of these tests don't do.
test("a page from the memory of the browser is not an old one", async ({ page, app }) => {
  await page.goto("/");
  await expect(page.getByText("Your cookbook is empty", { exact: false })).toBeVisible();
  const shown = () => page.evaluate(() => { dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true })); });
  await write(app);
  await shown();
  await expect(page.locator(".card")).toHaveCount(0); // nothing was saved in this tab, so it stays as it is
  await page.evaluate(() => sessionStorage.setItem("dogear.changed", "1"));
  await shown();
  await expect(page.locator(".card")).toHaveCount(1);
});

test("photos and their list", async ({ page, app }) => {
  app.gemini.copy(1, soup.text);
  app.gemini.read("Tomato soup", soup.answer);
  await page.goto("/");
  await tab(page, "Add a recipe");
  await page.getByRole("link", { name: "Recipe from photos" }).click();
  await page.locator("#photo-button").click();
  await page.locator("#photo-sources").getByLabel("Choose from photos").setInputFiles(photo("jpg"));
  await page.getByRole("button", { name: "Import the recipe" }).click();
  await expect(page).toHaveURL("/review");
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await page.goBack();
  await first(page);
});
