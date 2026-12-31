// A made-up Home Assistant that writes down what it is told to do.
import http from "node:http";
import { bodyOf, close, listen } from "./listen.ts";

export class HomeAssistant {
  readonly token = "e2e-not-a-real-token-9876543210";
  readonly calls: { action: string; data: unknown }[] = [];
  /** Another answer than success, from this call on. */
  refuse?: { status: number; after?: number };
  address = "";
  #server = http.createServer(async (request, response) => {
    const data = JSON.parse((await bodyOf(request)).toString());
    if (request.headers.authorization !== `Bearer ${this.token}`) { response.writeHead(401).end(); return; }
    if (this.refuse && this.calls.length >= (this.refuse.after ?? 0)) { response.writeHead(this.refuse.status).end(); return; }
    this.calls.push({ action: (request.url ?? "").replace("/api/services/", ""), data });
    response.writeHead(200, { "Content-Type": "application/json" }).end("[]");
  });
  async start() { this.address = `http://127.0.0.1:${await listen(this.#server)}`; }
  stop() { return close(this.#server); }
}
