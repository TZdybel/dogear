import { readFileSync } from "node:fs";
import { photo } from "../support/pages.ts";
import { post, soup } from "../support/samples.ts";
import { type Dogear, expect, test } from "../support/test.ts";

/** What the share menu of Android sends. It opens the answer as a page. */
const menu = { "Sec-Fetch-Site": "none", "Sec-Fetch-Mode": "navigate" };
const share = (app: Dogear, form: Record<string, string>, ...photos: Buffer[]) => app.sendForm("/share", [...Object.entries(form), ...photos.map((p): [string, Buffer] => ["photos", p])], menu);

/** What it sent until version 1.7.0. Android keeps the old way for days after an update. */
const shareAsBefore = (app: Dogear, form: Record<string, string>) => app.send("POST", "/share", Object.entries(form), menu);

/** What the Shortcut on an iPhone sends. It shows the answer as a sentence. */
const shortcut = (app: Dogear, form: Record<string, string>, address = "/share") => app.send("POST", address, Object.entries(form));

test.describe("from Android", () => {
  test.use({ setup: { https: true, key: false } });

  test("the manifest offers what the server takes", async ({ page, app }) => {
    await page.goto("/");
    const address = await page.locator("link[rel=manifest]").getAttribute("href");
    const manifest = JSON.parse((await app.send("GET", address ?? "")).text);
    expect(manifest).toMatchObject({ id: "/", start_url: "/", scope: "/", display: "standalone", name: "Dogear" });
    expect(manifest.share_target).toEqual({ action: "/share", method: "POST", enctype: "multipart/form-data", params: { title: "title", text: "text", url: "url", files: [{ name: "photos", accept: ["image/*"] }] } });
    for (const icon of manifest.icons) expect((await app.send("GET", icon.src)).status).toBe(200);
    // Android puts the link into the text.
    const { status, headers } = await share(app, { title: "TikTok", text: `Look at this recipe! ${post.tiktok}?_t=8`, url: "" });
    expect(status).toBe(303);
    await page.goto(String(headers.location));
    await expect(page.getByText("Saved. You can close Dogear, the import goes on.")).toBeVisible();
    await expect(page.locator(".link.new")).toContainText(post.tiktok);
    const again = await shareAsBefore(app, { text: post.tiktok });
    await page.goto(String(again.headers.location));
    await expect(page.getByText("This link is already here.")).toBeVisible();
  });
});

test.describe("the service worker, for which Chrome waits before it sends a link", () => {
  test.use({ setup: { https: true, key: false } });

  test("is there after the first page, and a shared link arrives @chromium-only", async ({ page, app }) => {
    await page.goto("/");
    const worker = await page.evaluate(async () => {
      const { active, scope } = await navigator.serviceWorker.ready;
      return { address: active?.scriptURL, scope };
    });
    expect(worker).toEqual({ address: `${app.url}/sw.js`, scope: `${app.url}/` });
    // As Android does it: the form is sent as a page of the app.
    await page.evaluate((text) => {
      const form = document.createElement("form");
      Object.assign(form, { method: "post", action: "/share" });
      const field = document.createElement("input");
      Object.assign(field, { name: "text", value: text });
      form.append(field);
      document.body.append(form);
      form.submit();
    }, post.tiktok);
    await expect(page.getByText("Saved. You can close Dogear, the import goes on.")).toBeVisible();
    await expect(page.locator(".link.new")).toContainText(post.tiktok);
  });
});

test("no service worker without HTTPS", async ({ page }) => {
  const asked: string[] = [];
  page.on("request", (request) => asked.push(new URL(request.url()).pathname));
  await page.goto("/");
  await expect(page.locator(".logo")).toBeVisible();
  expect(asked).not.toContain("/sw.js");
});

test("a text instead of a link, and nothing useful", async ({ page, app }) => {
  app.gemini.read("Tomato soup", soup.answer);
  await page.goto(String((await share(app, { text: soup.text })).headers.location));
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await page.goto(String((await share(app, { text: "Hi!" })).headers.location));
  await expect(page.getByText("There is no link in what was shared.")).toBeVisible();
  await page.reload(); // the message is gone
  await expect(page.getByText("There is no link in what was shared.")).toHaveCount(0);
});

