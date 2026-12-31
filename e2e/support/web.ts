// The made-up websites that links lead to. Dogear gets here instead of the internet:
// see internal/fetch/adapt_e2e.go.
import { readFileSync } from "node:fs";
import http, { type IncomingMessage, type ServerResponse } from "node:http";
import https from "node:https";
import { certificate, certificateKey } from "./build.ts";
import { close, type Gate, listen } from "./listen.ts";

export type Page = { status?: number; type?: string; body?: string | Buffer; to?: string; gate?: Gate };

export class Web {
  /** Addresses that Dogear asked for without a page prepared for them. */
  readonly unexpected: string[] = [];
  readonly asked: string[] = [];
  address = "";
  #pages = new Map<string, Page>();
  #answer = (scheme: string) => async (request: IncomingMessage, response: ServerResponse) => {
    const url = `${scheme}://${request.headers.host}${request.url}`;
    this.asked.push(url);
    const page = this.#pages.get(url);
    if (!page) {
      this.unexpected.push(url);
      response.writeHead(404).end();
      return;
    }
    await page.gate?.pass();
    if (page.to) response.writeHead(302, { Location: page.to }).end();
    else response.writeHead(page.status ?? 200, { "Content-Type": page.type ?? "text/html; charset=utf-8" }).end(page.body);
  };
  #plain = http.createServer(this.#answer("http"));
  #secure = https.createServer({ cert: readFileSync(certificate), key: readFileSync(certificateKey) }, this.#answer("https"));

  /** Puts a page at an address. */
  put(url: string, page: Page | string) { this.#pages.set(url, typeof page === "string" ? { body: page } : page); }

  async start() { this.address = `127.0.0.1:${await listen(this.#plain)},127.0.0.1:${await listen(this.#secure)}`; }
  async stop() { await Promise.all([close(this.#plain), close(this.#secure)]); }
}
