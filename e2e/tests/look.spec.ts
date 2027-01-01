// Every page in both languages and both themes, with texts that are hard to fit.
import { readFileSync } from "node:fs";
import { photo } from "../support/pages.ts";
import { pasta, post, soup, waiting } from "../support/samples.ts";
import { expect, test, whole } from "../support/test.ts";
import { copy } from "../support/zip.ts";

const word = "Konstantynopolitańczykowianeczka";
const long = `${word} ${word}, and a very long name of a recipe that nobody ever would give to one`;

for (const language of ["en", "pl"] as const) {
  test.describe(language, () => {
    test.use({ setup: { language, units: "", env: { DOGEAR_HA_TOKEN: "e2e-not-a-real-token-9876543210" } } });
    test("every page fits and is whole @desktop", async ({ page, app, allowed }, info) => {
      test.slow();
      allowed.push(/404/);
      const cover = await app.picture(readFileSync(photo("jpg")));
      const id = await app.write({
        title: long, cover, servings: 100, prep: 5999, cook: 9999, rating: 10, categories: ["breakfast", "dinner", "soup", "salad", "snack", "dessert", "baking", "drinks"],
        ingredients: [`${long}:`, `12345 g ${word}${word}`, `200 g butter (${long})`, "2 cups flour"], steps: [`${word}${word}${word} 180°C`, "x".repeat(300), `${long} 5 min, 10 min, 15 min, 20 min. ${long} ${long}`], source: `https://www.${"long".repeat(12)}.example/${"path/".repeat(60)}`,
      });
      await app.write({ title: "Short", rating: 3 });
      const gone = await app.write({ title: long });
      await app.send("POST", `/recipes/${gone}/trash`, []);
      await app.sendFile("/settings/copy", "copy", copy({ to_review: [{ ...waiting(2), title: long }, { ...waiting(3), status: "failed", reason: "video_large" }, { ...waiting(4), source_url: `https://recipes.example/${word.repeat(8)}`, page_url: "", status: "received", stage: "", draft: undefined }] }));
      app.posts.put("7300000000000000001", { description: pasta.text, video: true });
      app.gemini.read("garlic pasta", pasta.answer);
      app.gemini.watch("garlic pasta", { ...pasta.watched, title: language === "pl" ? "Makaron" : "Pasta", steps: [] });
      app.gemini.copy(5, soup.text);
      app.gemini.read("Tomato soup", { ...soup.answer, title: language === "pl" ? "Zupa" : "Soup" });
      const one = readFileSync(photo("jpg"));
      await app.sendForm("/share", [["photos", one], ["photos", one], ["photos", one], ["photos", one], ["photos", one]]);
      await app.set({ shopping_list: "todo.shopping", ha_url: app.homeAssistant.address });
      await app.send("POST", "/share", [["text", post.tiktok]]);
      await expect.poll(async () => (await app.send("GET", "/review")).text).toMatch(/link-ready/);

      for (const theme of ["light", "dark"] as const) {
        await page.emulateMedia({ colorScheme: theme });
        for (const address of ["/", "/?q=nothing", `/recipes/${id}`, `/recipes/${id}?servings=99`, `/recipes/${id}/edit`, `/recipes/${id}/shopping`, `/recipes/${id}#cook=1`, `/recipes/${id}#cook=3`, "/recipes/new", "/add", "/photos", "/review", "/review/4", "/review/5", "/review/5/text", "/review/1/text", "/review/1/video", "/trash", "/settings", "/nothing"]) {
          await test.step(`${address}, ${theme}`, async () => {
            await page.goto(address);
            await page.evaluate(() => document.fonts.ready);
            await whole(page);
            const wrong = await page.evaluate(async (phone) => {
              const out: string[] = [];
              for (const img of document.images) {
                if (!img.getAttribute("src")) continue;
                img.loading = "eager";
                await img.decode().catch(() => out.push(`broken picture ${img.src}`));
              }
              // A text that nobody has translated shows its key.
              // biome-ignore lint/performance/useDomNodeTextContent: only what people see counts
              for (const key of document.body.innerText.match(/\b[a-z]+(_[a-z]+)+\b/g) ?? []) out.push(`key ${key}`);
              for (const e of document.querySelectorAll("a, button, input:not([type=hidden]), textarea, .pill, .cat")) {
                if (getComputedStyle(e).display === "inline") continue; // a link in a sentence
                const { width, height } = e.getBoundingClientRect();
                const seen = e.checkVisibility({ visibilityProperty: true, opacityProperty: true }) && !e.closest(".sr-only") && width > 1;
                if (seen && phone && (width < 20 || height < 24) && !(e as HTMLInputElement).type?.match(/checkbox|radio|range/)) out.push(`too small to tap: ${e.outerHTML.slice(0, 80)} ${Math.round(width)}×${Math.round(height)}`);
              }
              // Everything in the bar has its place, and the search is wide enough to type.
              const dock = document.querySelector(".dock")?.getBoundingClientRect(), search = document.querySelector("#q")?.getBoundingClientRect();
              const places = [...document.querySelectorAll(".dock .search, .nav > *")].map((e) => e.getBoundingClientRect()).filter((r) => r.width > 1);
              for (const [n, r] of places.entries()) {
                if (!dock || r.left < dock.left - 1 || r.right > dock.right + 1 || (n > 0 && r.left < places[n - 1].right - 1)) out.push(`the bar is too full at place ${n}`);
              }
              // No words fall out of their button.
              for (const words of document.querySelectorAll(".nav span, .button span, .pill span, .cat span")) {
                const inner = words.getBoundingClientRect(), outer = words.closest(".nav > *, .button, .pill, .cat")?.getBoundingClientRect();
                if (inner.width > 1 && outer && (inner.bottom > outer.bottom + 2 || inner.top < outer.top - 2 || inner.right > outer.right + 2 || inner.left < outer.left - 2)) out.push(`outside its button: ${words.textContent}`);
              }
              if (search?.width && search.width < 120) out.push(`the search is ${search.width} wide`); // a form has no bar on a phone
              return out;
            }, info.project.name !== "desktop");
            expect.soft(wrong, `${address} in ${theme}`).toEqual([]);
          });
        }
      }
    });
  });
}

test("the panels fit the screen @desktop", async ({ page, app }) => {
  const id = await app.write({ title: "Soup" });
  const shown = async (panel: string) => {
    await expect(page.locator(panel)).toBeVisible();
    await expect(page.locator(panel)).toBeInViewport({ ratio: 1 });
  };
  await page.goto("/");
  await page.getByRole("button", { name: "More" }).click();
  await shown("#more");
  await page.keyboard.press("Escape");
  await expect(page.locator("#more")).toBeHidden();
  await page.getByRole("button", { name: "Rating" }).click();
  await shown("#filters");
  await page.goto(`/recipes/${id}`);
  await page.locator("#dog-ear").click();
  await shown("#rate");
  await page.goto("/recipes/new");
  await page.locator("#cover-button").click();
  await shown("#cover-sources");
  await page.goto("/photos");
  await page.getByRole("button", { name: "Add a photo" }).click();
  await shown("#photo-sources");
});
