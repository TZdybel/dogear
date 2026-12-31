import { rmSync, truncateSync, writeFileSync } from "node:fs";
import path from "node:path";
import { expectList, Form, ingredients } from "../support/pages.ts";
import { pasta, post, waiting } from "../support/samples.ts";
import { expect, film, Gate, noRecipe, test } from "../support/test.ts";
import { copy } from "../support/zip.ts";

const id = "7300000000000000001";
/** The words with which every question about a video begins. */
const video = "This is a video.";

test("the video tells what the description lacks @desktop", async ({ page, app }) => {
  app.posts.put(id, { description: pasta.text, video: true });
  const gate = new Gate();
  app.gemini.read("garlic pasta", pasta.answer);
  app.gemini.watch("garlic pasta", pasta.watched, gate);
  await page.goto("/add");
  await page.getByLabel("Paste a link").fill(post.tiktok);
  await page.getByRole("button", { name: "Import" }).click();
  await gate.arrived;
  await expect(page.locator(".scene-watching.scene-run")).toBeVisible();
  await expect(page.getByText("Watching the video…")).toBeVisible();
  expect([...app.gemini.videos.values()]).toEqual([2000]); // it arrived whole
  gate.open();
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await expect(page.locator(".link")).toContainText("2 values from the video. 1 guessed value.");
  await expect.poll(() => app.gemini.videos.size).toBe(0); // the copy at Google is gone
  await page.getByRole("link", { name: "Review", exact: true }).click();
  const form = new Form(page);
  await form.expectLines("200 g pasta", "50 g butter", "3 cloves garlic");
  await expect(form.lines.nth(0)).not.toHaveClass(/unchecked/);
  await expect(form.lines.nth(1)).toHaveClass(/unchecked video/);
  await expect(form.lines.nth(1).locator(".quote")).toHaveText("fifty grams of butter");
  await expect(form.lines.nth(2)).toHaveClass(/unchecked guessed/);
  await form.save();
  // Nobody has confirmed these, so the recipe goes on saying so.
  await expectList(ingredients(page), "200 g pasta", "50 g butter (from the video, check) fifty grams of butter", "~3 cloves garlic (guessed)");
  await expect(page.locator(".steps li").first()).toContainText("(from the video, check)");
  await expect(page.locator("#nutrition-section")).toContainText("Some amounts are guessed or come from the video.");
});

test("no recipe in the video either", async ({ page, app }) => {
  app.posts.put(id, { description: "My cat 🐈", video: true });
  app.gemini.read("My cat", noRecipe);
  app.gemini.watch("My cat", noRecipe);
  await page.goto("/add");
  await page.getByLabel("Paste a link").fill(post.tiktok);
  await page.getByRole("button", { name: "Import" }).click();
  await expect(page.getByText("There is no recipe, neither in the description nor in the video.")).toBeVisible();
});

test("without the video, the description is still worth a look", async ({ page, app }) => {
  app.posts.put(id, { description: pasta.text }); // a post with pictures
  app.gemini.read("garlic pasta", pasta.answer);
  await page.goto("/add");
  await page.getByLabel("Paste a link").fill(post.tiktok);
  await page.getByRole("button", { name: "Import" }).click();
  await expect(page.getByText("The video was not checked. This post has no video.")).toBeVisible();
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await expect(page.locator("#says")).toContainText("Missing: some amounts (butter), steps.");
  await page.goto("/review");
  app.posts.put(id, { description: pasta.text, video: true });
  app.gemini.watch("garlic pasta", pasta.watched);
  await page.getByRole("button", { name: "Try the video again" }).click();
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await expect(page.locator(".link")).toContainText("2 values from the video.");
});

