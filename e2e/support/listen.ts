import type { Server } from "node:net";
import type { AddressInfo } from "node:net";
import type { IncomingMessage } from "node:http";

/** Starts a server on a free port of this computer and returns the port. */
export function listen(server: Server): Promise<number> {
  return new Promise((done, failed) => {
    server.once("error", failed);
    server.listen(0, "127.0.0.1", () => done((server.address() as AddressInfo).port));
  });
}

/** Stops a server, also if a connection is still open. */
export function close(server: Server & { closeAllConnections?: () => void }): Promise<void> {
  return new Promise((done) => {
    server.close(() => done());
    server.closeAllConnections?.();
  });
}

export async function bodyOf(request: IncomingMessage): Promise<Buffer> {
  const parts: Buffer[] = [];
  for await (const part of request) parts.push(part as Buffer);
  return Buffer.concat(parts);
}

/** Something that a test lets happen when it is ready for it. */
export class Gate {
  #arrive!: () => void;
  #open!: () => void;
  /** Ends when someone waits at the gate. */
  readonly arrived = new Promise<void>((done) => { this.#arrive = done; });
  readonly #opened = new Promise<void>((done) => { this.#open = done; });
  open() { this.#open(); }
  async pass() { this.#arrive(); await this.#opened; }
}