test("photos from the gallery", async ({ page, app }) => {
  app.gemini.copy(2, soup.text);
  app.gemini.read("Tomato soup", soup.answer);
  const { status, headers } = await share(app, { title: "", text: "" }, readFileSync(photo("jpg")), readFileSync(photo("heic")));
  expect(status).toBe(303);
  await page.goto(String(headers.location));
  await expect(page.getByText("Saved. You can close Dogear, the import goes on.")).toBeVisible();
  await expect(page.locator(".link-title")).toHaveText("Tomato soup");
  await expect(page.getByText("Ready to review.")).toBeVisible();
});

test("a link with a small picture is a link", async ({ page, app }) => {
  app.posts.put("7300000000000000001", { description: soup.text });
  app.gemini.read("Tomato soup", soup.answer);
  await page.goto(String((await share(app, { text: post.tiktok }, readFileSync(photo("jpg")))).headers.location));
  await expect(page.getByText("Ready to review.")).toBeVisible();
  await expect(page.locator(".link").getByRole("link", { name: "TikTok" })).toHaveAttribute("href", /7300000000000000001/);
  expect(app.gemini.photos).toEqual([]);
});

test("too many photos, and a file that is none", async ({ app }) => {
  const one = readFileSync(photo("jpg"));
  const many = await share(app, {}, one, one, one, one, one, one);
  expect([many.status, many.text]).toEqual([422, expect.stringContaining("One recipe can have 5 photos at most.")]);
  const none = await share(app, {}, one, Buffer.from("no picture"));
  expect([none.status, none.text]).toEqual([415, expect.stringContaining("This file is not a picture that Dogear can read.")]);
  expect((await app.send("GET", "/review")).text).toContain("Nothing here yet.");
});

test.describe("from an iPhone", () => {
  test.use({ setup: { key: false } });

  test("the Shortcut gets one sentence", async ({ page, app, allowed }) => {
    // Nothing is before the recipe, so the cookbook takes its place in the history. The
    // browser goes there first, and the recipe is gone.
    allowed.push(/404/);
    const { status, text, headers } = await shortcut(app, { text: post.instagram, answer: "text" });
    expect([status, text]).toEqual([200, "Saved. You will find it in Dogear under “To review”."]);
    expect(headers["content-type"]).toContain("text/plain");
    expect((await shortcut(app, { text: post.instagram, answer: "text" })).text).toBe("This link is already in Dogear, under “To review”.");
    const none = await shortcut(app, { text: "no link", answer: "text" });
    expect([none.status, none.text]).toEqual([422, "There is no link in what was shared."]);

    // Once it is a recipe, and in the trash.
    await page.goto("/review/1");
    await page.getByLabel("Name", { exact: true }).fill("Cake");
    await page.locator(".actions").getByRole("button", { name: "Save" }).click();
    await expect(page.getByText("Recipe saved.")).toBeVisible();
    expect((await shortcut(app, { text: post.instagram, answer: "text" })).text).toBe("The recipe from this link is already in your cookbook in Dogear.");
    await page.getByRole("button", { name: "Move to trash" }).click();
    await expect(page.getByText("Recipe moved to the trash.")).toBeVisible();
    expect((await shortcut(app, { text: post.instagram, answer: "text" })).text).toBe("The recipe from this link is in the trash in Dogear. You can restore it there.");
  });

  test("names of fields typed by hand, and the address without /share", async ({ page, app }) => {
    const { text } = await shortcut(app, { "Text ": "https://recipes.example/a", Answer: " Text" }, "/");
    expect(text).toBe("Saved. You will find it in Dogear under “To review”.");
    // Safari sends the text of the whole page too.
    expect((await shortcut(app, { text: `https://recipes.example/b\n${"word ".repeat(100_000)}`, answer: "text" })).status).toBe(200);
    await page.goto("/review");
    await expect(page.locator(".link")).toHaveCount(2);
  });
});

test("a form of another website is refused", async ({ page, app, allowed }) => {
  allowed.push(/403/);
  await page.route("http://evil.example/", (route) => route.fulfill({ contentType: "text/html", body: `<form method="post" action="${app.url}/links"><input name="link" value="https://evil.example/x"><button>Win!</button></form>` }));
  await page.goto("http://evil.example/");
  await page.getByRole("button", { name: "Win!" }).click();
  await expect(page.getByText("This request came from another website and was blocked.")).toBeVisible();
  await page.goto("/review");
  await expect(page.getByText("Nothing here yet.")).toBeVisible();
});
