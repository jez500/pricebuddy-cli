# PriceBuddy CLI

**Every PriceBuddy product, store, and tag from the command line — plus a local price-history brain (deals, drops, watch, lowest) the web UI can't script.**

Mirrors the full PriceBuddy REST API (products, stores, product-sources, tags, auth) with agent-native JSON output, then adds a local SQLite store and price-analytics commands built on the daily price history embedded in every product. Ask 'what's on sale', 'what dropped this week', or 'is this its lowest ever' in one call, offline, with zero extra API load.

## Install

### Go install (requires Go 1.26.3 or newer)

```bash
go install github.com/jez500/pricebuddy-cli/cmd/pricebuddy@latest
```

### Build from source

```bash
git clone https://github.com/jez500/pricebuddy-cli.git
cd pricebuddy-cli
make build      # produces ./bin/pricebuddy
# or: make install   (installs to $GOBIN)
```

### Pre-built binary

Download a pre-built binary for your platform from the [latest release](https://github.com/jez500/pricebuddy-cli/releases/latest). On macOS, clear the Gatekeeper quarantine: `xattr -d com.apple.quarantine <binary>`. On Unix, mark it executable: `chmod +x <binary>`.

## Use with Claude Desktop

This CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle — Claude Desktop's standard format for one-click MCP extension installs (no JSON config required).

To install:

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/jez500/pricebuddy-cli/releases/latest).
2. Double-click the `.mcpb` file. Claude Desktop opens and walks you through the install.
3. Fill in `PRICEBUDDY_API_TOKEN` when Claude Desktop prompts you.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles ship for macOS Apple Silicon (`darwin-arm64`) and Windows (`amd64`, `arm64`); for other platforms, use the manual config below.

<details>
<summary>Manual JSON config (advanced)</summary>

If you can't use the MCPB bundle (older Claude Desktop, unsupported platform), install the MCP binary and configure it manually.


```bash
go install github.com/jez500/pricebuddy-cli/cmd/pricebuddy-mcp@latest
```

