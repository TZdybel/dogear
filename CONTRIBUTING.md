# Contributing to Dogear

Thank you for helping. Dogear is a hobby project of one person, so an answer can take a
while, and not every idea will fit. That is no judgement of your work.

By taking part you agree to the [code of conduct](CODE_OF_CONDUCT.md). What you
contribute is under the [MIT License](LICENSE), as Dogear is.

## Ways to help

- **Report a bug** with the [form](https://github.com/TZdybel/dogear/issues/new/choose).
  Security problems go [here](SECURITY.md#reporting-a-problem) instead.
- **Tell how it went:** what was unclear when you installed it? Write in
  [Discussions](https://github.com/TZdybel/dogear/discussions).
- **Improve the documentation.** Small fixes need no issue first.
- **Add a language.** It takes only text files: [how to add one](docs/languages.md).
- **Fix a bug or build something.** Please open an issue before you start on anything
  larger, so that you don't work in vain.

Some things are decided, because they keep Dogear small and safe:

- It is for one household and its home network, without a login or user accounts.
- It is one Go program with SQLite and one data folder. The web interface has no build
  step and no JavaScript framework.
- Home Assistant is optional, never required.
- The AI has to watch videos with sound, so it is [only Gemini](docs/gemini.md#why-only-gemini).

## Set it up

You need [Go](https://go.dev/dl/) in the version of `go.mod`, and Linux or macOS. On
Windows, use WSL.

```sh
go test ./...
DOGEAR_LISTEN=127.0.0.1:8080 DOGEAR_DATA_DIR="$(mktemp -d)" go run ./cmd/dogear
```

The second command starts Dogear at `http://localhost:8080`, with empty data. The tests
need no network, no key and no yt-dlp.

## Before you open a pull request

```sh
gofmt -l .          # must print nothing
go vet ./...
go test -race ./...
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run
```

- One pull request for one thing. Say what changes for people who use Dogear.
- A fix needs a test that fails without it. New code needs tests too: CI fails if they
  reach less than 85% of the program.
- After changing `go.mod`, run `go run ./tools/licenses`. New dependencies need a good
  reason.
- Try changed pages at the size of a phone, in light and in dark. If you have
  [Node](https://nodejs.org), run the [end-to-end tests](e2e/README.md) too: they use
  Dogear in real browsers. CI doesn't, only the maintainer before a release.
- Texts and comments are in plain, short English sentences. Comments say why, not what.
- Changed something that people notice? Then change the documentation as well. The
  maintainer writes the changelog.
- You may use AI tools, but you are responsible for what you send: understand it and test
  it yourself.

CI runs the same checks and more. For contributors from outside it starts only after the
maintainer has approved it, so don't worry if nothing happens at first.

**Never put keys, private links or other people's recipes into issues, tests or commits.**

## Good to know

- To run your own changes in Docker, put `build: .` for the service `dogear` into
  `compose.override.yaml` and start with `docker compose up -d --build`. Without
  `--build`, Docker goes on using the image that it built before.
- Interface text lives in `internal/i18n/locales/*.toml`, never in code.
- What belongs to a language of recipes is in a folder of `internal/lang`, such as
  `internal/lang/en`: words for units and numbers, names of foods, and what the AI is
  told about the language. [How to add a language](docs/languages.md) explains each
  file.
- To try it on a phone in the same network, use `DOGEAR_LISTEN=:8080` and open the
  computer's address. Sharing and "keep screen on" need HTTPS.
- Database changes are goose migrations in `internal/store/migrations`;
  queries are in `internal/store/queries.sql`. After changing them, run
  `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate`.
- Imports need `yt-dlp` on the `PATH` and a Gemini key. Automated tests need
  neither: they use saved answers.
- TikTok and Instagram change often, so yt-dlp needs regular updates. A workflow
  looks for a new version every day and opens a pull request. Merging it releases
  a new patch version of Dogear. `go run ./tools/ytdlp` does the same step by
  hand; with `-now` it doesn't wait three days.
- The instructions for the AI are in `internal/ai/rules.txt` and, for videos,
  `rules_video.txt`. Those for foods are in `rules_foods.txt`. The pieces that depend
  on the language come from the `rules.toml` of its folder.
- What is in the foods that Dogear knows by itself is in
  `internal/nutrition/foods.txt`, with each food's number in FoodData Central. What a
  US cup of a food weighs is in `cups.txt` next to it. Their names are in the
  `foods.txt` and `cups.txt` of each language folder. The files explain their format.
- Icons are drawn by `go run ./tools/icons`.
- A release is a tag `vX.Y.Z` matching `version` in `dogear/config.yaml`;
  GitHub Actions builds and pushes the image and makes a GitHub release from
  `dogear/CHANGELOG.md`. Where an image was built can be checked with
  `gh attestation verify oci://ghcr.io/tzdybel/dogear:<version> --repo TZdybel/dogear`.
- The photos in `docs/images` are free of copyright; their sources are in
  [docs/images/README.md](docs/images/README.md).
- `CLAUDE.md` describes the structure of the code and its rules in detail. It is written
  for an AI assistant, but helps people too.
