// Runs once before all tests: builds Dogear with the tag "e2e" and makes a
// certificate for the tests over HTTPS.
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, statSync } from "node:fs";
import path from "node:path";

const here = path.resolve(import.meta.dirname, "..");
export const built = path.join(here, ".build");
export const program = path.join(built, "dogear");
export const certificate = path.join(built, "cert.pem");
export const certificateKey = path.join(built, "key.pem");
/** The name in the certificate. */
export const domain = "dogear.test";

export default function build() {
  mkdirSync(built, { recursive: true });
  const cover = process.env.DOGEAR_E2E_COVER ? ["-cover", "-coverpkg=./cmd/...,./internal/..."] : [];
  execFileSync("go", ["build", "-tags", "e2e", ...cover, "-ldflags", "-X main.version=e2e", "-o", program, "./cmd/dogear"], { cwd: path.dirname(here), stdio: "inherit" });
  const day = 24 * 60 * 60 * 1000;
  if (existsSync(certificate) && Date.now() - statSync(certificate).mtimeMs < 300 * day) return;
  execFileSync("openssl", ["req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "365", "-subj", `/CN=${domain}`, "-addext", `subjectAltName=DNS:${domain}`, "-keyout", certificateKey, "-out", certificate], { stdio: "pipe" });
}
