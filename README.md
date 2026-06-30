# PriceBuddy CLI

Command-line access for [PriceBuddy](https://github.com/jez500/pricebuddy), the open source, self-hosted price tracker.

PriceBuddy is great when you want a web UI for tracking products, comparing stores, and getting notified when something hits the right price. This CLI gives the same system a fast shell interface: useful for humans who live in terminals, and even better for agents that need structured, scriptable access to a PriceBuddy instance.

Use it to search your tracked products, inspect price history, test product URLs, sync a local mirror, ask whether something is actually a good deal, or expose PriceBuddy to Claude Desktop through MCP.

## What it can do

- Talk to the PriceBuddy REST API for products, stores, product sources, tags, auth, analytics, exports and imports.
- Keep a local SQLite mirror so common searches and price-history questions can run quickly, with less API traffic.
- Turn PriceBuddy's price history into useful answers: deals, drops, lows, trends, target progress and buy/wait insight.
- Emit clean JSON for scripts and agents with `--agent`, `--json` and `--select`.
- Dry-run writes before sending them, and require explicit confirmation for destructive actions.
- Run as an MCP server, including a one-click Claude Desktop `.mcpb` bundle.

## Install

### Go install

Requires Go 1.26.3 or newer.

```bash
go install github.com/jez500/pricebuddy-cli/cmd/pricebuddy@latest
```

### Pre-built binary

Download a binary for your platform from the [latest release](https://github.com/jez500/pricebuddy-cli/releases/latest).

On macOS, clear the Gatekeeper quarantine:

```bash
xattr -d com.apple.quarantine <binary>
```

On Linux and macOS, make it executable:

```bash
chmod +x <binary>
```

### Build from source

```bash
git clone https://github.com/jez500/pricebuddy-cli.git
cd pricebuddy-cli
make build      # produces ./bin/pricebuddy
# or: make install
```

## Connect to PriceBuddy

Point the CLI at your PriceBuddy API and provide a Laravel Sanctum personal access token.

```bash
export PRICEBUDDY_BASE_URL="https://pricebuddy.example.com/api"
export PRICEBUDDY_API_TOKEN="pb_your_token_here"

pricebuddy doctor
```

You can also log in with your PriceBuddy email/password and let the API issue a token:

```bash
pricebuddy pricebuddy-auth login --email user@example.com --password '...'
```

## Quick start

```bash
# Check config, auth and API connectivity
pricebuddy doctor

# Pull products, stores, sources and tags into the local mirror
pricebuddy sync

# Show tracked products that have crossed their notify threshold
pricebuddy deals --agent

# Ask whether product 3 looks like a buy right now
pricebuddy insights 3 --plain

# Show every tracked product that dropped in the last week
pricebuddy drops --days 7 --json
```

## A few useful examples

### "Is anything worth buying today?"

```bash
pricebuddy deals --agent --select id,title,current_price,notify_price,url
```

Returns agent-readable JSON for products that have hit your target price.

### "Is this actually the lowest price?"

```bash
pricebuddy lowest 12
pricebuddy history 12 --agent --select points.date,points.price
```

Use `lowest` for the answer and `history` when you want the curve behind it.

### "What changed this week?"

```bash
pricebuddy since 7d --agent
pricebuddy drops --days 7 --json
```

Good for weekly digests, Slack reports, or an agent deciding what to surface.

### "Can PriceBuddy read this product page?"

```bash
pricebuddy meta-extract https://example.com/product --agent
```

Extracts title, price, image, description and availability without creating a product. Add `--store-file strategy.json` to test a custom scrape strategy before saving it.

### "Find and track something new"

```bash
pricebuddy product-sources search-all "ipad" --json
pricebuddy products create --title "iPad" --url "https://example.com/ipad" --agent
```

Search configured product sources, then create a tracked product from the shell.

## Built for agents

Most CLIs are friendly to humans and awkward for agents. PriceBuddy CLI tries to be both.

Use `--agent` when another program is calling it. It switches to JSON, removes colour and formatting, avoids prompts, and keeps output compact.

```bash
pricebuddy products pagination --agent --select id,title,current_price
```

Other agent-friendly behaviour:

- `--dry-run` previews API writes without sending them.
- `--select` returns only the fields you need.
- Errors go to stderr and use stable exit codes.
- Local search can use the synced SQLite mirror with `--data-source local`.
- Mutating commands can use `--yes --no-input` once the caller has inspected the side effects.

## Use with Claude Desktop

PriceBuddy CLI ships an [MCPB](https://github.com/modelcontextprotocol/mcpb) bundle for Claude Desktop. It lets Claude call PriceBuddy tools without hand-editing JSON config.

1. Download the `.mcpb` for your platform from the [latest release](https://github.com/jez500/pricebuddy-cli/releases/latest).
2. Double-click it and follow Claude Desktop's install flow.
3. Provide `PRICEBUDDY_API_TOKEN` when prompted.

Requires Claude Desktop 1.0.0 or later. Pre-built bundles currently ship for macOS Apple Silicon and Windows amd64/arm64.

<details>
<summary>Manual MCP config</summary>

Install the MCP server binary:

```bash
go install github.com/jez500/pricebuddy-cli/cmd/pricebuddy-mcp@latest
```

Add it to Claude Desktop's config:

```json
{
  "mcpServers": {
    "pricebuddy": {
      "command": "pricebuddy-mcp",
      "env": {
        "PRICEBUDDY_BASE_URL": "https://pricebuddy.example.com/api",
        "PRICEBUDDY_API_TOKEN": "<your-token>"
      }
    }
  }
}
```

</details>

## Documentation

The full CLI guide, command groups, output formats, configuration notes, release process and troubleshooting live in the PriceBuddy docs:

- [PriceBuddy CLI documentation](https://pricebuddy.jez.me/cli.html)
- [PriceBuddy REST API documentation](https://pricebuddy.jez.me/api.html)
- [PriceBuddy project](https://github.com/jez500/pricebuddy)

Run `pricebuddy --help` or `pricebuddy <command> --help` for the command reference generated by your installed version.

## Troubleshooting

```bash
pricebuddy doctor
```

Start there. It checks your API URL, token, config file and server connectivity.

Common fixes:

- `401 Unauthorized`: set `PRICEBUDDY_API_TOKEN` to a valid Sanctum token, or run `pricebuddy pricebuddy-auth login`.
- Connection refused or API-wide 404s: check `PRICEBUDDY_BASE_URL`; it should point at the API root, for example `https://pricebuddy.example.com/api`.
- Empty local analytics (`deals`, `drops`, `history`, `lowest`): run `pricebuddy sync` first.

## License

See the repository license.
