import { existsSync } from "node:fs";
import path from "node:path";
import { expectList, ingredients } from "../support/pages.ts";
import { pasta, soup } from "../support/samples.ts";
import { expect, film, Gate, test } from "../support/test.ts";

test("an import goes on after a restart", async ({ page, app, allowed }) => {
  allowed.push(/Failed to load|network|connection/i); // the open page asks for the list meanwhile
  const gate = new Gate();
  app.gemini.read("Tomato soup", soup.answer, gate);
  await app.send("POST", "/links", [["link", soup.text]]);
  await gate.arrived;
  await page.goto("/review");
  await expect(page.getByText("Reading the recipe…")).toBeVisible();
  await app.stop();
  app.gemini.read("Tomato soup", soup.answer);
  await app.start();
  await expect(page.getByText("Ready to review.")).toBeVisible(); // the open page finds out by itself
});

test("an uploaded video is still there after a restart", async ({ page, app }) => {
  const gate = new Gate();
  app.gemini.watch("This is a video.", pasta.watched, gate);
  await app.sendFile("/videos", "video", film(5000));
  await gate.arrived;
  await app.stop();
  app.gemini.watch("This is a video.", pasta.watched);
  await app.start();
  await page.goto("/review");
  await expect(page.getByText("Ready to review.")).toBeVisible();
});

test("recipes and settings are still there", async ({ page, app }) => {
  const id = await app.write({ title: "Soup", servings: 2, ingredients: ["1 cup milk"], rating: 7 });
  await app.set({ units: "imperial", language: "pl" });
  await app.stop();
  await app.start();
  await page.goto(`/recipes/${id}`);
  await expect(page.locator("html")).toHaveAttribute("lang", "pl");
  await expectList(ingredients(page), "8 fl oz milk (1 cup)");
  await expect(page.locator("#dog-ear")).toHaveText("7");
  for (const name of ["dogear.db", "snapshots", "pictures"]) expect(existsSync(path.join(app.folder, "data", name))).toBe(true);
});
