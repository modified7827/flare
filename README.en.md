# Flare · A customized fork with quite a few ideas

[中文](./README.md) | **English**

> A personal start page / bookmark panel. Built on the original author's excellent work, with quite a few ideas of our own.

> [!WARNING]
> **Do not expose this to the public internet.** This project is designed for intranet / home-NAS scenarios: in no-login mode (`FLARE_DISABLE_LOGIN=1`) anyone who can reach the port can browse and modify everything. Even with a password enabled, do not expose the instance directly — use a VPN / Tailscale / an authenticated reverse proxy instead.

![Home (light)](docs/screenshots/en/home-light.png)

<details><summary>More screenshots</summary>

![Home (dark)](docs/screenshots/en/home-dark.png)

![Bookmarks](docs/screenshots/en/bookmarks.png)

![Applications](docs/screenshots/en/applications.png)

![Mobile](docs/screenshots/en/home-mobile.png)

</details>

## Original author

This project is a fork of [Flare](https://github.com/soulteary/flare) by **[soulteary](https://github.com/soulteary)** —
credit to the original author: Flare's data model, security design and overall architecture are rock solid.

- Upstream: <https://github.com/soulteary/flare>
- Author's site: <https://soulteary.com>

This repository remains data-format compatible with upstream; existing upstream users can migrate seamlessly (see "Migrating from upstream" below).

> [!NOTE]
> This fork is maintained **with AI assistance** (mainly [Devin](https://devin.ai)): feature design, implementation, testing and documentation are largely produced by human-AI collaboration. The pace and style of issue/PR handling may differ from purely human-maintained projects — feedback is welcome.

## The ideas (differences from upstream)

### Local icon cache (replacing public favicon services)

- The server fetches each site's **own high-resolution icon** (preferring `apple-touch-icon`) and caches it locally — **works for intranet services and offline**, no third-party icon service involved
- Cache is deduplicated per site; existing icons refresh on a configurable cycle (default 7 days) with low-frequency retries on failure (default 24 hours)
- Manual buttons: "refetch all" / "fetch missing", sharing a 30-minute cooldown against accidental double-clicks; failed refreshes keep the old icon
- Icons can be switched off entirely (text-only); entries without an icon get a **letter-circle placeholder** for consistent layout

### Settings split into focused pages

- No settings sidebar — seven standalone pages, entered from the "Settings" group of the **feature menu**: Appearance / Homepage Content / Bookmark Layout / Behavior / Icons / Account & Security / AI Integration
- The appearance page integrates the theme system: preset swatches + a **circular custom color picker** (native, no JS), three brightness modes (dark / light / auto)
- Each page saves independently and writes only its own fields — nothing else in the config is ever reset

### Home page and editor

- CSS multicol waterfall bookmarks, name + URL two-line cards, compact header, precise desktop column control
- **The search box is pure local filtering**: typing filters bookmarks and apps in place (`/` or Ctrl+F to focus) — it never jumps to an external search engine
- **Category tab navigation** with a configurable **default category** (the homepage lands on it directly), with automatic anchor scrolling
- On narrow screens the navigation becomes a **two-column layout** (categories left, bookmarks right); columns scroll independently on touch devices and expand on mouse hover on desktop
- Subpages (bookmarks / apps / feature menu) use a compact title bar; the old `/help` is now the **feature menu** `/features` (old path redirects) — organized into Navigate / Manage / Settings / Help groups: content editor, import & export, recycle bin, dead links, duplicates and every settings page one click away

  ![Feature menu](docs/screenshots/en/features.png)
- Table editor (`/editor`): separate add-app/add-bookmark buttons, type filter chips, a bottom status bar; empty rows are deleted on save. The companion **import/export** page (`/transfer`, legacy `/editor/transfer` redirects) migrates browser HTML and Flare YAML in both directions

  ![Table editor](docs/screenshots/en/editor.png)

  ![Import & export](docs/screenshots/en/transfer.png)
- Addresses without a scheme (`192.168.1.1:9000`, `nas.local`) get one automatically — paste intranet URLs directly
- **Date & clock**: greeting and date/time live in the top title row (subpages show the date only); the clock supports server / browser modes, optional seconds, custom time zones — all configurable in Homepage Content

### Manage directly on the home page (no editor needed)

- **Drag-to-sort**: drag bookmarks to reorder in admin view; success/failure toast feedback with automatic rollback on failure — no scrambled order. Hovering an item reveals a "⋯" menu: open / open in new window / edit / **private toggle** (hidden without password login) / delete
- **Single-item edit modal**: "edit" opens an in-page modal for just that entry (name / URL / description / icon / category) — no jump to the editor; changing the URL migrates click statistics instead of losing them
- **Group management**: drag group titles to reorder categories; the "＋" beside each group title quick-adds a bookmark to that group (duplicate URLs are detected)
- **Auto sorting** (in Bookmark Layout): manual / **most visited** / **recently added**; "most visited" shares the time-window scoring of the frequent card (uncapped counts, recency-weighted), stored in a separate `navstats.yml`, decoupled from bookmark data
- **Frequent / Recently added Top10 cards**: pinned to the first two positions of the bookmark area, configurable statistics window (7/30/90 days or all), each can be hidden independently; the bookmark area fills gaps waterfall-style, and empty cards hide automatically
- **Configurable open behavior** (in Behavior): per-collection open mode for apps and bookmarks (current tab / new tab), middle-click behavior (background tab etc.), hover-to-open menus (desktop only), dialog button layout (Windows: confirm-left / macOS: confirm-right)
- The homepage remains a **pure read view** — no session binding, no cookies; admin operations lazily acquire a CSRF token on first use, with tests guarding the security invariant
- **Background image**: upload a local image or link an external URL in appearance settings — set or clear the site-wide background in one click, files stored and served from the data directory

### Dead links and duplicates (standalone pages)

- Two standalone pages in the feature menu's "Manage" group: **Dead Links** classifies by status (dead 404/410, suspect timeout/5xx, unknown protected/login-required, intranet addresses re-checked from your browser), with search, batch deletion, and dismissable false-positive marks
- **Incremental cache**: links checked within 24 hours are skipped; results cached in `linkcheck.yml`; continue or force full rescans, cancellable mid-scan
- **Duplicates**: purely local analysis with zero network requests, grouped as exact / suspected duplicates (normalized for tracking parameters, www prefixes, protocol equivalence and more); pick which entry to keep per group, then clean in one click; the same URL stored once as an app and once as a bookmark is not a duplicate
- Deletions from both pages go to the recycle bin first; multiple entries sharing one URL are deleted by exact position — neighbors are never hurt

  ![Dead links](docs/screenshots/en/deadlinks.png)

  ![Duplicates](docs/screenshots/en/duplicates.png)

### Unified design tokens and interaction

- A single `ui/tokens.css` token system (colors / panels / radii / font stack) plus a shared `ui-*` control library (buttons / inputs / switches / tables / modals) across home, settings, editor and transfer pages
- Every page uses the same rounded frame layout (`PageFrame`); greeting and date/time sit in the top title row; the footer is centered and pinned to the bottom
- **No native browser dialogs**: `alert/confirm/prompt` are entirely replaced by in-page modals + toast feedback; destructive actions always require confirmation
- Customizing the accent color takes one variable — `color-mix` derives the soft tones automatically

### AI integration / third-party API

- The standalone **AI Integration** page: one-switch toggle, token viewing and regeneration — no config file editing
- Full CRUD under `/api/*`: list, dedupe, create, update, move and delete bookmarks/apps, plus batch operations
- Bearer token auth, auto-generated and persisted to `.flare-api-token`, or pinned via `FLARE_API_TOKEN`
- Built for shortcuts, browser extensions and AI agents; the API refuses to create private items in no-login mode
- The page ships a **token copy button**, **curl examples** generated for the current instance address, and a **one-click skill package download** (`/api/skill.zip`: SKILL.md integration guide + Python/Node clients — hand it to an AI agent and it can integrate directly)
- **Recycle bin**: anything deleted anywhere (API / editor / home menu / dead-link cleanup / duplicate cleanup / import replacement) lands here first — no auto-expiry, capped at 500 entries; the standalone recycle bin page supports filtering by source, cleanup by age, batch restore and purge; restoring recreates the original category if it was deleted; stored in a separate `recyclebin.yml`
- API documentation: [`docs/api.md`](docs/api.md)

  ![AI Integration](docs/screenshots/en/settings-ai.png)

  ![Recycle bin](docs/screenshots/en/recyclebin.png)

### Security and engineering

- **Account management as a page**: view admin info, toggle password-free mode / site visibility, tune session idle and absolute lifetimes — the service restarts itself after saving; environment-managed options are locked on the page with their source noted
- **First-run wizard** `/setup`: with PRIVATE visibility and no credentials, a web wizard creates the admin account — passwords are stored as salted **Argon2id** hashes, never plaintext
- Usability baseline: site-wide `:focus-visible` rings, 44px touch targets, `prefers-reduced-motion` support, AA-contrast accent text
- Strict CSP (`script-src` hash allowlist), CSRF protection, private-entry leak prevention, secure startup self-checks
- Private entries + no-login mode = refusal to start, with diagnostics — better down than exposed
- Unknown fields are preserved when writing the config — fully bidirectional-compatible with upstream, rollback anytime
- **Fully independent codebase**: the Go module is `github.com/modified7827/flare`; the upstream utility libraries in use (cli-kit / i18n-kit / version-kit, all Apache-2.0) are vendored under `third_party/` with licenses and provenance; upstream's weather feature is removed entirely

  ![Account & Security](docs/screenshots/en/settings-account.png)

![Appearance](docs/screenshots/en/settings-appearance.png)

## Quick start

### Docker Compose (recommended)

```bash
cd docker && docker compose up -d
```

Data lives in `docker/app`; the service listens on port `5005`.

### Pre-built image

```bash
docker run -d --name flare \
  -p 5005:5005 -v $PWD/app:/app \
  -e FLARE_DISABLE_LOGIN=1 \
  ghcr.io/modified7827/flare:latest
```

Pushing a tag triggers GitHub Actions to build and publish the image to GHCR.

### Prebuilt binaries

[Releases](https://github.com/modified7827/flare/releases) ship ready-to-run binaries for every platform (linux amd64 / arm64 / armv7, darwin amd64 / arm64, windows amd64). Download, extract, and run:

```bash
./flare --port 5005
```

### Build from source

Requires Go (version in `go.mod`):

```bash
go run build/build.go    # regenerate embedded templates/styles (required after frontend changes)
go build -o dist/flare .
```

## Usage

### Startup parameters (environment variables)

Parameters are read from environment variables or command-line flags — **flags win**.

| Environment variable | Purpose |
|---|---|
| `FLARE_PORT` | Listen port (default 5005) |
| `FLARE_USER` / `FLARE_PASS` | Login mode credentials |
| `FLARE_DISABLE_LOGIN` | Disable login (no-login mode is on by default) |
| `FLARE_OFFLINE` | Offline mode: disables everything that needs the public internet (icon fetching etc.) |
| `FLARE_EDITOR` | Online editor toggle |
| `FLARE_GUIDE` | Setup guide toggle |
| `FLARE_VISIBILITY` | Whether the homepage requires login |
| `FLARE_SESSION_IDLE_MINUTES` | Session idle timeout in minutes (default 30, 1–43200) |
| `FLARE_SESSION_ABSOLUTE_HOURS` | Session absolute timeout in hours (default 12, 1–8760) |
| `FLARE_API_TOKEN` | Pin the third-party API token (otherwise auto-generated and persisted to `.flare-api-token`) |
| `FLARE_MINI_REQUEST` | Merge page resource requests; helps rendering performance with very large bookmark sets (off by default) |

Values are `1`/`0` or `true`/`false`, e.g. `FLARE_OFFLINE=1`.

### Password login

No-login is the default (convenient for HomeLab). For password login:

```yaml
services:
  flare:
    image: ghcr.io/modified7827/flare:latest
    command: flare --disable_login=0
    environment:
      - FLARE_USER=flare        # default user is flare if unset
      - FLARE_PASS=your_password # auto-generated and printed in startup logs if unset
    ports:
      - 5005:5005
    volumes:
      - ./app:/app
```

Do **not** write passwords in plaintext in the compose file — use an `.env` file with `env_file: - .env`,
chmod the `.env` to 600 and keep it in `.gitignore`.

### Material Design Icons

The full [materialdesignicons.com](https://materialdesignicons.com/) vector set is built in.
Open `/icons/` in your browser, click to copy an icon name, and paste it into the `icon` field
in the editor or bookmark config (hyphens optional, case-insensitive). With icons enabled,
links without an MDI icon automatically fetch the site's own icon.

## Migrating from upstream

This fork uses **exactly the same data format** as upstream — no conversion needed, just swap the image.

### Compatibility (verified)

| Item | Compatibility |
|---|---|
| `apps.yml` / `bookmarks.yml` | byte-identical schema, read directly |
| `config.yml` | non-strict parsing; upstream-only keys (e.g. the `ThemeCustom` palette) cause no errors; unknown keys are preserved when the config is written |
| Bookmark icons (MDI names / URLs) | same MDI library with a legacy compatibility layer — old icon names keep working |
| Accounts | same `FLARE_USER` / `FLARE_PASS` environment variables, same defaults |
| Container layout | same `WORKDIR /app`, same port 5005 — volumes carry over |
| Private bookmarks / categories | fully compatible |

### Migration steps

```bash
# 1. Back up the data directory (out of habit — the format is identical)
cp -r /path/to/flare-data /path/to/flare-data.bak

# 2. Stop and remove the upstream container
docker rm -f flare

# 3. Start this fork's image with the same data directory
docker run -d --name flare --restart always \
  -p 5005:5005 -v /path/to/flare-data:/app \
  -e FLARE_DISABLE_LOGIN=1 \
  ghcr.io/modified7827/flare:latest
```

On first start a `.flare-security/` state directory is created automatically — no manual steps.

### Usage-scenario checklist

**1. You used no-login mode (current upstream default)** — nothing to do, behavior is identical.

**2. You used password login (the older upstream default)** — you must set
`FLARE_DISABLE_LOGIN=0` and keep your original `FLARE_USER` / `FLARE_PASS`. Otherwise the instance
runs without login — and if any bookmark is private, the service **refuses to serve (503) with
diagnostics in the log**. This protects private content from accidental exposure; follow the log instructions.

**3. You used icon auto-fill (FILLING mode)** — nothing to do. Upstream's Yandex public service is removed;
the server now fetches each site's own icon and caches it locally: intranet services get icons too, it works
offline, cached icons refresh every 7 days by default with 24-hour retry on failure — all configurable.
Icons fill in gradually in the background after migration.

**4. You used upstream's theme palettes** — appearance is now driven by three brightness modes
(dark / light / auto) plus a configurable accent color; upstream palette selections no longer affect the
look (the config data is preserved, not lost). Bookmark icon colors now follow the text color, so contrast
stays correct in both light and dark modes.

### Rolling back

The data format is bidirectionally compatible: stop the container and restart the upstream image
on the same data directory. The only additions are the `favicons/` icon cache and the `.flare-security/`
state directory — upstream ignores them, and leaving them in place is harmless.

## About performance (honestly)

**This fork is very likely slower than upstream — we have never actually benchmarked it.**

Upstream's author invested visibly in performance (request merging, resource embedding, memory control),
while this fork's changes focus on features and interaction: icon fetch scheduling, editor enhancements and
everything else were added **correctness-first**, never measured for their impact on throughput,
memory usage or startup time.

If your scenario is performance-sensitive (low-power hardware, high concurrency), prefer upstream;
this fork targets intranet / home-NAS single-user scenarios, where the feature experience usually
matters more than peak performance.

## Directory layout

```
├── docker/              deployment layer (compose / config.yml / app data / release artifacts / deploy.sh)
├── scripts/             build and export scripts
├── docs/                documentation and screenshots
├── embed/               templates and frontend assets
├── internal/            pages and business logic
├── third_party/         vendored utility libraries (cli-kit / i18n-kit / version-kit, Apache-2.0)
└── build/               build scripts (template compression, resource embedding)
```

## License

Inherits upstream [soulteary/flare](https://github.com/soulteary/flare)'s [GNU AGPL-3.0](LICENSE).
