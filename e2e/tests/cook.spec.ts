// Cooking mode: one step at a time, and timers. The time is made up, so nobody waits.
import { expectList, read } from "../support/pages.ts";
import { expect, test } from "../support/test.ts";
import type { Page } from "@playwright/test";

const stew = {
  title: "Stew", servings: 2, ingredients: ["Base:", "200 g carrots", "1 tsp pepper", "salt to taste"],
  steps: ["Cut 200 g of carrots.", "Simmer for 20 minutes, then rest for 5 to 10 minutes.", "Bake at 180°C for 1 hour and 15 minutes.", "Chill for 2 days and serve."],
};

const cook = (page: Page) => page.getByRole("dialog");
const step = (page: Page) => page.locator("#cook-step");
const timers = (page: Page) => page.getByRole("region", { name: "Timers" });
const button = (page: Page, name: string) => cook(page).getByRole("button", { name, exact: true });

/** What sounds: every beep is four tones. */
async function tones(page: Page) {
  await page.addInitScript(() => {
    const start = OscillatorNode.prototype.start;
    Object.assign(window, { tones: 0 });
    OscillatorNode.prototype.start = function (when) {
      (window as unknown as { tones: number }).tones++;
      start.call(this, when);
    };
  });
  return () => page.evaluate(() => (window as unknown as { tones: number }).tones);
}

test("go through the steps @desktop", async ({ page, app }) => {
  const id = await app.write(stew);
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Cook", exact: true }).click();
  await expect(cook(page)).toBeVisible();
  await expect(page.getByText("Step 1 of 4")).toBeVisible();
  await expect(step(page)).toHaveText("Cut 200 g of carrots.");
  await expect(button(page, "Previous step")).toBeDisabled();
  await button(page, "Next").click();
  await expect(step(page)).toContainText("Simmer for 20 minutes");
  await button(page, "Previous step").click();
  await expect(step(page)).toContainText("Cut 200 g");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect(page.getByText("Step 3 of 4")).toBeVisible();

  // Leaving keeps the place.
  await button(page, "Leave cooking mode").click();
  await expect(cook(page)).toBeHidden();
  await expect(page).toHaveURL(`/recipes/${id}`);
  await page.reload();
  await page.getByRole("button", { name: "Back to step 3" }).click();
  await expect(page.getByText("Step 3 of 4")).toBeVisible();
  // A phone that closed the page in the meantime opens the same step again.
  await page.reload();
  await expect(page.getByText("Step 3 of 4")).toBeVisible();
  // Escape is what the back button of Android does.
  await page.keyboard.press("Escape");
  await expect(cook(page)).toBeHidden();

  await page.getByRole("button", { name: "Back to step 3" }).click();
  await button(page, "Next").click();
  await expect(page.getByText("Step 4 of 4")).toBeVisible();
  await expect(async () => { // a double tap on "Next" doesn't end it
    await button(page, "Done").click({ timeout: 500 });
    await expect(cook(page)).toBeHidden({ timeout: 300 });
  }).toPass();
  await expect(page.getByRole("button", { name: "Cook", exact: true })).toBeVisible();
});

test("the ingredients have the servings of the page", async ({ page, app }) => {
  const id = await app.write(stew);
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Cook", exact: true }).click();
  await expect(step(page)).not.toContainText("Amounts in the steps");
  await button(page, "Leave cooking mode").click();
  await page.getByRole("link", { name: "More servings" }).click();
  await expect(page.locator("output")).toHaveText("3 servings");
  await page.getByRole("button", { name: "Cook", exact: true }).click();
  await expect(step(page)).toContainText("Amounts in the steps are for 2 servings.");
  await button(page, "Ingredients").click();
  const list = page.locator("#cook-list");
  await expect(list.getByRole("heading", { level: 2 })).toHaveText("Ingredients · 3 servings");
  await expect(list.getByRole("heading", { level: 3 })).toHaveText("Base");
  await expectList(list.locator("li"), "300 g carrots", "1½ tsp pepper", "salt to taste");
  await button(page, "Back to the step").click();
  await expect(list).toBeHidden();
  await button(page, "Next").click(); // here the only numbers are times
  await expect(step(page)).toContainText("Simmer");
  await expect(step(page)).not.toContainText("Amounts in the steps");
});

test("timers run, ring and stop", async ({ page, app }) => {
  const heard = await tones(page);
  await page.clock.install();
  const id = await app.write(stew);
  await page.goto(`/recipes/${id}#cook=2`);
  // Of "5 to 10 minutes" it is the shorter time.
  expect(await read(page.locator("#cook-timers button"))).toEqual(["20 min", "5 min"]);
  await button(page, "Timer 20 min").click();
  await expect(page.locator(".timer-runs")).toContainText(/20:00|19:59/);
  await page.clock.runFor(60_000);
  await expect(page.locator(".timer-runs")).toContainText(/19:0|18:59/);
  await button(page, "+5 min").click();
  await expect(page.locator(".timer-runs")).toContainText(/24:0|23:59/);
  await button(page, "Timer 5 min").click();
  await expect(page.locator(".timer-runs")).toHaveCount(2);

  // On another step both stand above it, and a tap leads back.
  await button(page, "Next").click();
  await expect(timers(page).locator(".timer-chip")).toHaveCount(2);
  await expect(button(page, "Timer 1 h 15 min")).toBeVisible(); // and none for 180°C
  await button(page, "Next").click();
  await expect(page.locator("#cook-timers button")).toHaveCount(0); // nobody waits two days
  await timers(page).getByRole("link", { name: /^Step 2 5:0|^Step 2 4:/ }).click();
  await expect(page.getByText("Step 2 of 4")).toBeVisible();
  await button(page, "Next").click();

  expect(await heard()).toBe(0);
  await page.clock.runFor(5 * 60_000);
  const ring = page.locator(".timer-ring");
  await expect(ring).toContainText("Step 2: time is up");
  await expect(ring).toContainText("5 min");
  await expect.poll(async () => { await page.clock.runFor(2000); return heard(); }).toBeGreaterThan(0);
  await ring.getByRole("button", { name: "+30 s" }).click();
  await expect(ring).toHaveCount(0);
  const before = await heard();
  await page.clock.runFor(15_000);
  expect(await heard()).toBe(before);
  await page.clock.runFor(16_000);
  await expect(ring).toContainText("just now");
  await page.clock.runFor(1000);
  await ring.getByRole("button", { name: "Stop" }).click();
  await expect(ring).toHaveCount(0);
  await expect(timers(page).locator(".timer-chip")).toHaveCount(1);

  // The other one is given up on its own step.
  await timers(page).getByRole("link").click();
  await page.clock.runFor(1000);
  await button(page, "Cancel").click();
  await expect(button(page, "Timer 20 min")).toBeVisible();
  await expect(timers(page)).toBeHidden();
});

