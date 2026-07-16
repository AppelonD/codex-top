# codex-top

> A terminal dashboard for OpenAI Codex CLI users.

`codex-top` is an open source terminal dashboard that provides insight into
your local Codex usage.

The goal is to restore the confidence that many users had with the previous
5-hour usage indicator by combining official Codex rate-limit information with
locally available session statistics.

## Features

Current features:

- View remaining weekly Codex quota
- View weekly reset time
- View today's activity
- Show latest token usage
- Show session token totals

Planned features:

- Live dashboard (`--watch`)
- Usage history
- Hourly and daily trends
- Session statistics
- Model statistics (Sol / Terra / Luna)
- Export to CSV
- Optional TUI mode

## Screenshot

Coming soon.

## Installation

### Build from source

```bash
git clone https://github.com/<your-user>/codex-top.git
cd codex-top
go build -o codex-top ./cmd/codex-top
```

Run:

```bash
./codex-top
```

## Requirements

- Go 1.24 or newer
- OpenAI Codex CLI
- Local Codex session data (`~/.codex`)

## Project Status

This project is currently under active development.

The first milestone focuses on reading existing local Codex session data and
displaying useful statistics in a simple terminal interface.

## Privacy

`codex-top` only reads information stored locally by Codex.

No prompts, responses, or telemetry are sent anywhere.

On each run, `codex-top` stores a small history record containing only the
observed quota percentage, timestamp, window duration, and reset time. The
history is stored at `~/.local/share/codex-top/history.jsonl`, or under
`$XDG_DATA_HOME` when that variable is set. It never stores prompts, responses,
session content, authentication data, or raw Codex events.

## License

MIT License
