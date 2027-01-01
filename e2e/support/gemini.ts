// A made-up Gemini. It gives only answers that a test has prepared, each of them once.
import http, { type IncomingMessage, type ServerResponse } from "node:http";
import { bodyOf, close, type Gate, listen } from "./listen.ts";

// The names are those of internal/ai/answer.go.
export type Ingredient = {
  original: string; name: string; amount: number | null; amount_max: number | null; unit: string; name_after_amount: string;
  remark: string | null; cup_grams: number | null; optional: boolean; amount_source: string; quote?: string | null; same_as?: number | null;
};
export type Answer = {
  has_recipe: boolean; no_recipe_reason: string | null; title: string; servings: number | null; prep_minutes: number | null; cook_minutes: number | null;
  author_calories: string | null; categories: string[]; sections: { name: string | null; ingredients: Ingredient[] }[];
  steps: { text: string; source: string }[]; missing: { what: string; where: string }[];
};

/** One ingredient of an answer: `ingredient("250 g flour", 250, "g", "flour")`. */
export function ingredient(original: string, amount: number | null, unit: string, name: string, more: Partial<Ingredient> = {}): Ingredient {
  return { original, name, amount, amount_max: null, unit, name_after_amount: name, remark: null, cup_grams: null, optional: false, amount_source: "stated_text", ...more };
}

/** A whole answer. A plain text among the steps is one that the source states. */
export function answer(title: string, ingredients: Ingredient[], steps: (string | { text: string; source: string })[], more: Partial<Answer> = {}): Answer {
  return {
    has_recipe: true, no_recipe_reason: null, title, servings: null, prep_minutes: null, cook_minutes: null, author_calories: null, categories: [],
    sections: [{ name: null, ingredients }], steps: steps.map((s) => (typeof s === "string" ? { text: s, source: "stated_text" } : s)), missing: [], ...more,
  };
}

export const noRecipe = answer("", [], [], { has_recipe: false, no_recipe_reason: "It is about something else.", sections: [] });

export type Failure = { status: number; code: string; message: string; details?: unknown[] };
export const badKey: Failure = { status: 400, code: "INVALID_ARGUMENT", message: "API key not valid. Please pass a valid API key." };
export const dailyLimit: Failure = {
  status: 429, code: "RESOURCE_EXHAUSTED", message: "You exceeded your current quota.",
  details: [{ "@type": "type.googleapis.com/google.rpc.QuotaFailure", violations: [{ quotaId: "GenerateRequestsPerDayPerProjectPerModel-FreeTier" }] }],
};

/** The AI stops, as it does when it must not copy a book. */
export type Refusal = { finish: string };
export const refused: Refusal = { finish: "RECITATION" };

type Kind = "text" | "video" | "photos";
type Prepared = { kind: Kind; holds: string; reply: Answer | Failure | Refusal | string; gate?: Gate };
type Food = { kcal: number; protein: number; fat: number; carbs: number; grams: number };

