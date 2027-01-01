// What several tests do on the pages.
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";

/** A picture: a red, a green and a blue third, 1200 × 800 pixels, with a white square in the middle. */
export const photo = (kind: "jpg" | "png" | "webp" | "heic") => path.resolve(import.meta.dirname, "../files", `photo.${kind}`);

/** The form of a recipe or a draft. */
export class Form {
  readonly page: Page;
  readonly title: Locator;
  /** The ingredients and the names of their sections. */
  readonly lines: Locator;
  readonly steps: Locator;
  constructor(page: Page) {
    this.page = page;
    this.title = page.getByLabel("Name", { exact: true });
    this.lines = page.locator("#ingredient-rows .row");
    this.steps = page.locator("#step-rows .row");
  }

  async write(what: { title?: string; lines?: string[]; steps?: string[] }) {
    if (what.title !== undefined) await this.title.fill(what.title);
    for (const line of what.lines ?? []) await this.add("Ingredient", line);
    for (const step of what.steps ?? []) await this.add("Step", step);
  }

  /** Fills the first empty line, or adds one with the button below the others. */
  async add(kind: "Ingredient" | "Section" | "Step", text: string) {
    const rows = kind === "Step" ? this.steps : this.lines;
    let at = kind === "Section" ? -1 : (await this.texts(rows)).indexOf("");
    if (at < 0) {
      at = await rows.count();
      await this.page.locator(".adders").getByRole("button", { name: kind, exact: true }).click();
    }
    const field = rows.nth(at).getByRole("textbox");
    await field.fill(text);
    await field.focus();
  }

  /** A button of a line. It shows only while someone is in the line. */
  async press(row: Locator, name: "Move up" | "Move down" | "Remove") {
    await row.getByRole("textbox").click();
    await row.getByRole("button", { name }).click();
  }

  texts(rows: Locator) { return rows.getByRole("textbox").evaluateAll((all) => all.map((a) => (a as HTMLTextAreaElement).value)); }
  /** Waits until the lines read like this. A new form has a few empty ones, which don't count. */
  async expectLines(...want: string[]) { await expect.poll(async () => (await this.texts(this.lines)).filter(Boolean)).toEqual(want); }
  async expectSteps(...want: string[]) { await expect.poll(async () => (await this.texts(this.steps)).filter(Boolean)).toEqual(want); }

  /** Saves and waits for the page that says so. */
  async save() {
    await this.saveButton.click();
    await expect(this.page.getByText("Recipe saved.")).toBeVisible();
  }
  get saveButton() { return this.page.locator(".actions").getByRole("button", { name: "Save" }); }
}

/** The lines of a list as a person reads them. */
export async function read(items: Locator): Promise<string[]> {
  return (await items.allInnerTexts()).map((text) => text.replace(/\s+/g, " ").trim());
}

/** The ingredients on a recipe page. */
export const ingredients = (page: Page) => page.locator("#cook-ingredients li");

/** Waits until a list reads like this. */
export async function expectList(items: Locator, ...want: string[]) {
  await expect.poll(() => read(items)).toEqual(want);
}

/** The colour of a pixel of a picture as it is stored, at a part of its width and height. */
export async function colour(image: Locator, x: number, y: number): Promise<"red" | "green" | "blue" | "white" | string> {
  await expect(image).toBeVisible();
  const [r, g, b] = await image.evaluate(async (element, at) => {
    const img = element as HTMLImageElement;
    img.loading = "eager";
    await img.decode();
    const canvas = document.createElement("canvas");
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
    const context = canvas.getContext("2d") as CanvasRenderingContext2D;
    context.drawImage(img, 0, 0);
    return [...context.getImageData(Math.floor(at.x * (canvas.width - 1)), Math.floor(at.y * (canvas.height - 1)), 1, 1).data];
  }, { x, y });
  if (r > 200 && g > 200 && b > 200) return "white";
  if (r > g + 60 && r > b + 60) return "red";
  if (g > r + 40 && g > b + 40) return "green";
  if (b > r + 60 && b > g + 40) return "blue";
  return `${r},${g},${b}`;
}

/** Opens "More" behind the gear and picks something there. */
export async function more(page: Page, name: string) {
  await page.getByRole("button", { name: "More" }).click();
  await page.locator("#more").getByText(name, { exact: true }).click();
}