Add to your Claude Desktop config (`~/Library/Application Support/Claude/claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "pricebuddy": {
      "command": "pricebuddy-mcp",
      "env": {
        "PRICEBUDDY_API_TOKEN": "<your-key>"
      }
    }
  }
}
```

</details>

## Authentication

PriceBuddy uses a bearer token (Laravel Sanctum personal access token). Set PRICEBUDDY_API_TOKEN to a token you created in the app, or run `pricebuddy auth login` with your email/password to issue one. Point the CLI at your instance with PRICEBUDDY_BASE_URL (e.g. http://price-buddy.lndo.site/api).

## Quick Start

```bash
# verify PRICEBUDDY_BASE_URL + PRICEBUDDY_API_TOKEN and that the server is reachable
pricebuddy doctor

# pull your products, stores, sources, and tags into the local mirror
pricebuddy sync

# see which tracked products are on sale right now
pricebuddy deals

# inspect one product's price curve over time
pricebuddy history 1

# report everything that fell in the last week
pricebuddy drops --days 7

```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Local price intelligence
- **`history`** — View a product's full daily price history as a time series with min/max/avg, current, and trend.

  _Reach for this to reason about one product's price over time instead of parsing nested price_cache yourself._

  ```bash
  pricebuddy history 1 --agent --select points.date,points.price
  ```
- **`deals`** — Surface tracked products whose current price is at or below their notify_price / notify_percent threshold.

  _Use for 'is anything I track on sale right now' without paging the API per product._

  ```bash
  pricebuddy deals --agent
  ```
- **`drops`** — Find products whose price fell over the last N days, using embedded history across the whole watch list at once.

  _Use for a time-windowed 'what fell this week' report; use deals for threshold buy-signals._

  ```bash
  pricebuddy drops --days 7 --agent
  ```
- **`watch`** — Review favourited products with current price and distance to each notify target, sorted by closeness to trigger.

  _Use to glance at your starred items and see which are closest to firing an alert._

  ```bash
  pricebuddy watch --json
  ```
- **`lowest`** — Compute the historical minimum per store and flag whether the current price matches the lowest ever seen.

  _Use to judge whether the current price is actually a good deal versus its own history._

  ```bash
  pricebuddy lowest 1
  ```
- **`since`** — Digest of price moves across all tracked products since a time window (e.g. 7d, 2w).

  _Use for a recent-activity summary; use history for one product's full curve._

  ```bash
  pricebuddy since 7d --agent
  ```

## Recipes


### What's on sale right now

```bash
pricebuddy deals --agent
```

Lists tracked products at or below their notify threshold in agent-readable JSON.

### Just the price series

```bash
pricebuddy history 1 --agent --select points.date,points.price
```

Returns only the date/price points for product 1, dropping the verbose per-store envelope.

### Weekly drop report

```bash
pricebuddy drops --days 7 --json
```

Every product whose price fell in the last seven days.

### Find a new source to track

```bash
pricebuddy product-sources search-all ipad --json
```

Search the configured product sources for a query.

### Offline full-text search

```bash
pricebuddy search ipad --data-source local
```

Search the synced local mirror with no API call.

### Preview a URL before tracking it

```bash
pricebuddy meta-extract https://example.com/product --agent
```

Returns the title, price, image, description and availability PriceBuddy would scrape — without creating a product. Add `--store-file strategy.json` to dry-run a custom scrape strategy before saving the store.

### Should I buy this now?

```bash
pricebuddy insights 3 --plain
```

Server-computed verdict for one product: deal score, current price vs its history (percentile, lowest/highest), per-store win rates, cheapest months, and target progress. Use `--agent` for the full JSON tree, or `--select insights.dealScore` for just the verdict.

### Pause checks while something's out of stock

```bash
pricebuddy products pause 12
pricebuddy products set-interval 12 3600   # or: --clear to follow the global schedule
pricebuddy products resume 12
```

## Usage

Run `pricebuddy --help` for the full command reference and flag list.

## Commands

### insights

- **`pricebuddy insights <product>`** - Show server-computed price insights for a product: the deal-score buy/wait verdict, how the current price ranks against its own history (percentile), per-store win rates, cheapest months, and progress toward your notify target. Accepts a numeric id or a title substring. Add `--plain` for a human summary or `--agent` for the full JSON tree.

### meta-extract

- **`pricebuddy meta-extract <url>`** - Extract title, price, image, description and availability from a product URL without saving anything. Pass `--store-file <json>` to test a custom store scrape strategy, or `--stdin` to supply the full request body. Requires a token with the `meta-extraction:extract` ability.

### pricebuddy-auth

Manage pricebuddy auth

- **`pricebuddy pricebuddy-auth login`** - Login
- **`pricebuddy pricebuddy-auth logout`** - Logout

### product-sources

Manage product sources

- **`pricebuddy product-sources create`** - Create Product Source
- **`pricebuddy product-sources delete`** - Delete Product Source
- **`pricebuddy product-sources detail`** - Show Product Source
- **`pricebuddy product-sources pagination`** - List of Product Sources
- **`pricebuddy product-sources search-all`** - Search all Product Sources
- **`pricebuddy product-sources update`** - Update Product Source

### products

Manage products

- **`pricebuddy products create`** - Create Product
- **`pricebuddy products delete`** - Delete Product
- **`pricebuddy products detail`** - Show Product
- **`pricebuddy products pagination`** - List of Products
- **`pricebuddy products update`** - Update Product
- **`pricebuddy products pause <id>`** - Pause price checks for a product
- **`pricebuddy products resume <id>`** - Resume price checks for a product
- **`pricebuddy products set-interval <id> <seconds>`** - Set a custom check interval (or `--clear` to follow the global schedule)
- **`pricebuddy products notify-in-stock <id> <on|off>`** - Toggle back-in-stock notifications

### stores

Manage stores

- **`pricebuddy stores create`** - Create Store
- **`pricebuddy stores delete`** - Delete Store
- **`pricebuddy stores detail`** - Show Store
- **`pricebuddy stores pagination`** - List of Stores
- **`pricebuddy stores update`** - Update Store

### tags

Manage tags

- **`pricebuddy tags create`** - Create Tag
- **`pricebuddy tags delete`** - Delete Tag
- **`pricebuddy tags detail`** - Show Tag
- **`pricebuddy tags pagination`** - List of Tags
- **`pricebuddy tags update`** - Update Tag


## Output Formats

```bash
# Human-readable table (default in terminal, JSON when piped)
pricebuddy pricebuddy-auth login --email user@example.com

# JSON for scripting and agents
pricebuddy pricebuddy-auth login --email user@example.com --json

# Filter to specific fields
pricebuddy pricebuddy-auth login --email user@example.com --json --select id,name,status

# Dry run — show the request without sending
pricebuddy pricebuddy-auth login --email user@example.com --dry-run

# Agent mode — JSON + compact + no prompts in one flag
pricebuddy pricebuddy-auth login --email user@example.com --agent
```

## Agent Usage

This CLI is designed for AI agent consumption:

- **Non-interactive** - never prompts, every input is a flag
- **Pipeable** - `--json` output to stdout, errors to stderr
- **Filterable** - `--select id,name` returns only fields you need
- **Previewable** - `--dry-run` shows the request without sending
- **Explicit retries** - add `--idempotent` to create retries and `--ignore-missing` to delete retries when a no-op success is acceptable
- **Confirmable** - `--yes` for explicit confirmation of destructive actions
- **Piped input** - write commands can accept structured input when their help lists `--stdin`
- **Offline-friendly** - sync/search commands can use the local SQLite store when available
- **Agent-safe by default** - no colors or formatting unless `--human-friendly` is set

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Health Check

```bash
pricebuddy doctor
```

Verifies configuration, credentials, and connectivity to the API.

## Configuration

Config file: `~/.config/pricebuddy/config.toml`

Static request headers can be configured under `headers`; per-command header overrides take precedence.

Environment variables:

| Name | Kind | Required | Description |
| --- | --- | --- | --- |
| `PRICEBUDDY_API_TOKEN` | per_call | Yes | Set to your API credential. |

### agentcookie (optional)

If you use agentcookie to sync secrets across machines, this CLI auto-adopts agentcookie-managed credentials with no extra setup. When the daemon writes to this CLI's config, `pricebuddy doctor` reports `agentcookie: detected` and `auth-status` labels the source as `agentcookie`. Skip this section if you don't use agentcookie - the CLI works the same as any other.

## Releasing

Releases are automated with [GoReleaser](https://goreleaser.com/) via GitHub Actions. Pushing a semver tag (`v*`) to `github.com/jez500/pricebuddy-cli` triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which runs the tests and then builds and publishes cross-platform archives (`darwin`, `linux`, `windows` for `amd64`/`arm64`) plus `checksums.txt` to a new GitHub Release.

```bash
git tag v1.0.0
git push origin v1.0.0
```

To preview the build locally without publishing:

```bash
goreleaser release --snapshot --clean
```

## Troubleshooting
**Authentication errors (exit code 4)**
- Run `pricebuddy doctor` to check credentials
- Verify the environment variable is set: `echo $PRICEBUDDY_API_TOKEN`
**Not found errors (exit code 3)**
- Check the resource ID is correct
- Run the `list` command to see available items

### API-specific
- **401 Unauthorized** — Set PRICEBUDDY_API_TOKEN to a valid Sanctum token, or run `pricebuddy auth login`.
- **connection refused or 404 on every call** — Set PRICEBUDDY_BASE_URL to your instance API root, e.g. export PRICEBUDDY_BASE_URL=http://price-buddy.lndo.site/api
- **history/deals/drops return nothing** — Run `pricebuddy sync` first to populate the local mirror.