export class Gemini {
  readonly key = "e2e-not-a-real-key-0123456789";
  readonly unexpected: string[] = [];
  /** What Dogear asked, whole. */
  readonly prompts: string[] = [];
  /** The photos that it got, in their order. */
  readonly photos: Buffer[] = [];
  readonly models = new Set(["gemini-3.5-flash-lite"]);
  /** What the AI knows about foods, by name. It doesn't know the others. */
  readonly foods: Record<string, Food> = {};
  /** The forms of a name after numbers: `{ egg: (n) => (n === 1 ? "egg" : "eggs") }`. */
  readonly forms: Record<string, (n: number) => string> = {};
  /** Videos that are at Google right now. */
  readonly videos = new Map<string, number>();
  address = "";
  #prepared: Prepared[] = [];
  #server = http.createServer((request, response) => {
    this.#answer(request, response).catch((err) => {
      this.unexpected.push(String(err));
      response.destroy();
    });
  });

  /** Prepares an answer to a text that holds these words. */
  read(holds: string, reply: Prepared["reply"], gate?: Gate) { this.#prepared.push({ kind: "text", holds, reply, gate }); }
  /** Prepares an answer to a video whose post or draft holds these words. */
  watch(holds: string, reply: Prepared["reply"], gate?: Gate) { this.#prepared.push({ kind: "video", holds, reply, gate }); }
  /** Prepares what the AI reads on this many photos: their text, or the recipe itself. */
  copy(photos: number, reply: string | Answer | Failure | Refusal, gate?: Gate) {
    this.#prepared.push({ kind: "photos", holds: `photos: ${photos}`, reply: typeof reply === "string" ? JSON.stringify({ text: reply }) : reply, gate });
  }
  /** Answers that nobody asked for. */
  get left() { return this.#prepared.map((p) => `${p.kind}: ${p.holds}`); }

  async start() { this.address = `http://127.0.0.1:${await listen(this.#server)}`; }
  stop() { return close(this.#server); }

  async #answer(request: IncomingMessage, response: ServerResponse) {
    const url = new URL(request.url ?? "", this.address);
    const json = (status: number, data: unknown, headers = {}) => response.writeHead(status, { "Content-Type": "application/json", ...headers }).end(JSON.stringify(data));
    const fail = (f: Failure) => json(f.status, { error: { code: f.status, status: f.code, message: f.message, details: f.details ?? [] } });
    const file = (name: string) => ({ name, uri: `${this.address}/v1beta/${name}`, mimeType: "video/mp4", state: "ACTIVE" });
    const body = await bodyOf(request);

    if (url.pathname === "/send") { // the bytes of a video
      const name = url.searchParams.get("name") ?? "";
      this.videos.set(name, (this.videos.get(name) ?? 0) + body.length);
      const last = String(request.headers["x-goog-upload-command"]).includes("finalize");
      json(200, last ? { file: file(name) } : {}, { "X-Goog-Upload-Status": last ? "final" : "active" });
      return;
    }
    if (request.headers["x-goog-api-key"] !== this.key) { fail(badKey); return; }
    if (/^\/upload\/v1(?:beta)?\/files$/.test(url.pathname)) {
      const { name } = JSON.parse(body.toString()).file;
      json(200, {}, { "X-Goog-Upload-URL": `${this.address}/send?name=${encodeURIComponent(name)}`, "X-Goog-Upload-Status": "active" });
      return;
    }
    const [, video] = url.pathname.match(/^\/v1(?:beta)?\/(files\/.+)$/) ?? [];
    if (video) {
      if (!this.videos.has(video)) { fail({ status: 403, code: "PERMISSION_DENIED", message: "You do not have permission to access the File or it may not exist." }); return; }
      if (request.method === "DELETE") this.videos.delete(video);
      json(200, request.method === "DELETE" ? {} : file(video));
      return;
    }
    const [, model, action] = url.pathname.match(/^\/v1(?:beta)?\/models\/([^:]+)(:generateContent)?$/) ?? [];
    if (!model) this.unexpected.push(`${request.method} ${request.url}`);
    if (!model || !this.models.has(model)) { fail({ status: 404, code: "NOT_FOUND", message: `models/${model} is not found` }); return; }
    if (!action) { json(200, { name: `models/${model}`, supportedGenerationMethods: ["generateContent"] }); return; }

    const parts: { text?: string; fileData?: unknown; inlineData?: { data: string } }[] = JSON.parse(body.toString()).contents.flatMap((c: { parts: unknown[] }) => c.parts);
    const photos = parts.flatMap((p) => p.inlineData ?? []);
    const prompt = parts.map((p) => p.text ?? "").join("\n") + (photos.length ? `\nphotos: ${photos.length}` : "");
    const say = (text: string, finishReason = "STOP") => json(200, {
      candidates: [{ content: { role: "model", parts: [{ text }] }, finishReason }],
      usageMetadata: { promptTokenCount: 100, candidatesTokenCount: 20 },
    });
    if (prompt.startsWith("<foods ")) {
      say(JSON.stringify({ foods: [...prompt.matchAll(/^(\d+)\. (.+) \| \S+$/gm)].map(([, id, name]) => {
        const none = { kcal: null, protein: null, fat: null, carbs: null, alcohol: null, polyols: null, grams: null };
        return { id: Number(id), ...none, ...(this.foods[name] && { alcohol: 0, polyols: 0, ...this.foods[name] }) };
      }) }));
      return;
    }
    if (prompt.startsWith("<names ")) {
      say(JSON.stringify({ names: [...prompt.matchAll(/^(\d+)\. (.+?) \| .*forms after: (.+)$/gm)].map(([, id, name, numbers]) =>
        ({ id: Number(id), forms: this.forms[name] ? numbers.split(", ").map((n) => this.forms[name](Number(n))) : null })) }));
      return;
    }
    this.prompts.push(prompt);
    for (const { data } of photos) this.photos.push(Buffer.from(data, "base64"));
    const kind: Kind = photos.length ? "photos" : parts.some((p) => p.fileData) ? "video" : "text";
    const at = this.#prepared.findIndex((p) => p.kind === kind && prompt.includes(p.holds));
    if (at < 0) {
      this.unexpected.push(`${kind}: ${prompt}`);
      fail({ status: 400, code: "INVALID_ARGUMENT", message: "nothing is prepared" });
      return;
    }
    const [{ reply, gate }] = this.#prepared.splice(at, 1);
    await gate?.pass();
    if (typeof reply === "string") say(reply);
    else if ("status" in reply) fail(reply);
    else if ("finish" in reply) say("", reply.finish);
    else say(JSON.stringify(reply));
  }
}
