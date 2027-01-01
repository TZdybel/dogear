// Dogear while it runs, with made-up services around it. Each test has its own.
import { type ChildProcess, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import http, { type IncomingHttpHeaders } from "node:http";
import https from "node:https";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { certificate, certificateKey, domain, program } from "./build.ts";
import { Gemini } from "./gemini.ts";
import { HomeAssistant } from "./homeassistant.ts";
import { bodyOf, close, listen } from "./listen.ts";
import { Posts } from "./posts.ts";
import { Gateway } from "./proxy.ts";
import { Web } from "./web.ts";

export type Setup = {
  /** Built-in HTTPS at a domain. Without it, Dogear is in browser-only mode. */
  https: boolean;
  /** A key for the AI. Without it, links are only saved. */
  key: boolean;
  /** Language at the start. */
  language: "en" | "pl";
  /** Units, or "" for those that follow the language. */
  units: "metric" | "imperial" | "";
  /** More environment variables. */
  env: Record<string, string>;
};

export type Recipe = {
  title: string; ingredients?: string[]; steps?: string[]; categories?: string[];
  servings?: number; prep?: number; cook?: number; source?: string; rating?: number; cover?: string; language?: string;
};

/** All that run. If a run of the tests is cut off, none may stay behind. */
const running = new Set<ChildProcess>();
process.on("exit", () => { for (const one of running) one.kill("SIGKILL"); });

export class Dogear {
  readonly web = new Web();
  readonly gemini = new Gemini();
  readonly homeAssistant = new HomeAssistant();
  readonly proxy = new Gateway(() => this.port);
  readonly folder = mkdtempSync(path.join(os.tmpdir(), "dogear-e2e-"));
  readonly posts = new Posts(path.join(this.folder, "bin"));
  readonly setup: Setup;
  port = 0;
  log = "";
  #process?: ChildProcess;

  constructor(setup: Setup) { this.setup = setup; }

  /** Where the browser opens it. */
  get url() { return this.setup.https ? `https://${domain}` : "http://dogear.local"; }

  async open() {
    mkdirSync(path.join(this.folder, "tmp"));
    await Promise.all([this.web.start(), this.gemini.start(), this.homeAssistant.start(), this.proxy.start()]);
    await this.start();
    if (this.setup.units) await this.set({ units: this.setup.units });
  }

  async close() {
    await this.stop();
    await Promise.all([this.web.stop(), this.gemini.stop(), this.homeAssistant.stop(), this.proxy.stop()]);
    rmSync(this.folder, { recursive: true, force: true });
  }

  async start() {
    const probe = net.createServer();
    this.port = await listen(probe);
    await close(probe);
    const { https: secure, key, language, env } = this.setup;
    this.#process = spawn(program, [], {
      stdio: ["ignore", "ignore", "pipe"],
      // Nothing of the real environment: it may hold real keys.
      env: {
        PATH: `${this.posts.folder}:${process.env.PATH}`, HOME: this.folder, TMPDIR: path.join(this.folder, "tmp"), TZ: "Europe/Warsaw",
        DOGEAR_LISTEN: `127.0.0.1:${this.port}`, DOGEAR_DATA_DIR: path.join(this.folder, "data"), DOGEAR_LANGUAGE: language,
        DOGEAR_E2E_WEB: this.web.address, GOOGLE_GEMINI_BASE_URL: this.gemini.address,
        ...(process.env.GOCOVERDIR && { GOCOVERDIR: process.env.GOCOVERDIR }),
        ...(secure && { DOGEAR_DOMAIN: domain, DOGEAR_TLS_CERT_FILE: certificate, DOGEAR_TLS_KEY_FILE: certificateKey }),
        ...(key && { DOGEAR_GEMINI_API_KEY: this.gemini.key }),
        ...env,
      },
    });
    const started = this.#process;
    running.add(started);
    started.once("exit", () => running.delete(started));
    this.#process.stderr?.on("data", (text) => { this.log += text; });
    for (const until = Date.now() + 20_000; Date.now() < until && this.#process.exitCode === null; await new Promise((done) => setTimeout(done, 20))) {
      if (await this.send("GET", "/static/icons.svg").then((r) => r.status === 200, () => false)) return;
    }
    throw new Error(`Dogear did not start:\n${this.log}`);
  }

  /** Stops Dogear as Docker does. */
  async stop() {
    const current = this.#process;
    this.#process = undefined;
    if (!current || current.exitCode !== null) return;
    const ended = once(current, "exit");
    current.kill("SIGTERM");
    await ended;
  }

  /** Sends a request without a browser. */
  send(method: string, address: string, form?: [string, string][] | Buffer, headers: Record<string, string> = {}): Promise<{ status: number; headers: IncomingHttpHeaders; body: Buffer; text: string }> {
    const { https: secure } = this.setup;
    const body = form && !Buffer.isBuffer(form) ? Buffer.from(new URLSearchParams(form).toString()) : form;
    return new Promise((done, failed) => {
      const request = (secure ? https : http).request({
        host: "127.0.0.1", port: this.port, method, path: address, agent: false,
        ...(secure && { rejectUnauthorized: false, servername: domain }),
        headers: { Host: new URL(this.url).host, ...(body && { "Content-Type": "application/x-www-form-urlencoded", "Content-Length": body.length }), ...headers },
      }, (answer) => {
        bodyOf(answer).then((b) => done({ status: answer.statusCode ?? 0, headers: answer.headers, body: b, text: b.toString() }), failed);
      });
      request.on("error", failed);
      request.end(body);
    });
  }

  /** Writes a recipe as the form does, and returns its number. A line that ends in a colon is a section. */
  async write(recipe: Recipe): Promise<number> {
    const form: [string, string][] = [["title", recipe.title], ["language", recipe.language ?? this.setup.language], ["cover", recipe.cover ?? ""]];
    for (const line of recipe.ingredients ?? []) {
      const section = line.endsWith(":");
      form.push(["row_kind", section ? "section" : "ingredient"], ["row_id", ""], ["row_text", section ? line.slice(0, -1) : line]);
    }
    for (const step of recipe.steps ?? []) form.push(["step_id", ""], ["step", step]);
    for (const category of recipe.categories ?? []) form.push(["category", category]);
    for (const name of ["servings", "prep", "cook"] as const) form.push([name, String(recipe[name] ?? "")]);
    form.push(["source_url", recipe.source ?? ""]);
    const saved = await this.send("POST", "/recipes", form);
    const [, id] = String(saved.headers.location).match(/^\/recipes\/(\d+)/) ?? [];
    if (!id) throw new Error(`the recipe was not saved: ${saved.status} ${saved.text}`);
    if (recipe.rating !== undefined) await this.send("POST", `/recipes/${id}/rating`, [["rating", String(recipe.rating)]]);
    return Number(id);
  }

  /** Changes settings for everyone, as the Settings page does. */
  async set(settings: Record<string, string>) {
    const { status, text } = await this.send("POST", "/settings", Object.entries(settings));
    if (status !== 303) throw new Error(`the settings were not saved: ${status} ${text}`);
  }

  /** Stores a picture and returns its name. */
  async picture(file: Buffer): Promise<string> {
    const { status, text } = await this.sendFile("/pictures", "picture", file);
    if (status !== 200 && status !== 201) throw new Error(`the picture was not stored: ${status} ${text}`);
    return JSON.parse(text).name;
  }

  sendFile(address: string, field: string, file: Buffer, headers: Record<string, string> = {}) {
    return this.sendForm(address, [[field, file]], headers);
  }

  /** Sends a form that can hold files, as the share menu of Android does. */
  sendForm(address: string, form: [string, string | Buffer][], headers: Record<string, string> = {}) {
    const mark = "dogear-e2e-boundary";
    const body = Buffer.concat([...form.flatMap(([name, value]) => [
      Buffer.from(`--${mark}\r\nContent-Disposition: form-data; name="${name}"${Buffer.isBuffer(value) ? '; filename="file"\r\nContent-Type: application/octet-stream' : ""}\r\n\r\n`),
      Buffer.from(value), Buffer.from("\r\n"),
    ]), Buffer.from(`--${mark}--\r\n`)]);
    return this.send("POST", address, body, { "Content-Type": `multipart/form-data; boundary=${mark}`, ...headers });
  }
}