test("posts that wait for their video, one and all", async ({ page, app }) => {
  await app.sendFile("/settings/copy", "copy", copy({ to_review: [waiting(1), waiting(2), waiting(3)] }));
  for (const n of [1, 2, 3]) {
    app.posts.put(`730000000000000000${n}`, { description: "", video: true });
    app.gemini.watch(`Pasta number ${n}`, pasta.watched);
  }
  await page.goto("/review");
  await expect(page.getByText("Waits for the video.").first()).toBeVisible();
  await expect(page.locator(".link").first()).toContainText("The description is not the whole recipe. Missing: steps.");
  await expect(page.getByText("Waiting for their video: 3.")).toBeVisible();
  await page.locator("#import-2").getByRole("button", { name: "Watch the video" }).click();
  await expect(page.locator("#import-2")).toContainText("Ready to review.");
  await page.reload();
  await page.getByRole("button", { name: "Watch all" }).click();
  await expect(page.getByText("Ready to review.")).toHaveCount(3);
  await expect(page.getByText("Waiting for their video")).toHaveCount(0);
});

test("upload a video of one's own", async ({ page, app }) => {
  app.gemini.watch(video, pasta.watched);
  await page.goto("/add");
  await page.locator("input[type=file]").setInputFiles({ name: "my film.mov", mimeType: "video/quicktime", buffer: film(300_000) });
  await expect(page.getByText("Saved. You can close Dogear, the import goes on.")).toBeVisible();
  await expect(page.getByText("Uploaded video")).toBeVisible();
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await expect(new Form(page).title).toHaveValue("Garlic pasta");
});

test("upload the video of a link that can't be read", async ({ page, app }) => {
  app.posts.fail(id, "ERROR: This account is private");
  app.gemini.watch(video, pasta.watched);
  await page.goto("/add");
  await page.getByLabel("Paste a link").fill(post.tiktok);
  await page.getByRole("button", { name: "Import" }).click();
  await page.getByRole("link", { name: "Upload a video" }).click();
  await expect(page.getByText("Save the video on your phone")).toBeVisible();
  await page.locator("input[type=file]").setInputFiles({ name: "film.mp4", mimeType: "video/mp4", buffer: film() });
  await page.getByRole("link", { name: "Review", exact: true }).click();
  await expect(page.getByLabel("Source link")).toHaveValue(post.tiktok); // the link is kept
});

test("the progress of an upload, and stop", async ({ page, app }, info) => {
  const file = info.outputPath("long.mp4");
  writeFileSync(file, film(60_000_000));
  await page.goto("/add");
  app.proxy.gate = new Gate();
  await page.locator("input[type=file]").setInputFiles(file);
  await expect(page.locator(".upload-state")).toContainText("Sending…");
  await expect(page.locator(".upload progress")).toBeVisible();
  // The browser asks before someone leaves by mistake.
  const asked = page.waitForEvent("dialog");
  void page.getByRole("link", { name: "To review" }).click().catch(() => { /* it stays */ });
  const dialog = await asked;
  expect(dialog.type()).toBe("beforeunload");
  await dialog.dismiss();
  await expect(page).toHaveURL("/add");
  await page.locator(".upload-state").getByRole("button", { name: "Cancel" }).click();
  await expect(page.locator(".upload-state")).toBeHidden();
  app.proxy.gate = undefined;
  await page.goto("/review"); // the browser doesn't ask before it leaves
  await expect(page.getByText("Nothing here yet.")).toBeVisible();
  rmSync(file);
});

test("files that are no videos, or too large", async ({ page, allowed }, info) => {
  allowed.push(/415/);
  await page.goto("/add");
  const field = page.locator("input[type=file]");
  await field.setInputFiles(path.join(import.meta.dirname, "../package.json"));
  await expect(page.locator("#toast")).toHaveText("This file is not a video that Dogear knows. Upload MP4, MOV, WebM or 3GP.");
  const large = info.outputPath("large.mp4");
  writeFileSync(large, film());
  truncateSync(large, 200 * 1024 * 1024 + 1); // it takes no space on the disk
  await field.setInputFiles(large);
  await expect(page.locator("#toast")).toHaveText("The video is too large. Dogear takes 200 MB at most.");
  rmSync(large);
});

test("Dogear stops during an upload", async ({ page, app, allowed }) => {
  allowed.push(/Failed to load|network|connection/i);
  await page.goto("/add");
  await app.stop();
  await page.locator("input[type=file]").setInputFiles({ name: "film.mp4", mimeType: "video/mp4", buffer: film() });
  await expect(page.locator("#toast")).toHaveText("Sending the video failed. Try again.");
  await expect(page.getByText("Upload a video")).toBeVisible();
});