test("one tap adds what fits the timer", async ({ page, app }) => {
  const more = { "30 seconds": "+10 s", "3 minutes": "+30 s", "10 minutes": "+1 min", "40 to 45 minutes": "+5 min", "1 hour": "+10 min", "2 hours": "+15 min" };
  const id = await app.write({ title: "Times", steps: Object.keys(more).map((time) => `Cook for ${time}.`) });
  await page.goto(`/recipes/${id}#cook=1`);
  for (const [n, text] of Object.values(more).entries()) {
    await expect(page.getByText(`Step ${n + 1} of 6`)).toBeVisible();
    await page.locator("#cook-timers button").click();
    await expect(button(page, text)).toBeVisible();
    if (n < 5) await button(page, "Next").click();
  }
  await button(page, "+15 min").click();
  await expect(page.locator(".timer-runs")).toContainText(/2:1[45]:/);
});

test("nobody stops a timer", async ({ page, app }) => {
  const heard = await tones(page);
  await page.clock.install();
  const id = await app.write(stew);
  await page.goto(`/recipes/${id}#cook=2`);
  await button(page, "Timer 5 min").click();
  await page.clock.runFor(11 * 60_000);
  await expect(page.locator(".timer-ring")).toContainText("6 min ago");
  const before = await heard();
  await page.clock.runFor(60_000);
  expect(await heard()).toBe(before); // it rings for five minutes, and the words stay
  await expect(page.locator(".timer-ring")).toContainText("7 min ago");
});

test("a timer goes on without its page", async ({ page, app }) => {
  await page.clock.install();
  const id = await app.write({ ...stew, title: "A stew with a name that is much too long for the little button of a timer" });
  await app.write({ title: "Salad", steps: ["Wash it."] });
  await page.goto(`/recipes/${id}?servings=4#cook=2`);
  await button(page, "Timer 20 min").click();
  await button(page, "Leave cooking mode").click();
  await expect(timers(page).getByRole("link")).toContainText("Step 2");
  // The phone slept in the meantime: no page was open.
  await page.goto("/");
  await page.clock.fastForward(5 * 60_000);
  await expect(timers(page).getByRole("link")).toContainText(/A stew with a name.*1[45]:/);
  await page.getByText("Salad").click();
  await page.getByRole("button", { name: "Cook", exact: true }).click();
  await expect(timers(page).getByRole("link")).toContainText("A stew with a name");
  await timers(page).getByRole("link").click();
  // Back in its step, with the same servings.
  await expect(page).toHaveURL(`/recipes/${id}?servings=4#cook=2`);
  await expect(page.locator(".timer-runs")).toContainText(/1[45]:/);
  await page.goto("/");
  await page.clock.fastForward(18 * 60_000);
  const ring = page.locator(".timer-ring");
  await expect(ring).toContainText(/Step 2: time is up.*A stew with.*20\smin.*[23]\smin ago/);
  await ring.getByRole("button", { name: "Stop" }).click();
  await expect(timers(page)).toBeHidden();
  await page.reload();
  await expect(timers(page)).toBeHidden();
});

test("a timer is the same in two windows", async ({ page, app, context }) => {
  const id = await app.write(stew);
  await page.goto(`/recipes/${id}#cook=2`);
  const other = await context.newPage();
  await other.goto("/");
  await button(page, "Timer 20 min").click();
  await expect(timers(other).getByRole("link")).toContainText("Stew");
  await expect(async () => { // a second tap right after the first is not meant for "Cancel"
    await button(page, "Cancel").click({ timeout: 500 });
    await expect(button(page, "Timer 20 min")).toBeVisible({ timeout: 300 });
  }).toPass();
  await expect(timers(other)).toBeHidden();
});

test("without HTTPS the page tells that the screen may turn off", async ({ page, app }) => {
  const id = await app.write(stew);
  await page.goto(`/recipes/${id}`);
  await page.getByRole("button", { name: "Cook", exact: true }).click();
  await expect(cook(page).getByText("The screen may turn off")).toBeVisible();
});

test("a recipe without steps has nothing to cook", async ({ page, app }) => {
  const id = await app.write({ title: "Idea", ingredients: ["1 onion"] });
  await page.goto(`/recipes/${id}#cook=1`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Idea");
  await expect(page.getByRole("button", { name: "Cook", exact: true })).toHaveCount(0);
  await expect(cook(page)).toHaveCount(0);
});
