# End-to-end tests

These tests use Dogear like a person does: they open it in a real browser, tap, type and
look at what comes. They run on an Android phone (Chromium), on an iPhone (WebKit, the
engine of Safari) and, for what is different there, on a computer.

They need no internet, no key and no yt-dlp. You need Go, `openssl` and
[Node](https://nodejs.org) 26 or newer.

```sh
cd e2e
npm ci
npx playwright install chromium webkit   # once, and after an update of Playwright

npx playwright test                      # all of them
npx playwright test recipe               # one file
npx playwright test -g "two people"      # by the name of a test
npx playwright test --project=iphone     # one device: pixel, iphone or desktop
npm run check                            # the types, as in CI
npm run coverage                         # what of the server, app.js and back.js no test reaches
```

If a test fails, it says where `trace.zip` is. `npx playwright show-trace <file>` shows
every step with the page as it was. Dogear's log is attached to the test.

GitHub runs them before each release and not for each change. By hand:
`gh workflow run e2e.yml --ref <branch>`.

## How they work

Every test has a Dogear of its own, with an empty data folder. So tests can't disturb each
other, and many run at the same time.

- `support/build.ts` builds the program once, with the build tag `e2e`.
- `support/dogear.ts` starts and stops it. `write`, `set`, `send` and `sendFile` prepare
  data without the browser.
- `support/proxy.ts` is the way from the browser to Dogear. It gives it the name
  `dogear.local` over plain HTTP, or `dogear.test` over HTTPS. At `localhost` browsers
  allow more than on a phone at home. All other addresses are refused.
- `support/gemini.ts`, `posts.ts` (instead of yt-dlp), `web.ts` (websites) and
  `homeassistant.ts` are made up. They run inside the test, so the test decides what they
  answer, and when: a `Gate` holds an answer until the test has looked at the page.
- `support/test.ts` puts this together as `app`, and checks after **every** test that
  - the browser's console and Dogear's log have no errors, and the log has no key
  - nothing asked for an address or an answer that the test has not prepared
  - every prepared answer was used
  - no page is wider than the screen, and nothing is on it twice

## Write a test

```ts
import { expectList, ingredients } from "../support/pages.ts";
import { expect, test } from "../support/test.ts";

test("more servings", async ({ page, app }) => {
  const id = await app.write({ title: "Pancakes", servings: 2, ingredients: ["200 g flour"] });
  await page.goto(`/recipes/${id}`);
  await page.getByRole("link", { name: "More servings" }).click();
  await expectList(ingredients(page), "300 g flour");
});
```

- Look for what people see: names of buttons and texts, not classes.
- After a tap that saves something, wait for the page that says so before you open
  another one. Otherwise the browser may drop the request.
- Never wait for a time. `expect` waits until the page is as it should be.
- `test.use({ setup: { https: true, key: false, language: "pl", units: "" } })` starts
  Dogear in another way. Without it, it is in English, with metric units and a key.
- An error that a test causes on purpose goes into `allowed`: `allowed.push(/422/)`.
- `@desktop` in the name runs a test on the computer too, `@chromium-only` not on the
  iPhone.
- Recipes, links and names are made up. Never use a real post, a real key or someone's
  recipe.

These tests can't show how the app is installed, the real share menu, the Shortcut on an
iPhone, the keyboard on the screen, or whether the real AI reads a recipe well.
