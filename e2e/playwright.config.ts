import { defineConfig, devices } from "@playwright/test";
import type { Options } from "./support/test.ts";

const launchOptions = { args: [
  // ignoreHTTPSErrors doesn't count for service workers.
  "--ignore-certificate-errors",
  // For coverage.ts: a page that is left stays in the same process, which knows what ran.
  ...(process.env.DOGEAR_E2E_COVER ? ["--process-per-site"] : []),
] };

// How the tests work is in README.md.
export default defineConfig<Options>({
  testDir: "tests",
  globalSetup: "./support/build.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  workers: process.env.CI ? "100%" : "60%",
  reporter: process.env.CI ? [["github"], ["list"], ["html", { open: "never" }]] : [["dot"]],
  // On GitHub everything can take longer, above all yt-dlp, which gives way to the rest.
  timeout: process.env.CI ? 90_000 : 40_000,
  expect: { timeout: process.env.CI ? 25_000 : 10_000 }, // the list of links loads itself again every 5 seconds
  use: {
    ignoreHTTPSErrors: true,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    actionTimeout: process.env.CI ? 25_000 : 10_000,
    timezoneId: "Europe/Warsaw",
  },
  projects: [
    { name: "pixel", use: { ...devices["Pixel 7"], launchOptions } },
    { name: "iphone", use: { ...devices["iPhone 15"] }, grepInvert: /@chromium-only/ },
    { name: "desktop", use: { ...devices["Desktop Chrome"], launchOptions }, grep: /@desktop/ },
  ],
});
