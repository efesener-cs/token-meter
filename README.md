# Token Meter

A GTK4 dashboard and GNOME Shell indicator for local Codex token usage, active work time, and estimated API cost. The dashboard shows totals, input, cached input, cache writes, output, and model-by-model cost estimates. The panel shows today's usage. Both refresh every minute and offer manual refresh.

## Run locally

Install Go 1.22 or newer, Make, GJS, GTK4, and libadwaita 1.4 or newer. Run `make run` to open the dashboard from the checkout.

```sh
make install
```

Open **Token Meter** from the application menu. The install puts the app and collector in the current user's XDG data directory.

## GNOME Shell extension

On GNOME Shell 51, build the extension and install the app and collector for your user.

```sh
make install extension
gnome-extensions install build/token-meter@efesener-cs.shell-extension.zip
gnome-extensions enable token-meter@efesener-cs
```

If the current GNOME session does not see the extension after installation, log out and back in before enabling it. After updating an enabled extension, log out and back in to load the installed version. Click the indicator to see the totals for today, the last seven calendar days, and all time, or to open the dashboard. Run `gnome-extensions disable token-meter@efesener-cs` to hide the indicator.

## Usage and estimates

The Go collector reads token counters and model identifiers from `sessions` and `archived_sessions` under `CODEX_HOME` or `~/.codex`. It calculates changes in cumulative counters and deduplicates matching timestamped records across rollouts. The day starts at midnight in the collector's local time zone. The collector runs locally and requires no API key. You can inspect its JSON output with `build/token-meter` or point it at a different Codex directory with `--codex-home`.

Active work time measures elapsed time during completed and interrupted Codex turns, including tool execution. Waiting between turns is excluded. Parallel turns count once for the time they overlap. A turn still in progress contributes after its completion or interruption is recorded. If a turn spans midnight, its time is split at the local date boundary.

Estimates use the [OpenAI Standard API text rates](https://developers.openai.com/api/docs/pricing) verified on November 25, 2026, including the long-context rate when applicable. Cached input and cache writes are subsets of input, and reasoning tokens are included in output. Cache-write pricing assumes 30-minute retention. Tool fees, other processing tiers, residency surcharges, and subscription billing are outside the estimate. Totals cover the local logs available to the collector. Usage without a supported model price stays in token totals, and the app marks the USD estimate as partial.

GJS runs the GTK dashboard and the GNOME panel indicator. Both call the same Go collector as a subprocess and display its aggregate JSON output.
