// The way from the browser to Dogear. The browser sees Dogear at a name, over plain
// HTTP or HTTPS, as a phone at home does. At "localhost" browsers allow more. Nothing
// else can be reached, so no test can touch the internet.
import http from "node:http";
import net from "node:net";
import type { Duplex } from "node:stream";
import { close, type Gate, listen } from "./listen.ts";

export class Gateway {
  readonly names = new Set(["dogear.local", "dogear.test"]);
  /** Addresses that a page wanted to reach and that are not Dogear's. */
  readonly refused: string[] = [];
  port = 0;
  /** Holds what a browser sends, so that a large file is still on its way. */
  gate?: Gate;
  /** What the proxy answers by itself once a form has arrived, such as 504. */
  answer?: number;
  #target: () => number;
  /** Connections over HTTPS. The server forgets them, so closing it doesn't end them. */
  readonly #tunnels = new Set<Duplex>();
  #server = http.createServer((request, response) => {
    const url = new URL(request.url ?? "", "http://unknown");
    if (!this.names.has(url.hostname)) {
      this.refused.push(url.href);
      response.writeHead(403).end("not Dogear");
      return;
    }
    if (request.method === "POST" && this.answer) {
      request.resume().on("end", () => response.writeHead(this.answer ?? 0, { "Content-Type": "text/html" }).end("<h1>Gateway Timeout</h1>"));
      return;
    }
    const onward = http.request({ host: "127.0.0.1", port: this.#target(), method: request.method, path: url.pathname + url.search, headers: { ...request.headers, host: url.host }, agent: false }, (answer) => {
      response.writeHead(answer.statusCode ?? 502, answer.headers);
      answer.pipe(response);
    });
    onward.on("error", () => response.destroy());
    response.on("close", () => onward.destroy());
    if (process.env.DOGEAR_E2E_COVER && request.headers.accept?.includes("text/html")) setTimeout(() => request.pipe(onward), 150); // time to ask the old page what ran
    else if (request.method === "POST" && this.gate) this.gate.pass().then(() => request.pipe(onward));
    else request.pipe(onward);
  });

  constructor(target: () => number) {
    this.#target = target;
    this.#server.on("connect", (request, socket, head) => {
      const [name] = (request.url ?? "").split(":");
      if (!this.names.has(name)) {
        this.refused.push(request.url ?? "");
        socket.end("HTTP/1.1 403 Forbidden\r\n\r\n");
        return;
      }
      this.#tunnels.add(socket);
      const onward = net.connect(this.#target(), "127.0.0.1", () => {
        socket.write("HTTP/1.1 200 OK\r\n\r\n");
        onward.write(head);
        onward.pipe(socket);
        socket.pipe(onward);
      });
      onward.on("error", () => socket.destroy());
      socket.on("error", () => onward.destroy());
      socket.on("close", () => { this.#tunnels.delete(socket); onward.destroy(); });
    });
  }

  async start() { this.port = await listen(this.#server); }
  stop() {
    const closed = close(this.#server);
    // WebKit on Linux keeps the one for the service worker, also after the page is closed.
    for (const tunnel of this.#tunnels) tunnel.destroy();
    return closed;
  }
}
