# Third-party notices

## Go modules compiled into the steelgate binary

Listed from `go version -m` of the release build. Each module's license text is in its source repository and in the Go module cache.

| Module | Version | License |
|---|---|---|
| github.com/atotto/clipboard | v0.1.4 | BSD-3-Clause |
| github.com/aymanbagabas/go-osc52/v2 | v2.0.1 | MIT |
| github.com/charmbracelet/bubbles | v1.0.1 | MIT |
| github.com/charmbracelet/bubbletea | v1.3.11 | MIT |
| github.com/charmbracelet/colorprofile | v0.4.1 | MIT |
| github.com/charmbracelet/lipgloss | v1.1.1 | MIT |
| github.com/charmbracelet/x/ansi | v0.11.6 | MIT |
| github.com/charmbracelet/x/cellbuf | v0.0.15 | MIT |
| github.com/charmbracelet/x/term | v0.2.2 | MIT |
| github.com/clipperhouse/displaywidth | v0.9.0 | MIT |
| github.com/clipperhouse/stringish | v0.1.1 | MIT |
| github.com/clipperhouse/uax29/v2 | v2.5.0 | MIT |
| github.com/dustin/go-humanize | v1.1.0 | MIT |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause |
| github.com/lucasb-eyer/go-colorful | v1.3.0 | MIT |
| github.com/mattn/go-isatty | v0.0.24 | MIT |
| github.com/mattn/go-runewidth | v0.0.19 | MIT |
| github.com/muesli/ansi | v0.0.0-20230316100256-276c6243b2f6 | MIT |
| github.com/muesli/cancelreader | v0.2.2 | MIT |
| github.com/muesli/termenv | v0.16.0 | MIT |
| github.com/ncruces/go-strftime | v1.1.0 | MIT |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause |
| github.com/rivo/uniseg | v0.4.7 | MIT |
| github.com/xo/terminfo | v0.0.0-20220910002029-abceb7e1c41e | MIT |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause |
| modernc.org/libc | v1.80.1 | BSD-3-Clause |
| modernc.org/mathutil | v1.7.1 | BSD-3-Clause |
| modernc.org/memory | v1.12.1 | BSD-3-Clause |
| modernc.org/sqlite | v1.64.0 | BSD-3-Clause |
| mvdan.cc/sh/v3 | v3.15.0 | BSD-3-Clause |

## Skill catalog (not redistributed)

Steelgate does not include or redistribute catalog skills. `steelgate catalog update` downloads them on your machine from the pinned upstream release of [sickn33/agentic-awesome-skills](https://github.com/sickn33/agentic-awesome-skills): code and tooling under the MIT License, written content under Creative Commons Attribution 4.0 International, and individual skills under the licenses their upstream sources state. Every loaded skill is printed with its source.

## Reference

The one-line installer experience was inspired by the convenience of one-command install scripts in general; no code from other projects is included.
