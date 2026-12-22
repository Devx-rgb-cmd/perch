# Perch and Skimmer

**A home screen and a web browser for people who work with AI on Windows.**

Skimmer is a normal web browser that an AI can use too, in its own separate tabs. Perch is a full-screen home that shows what your AIs are doing and how much they're using, and opens everything else.

Two small programs, about 8 MB each. No account, no installer, and they send no usage data.

![An AI asks to use a site, the person allows it, and Skimmer refuses to let it type a password](docs/skimmer-demo.gif)

*Skimmer itself, recorded during a scripted run on a made-up site. The bar at the bottom shows what the AI sends and gets back. The other pictures here use made-up apps and numbers.*

## Get it

1. Download `Perch-windows-x64.zip` from [Releases](../../releases/latest) and unzip it anywhere.
2. Open `Skimmer.exe` or `Perch.exe`. Keep them in the same folder.

Only want Skimmer in Claude Desktop? Download `skimmer.mcpb` from the same page and open it with Claude Desktop.

You need 64-bit Windows 10 (version 1809 or later) or Windows 11. Both use the web engine that comes with Windows, Microsoft Edge WebView2.

The programs aren't signed, so Windows may warn you the first time. If you'd rather not trust a download, [build them yourself](#build-it).

## Skimmer, the browser

![Skimmer asking before an AI uses a new site](docs/skimmer.png)

**For you:** tabs you can drag, pin and mute, bookmarks, searchable history, private tabs, downloads and ad blocking. Import bookmarks from Chrome, Edge, Brave, Vivaldi or Opera in one click, or from a file exported by any browser. Tabs you leave alone go to sleep, then give their memory back. Your open tabs are saved as you go, and each site keeps the zoom you picked. The reading view (F9) shows an article without the clutter, in your own colors and font. To open links from other programs in Skimmer, pick **Make Skimmer my default browser** in its menu.

**For AIs:** any app that supports the [Model Context Protocol](https://modelcontextprotocol.io) can use Skimmer. For Claude Code:

```
claude mcp add --scope user skimmer -- "C:\path\to\Skimmer.exe" --mcp
```

The AI gets each page as short text with numbered links, buttons and boxes, rather than a pile of HTML or a screenshot:

```
# Tide tables
High water at Port Ness is 6:42.
[1] link "Next harbour"
[2] box "Harbour"  [3] private box (a person has to fill this in)  [4] button "Look up"
```

It has six tools: `open_page`, `read_page`, `use_page`, `look_at_page`, `list_tabs` and `close_tab`. Pages are read as soon as their words are there, without waiting for slow ads.

[![Skimmer on Glama](https://glama.ai/mcp/servers/Devx-rgb-cmd/perch/badges/score.svg)](https://glama.ai/mcp/servers/Devx-rgb-cmd/perch)

You can read through the tools on [Glama](https://glama.ai/mcp/servers/Devx-rgb-cmd/perch) before you install anything. To use them you need Skimmer on a Windows PC.

### What an AI can and can't do

- It works in its own tabs, with none of your sign-ins, unless you share a tab with it.
- Skimmer asks you before an AI uses a new site. You can allow it once, always or never, or turn AI access off.
- It can't type into password, card or security code boxes, pick files from your computer, or open files on it.
- Only programs running as your Windows user can connect. Websites and other computers can't.

These lower the risk but don't remove it. A web page can still try to trick an AI, so think before you share a tab where you're signed in.

## Perch, the home screen

![Perch's home screen](docs/perch-home.png)

- **Home:** your apps and games, open windows to switch between, how busy the computer is, and controls for volume and music. Drag apps around, take some off, or add any program.
- **Chats:** every Claude Code chat on this computer. Search what was said, read it, or carry on where you left off. Claude Code clears old chats after a while, so Perch keeps its own copies. You can turn that off.
- **Search:** start typing to open any app, window or page, or to search the web.
- **Usage:** tokens used by Claude Code, OpenCode and your local AI, counted from the logs they keep on your computer. New tokens and re-read ones are shown apart.
- **Activity:** every page an AI opened, read or clicked in Skimmer.
- **Claude Code:** the real thing in a built-in terminal, plus a screenshot gallery and pages to browse, install and manage plugins.
- **Local AI:** chat with a model running in [Ollama](https://ollama.com). It can look things up with Skimmer.
- **Discord:** Discord's own website in a tab. It only loads if you open it, and links to other sites open in Skimmer.
- **Notes:** a plain page that saves as you type.
- **Power:** lock, sleep, restart or shut down.
- **Shortcut:** Ctrl+Alt+P brings Perch up from any program, and puts it away again. You can change it in Customize.

Claude Code and Ollama are optional. Everything else works without them.

## Make it yours

![Three themes, and the Customize page](docs/customize.png)

Both programs have a **Customize** page. Pick a theme or your own colors, any font on your computer, the text size, waves, a plain color or your own picture behind it, square or round corners, and what shows on the first screen. Copy your look as a short code to share it, or use the same look in both.

## Where your things are kept

Everything is in `%LOCALAPPDATA%\Perch`: settings, history, bookmarks, notes, copies of your Claude Code chats, the AI activity log and sign-ins. Delete that folder to start fresh. Skimmer talks to the sites you visit and the search engine you choose, and the Edge engine inside it has its own connections to Microsoft, for things like SmartScreen.

## Build it

You need [Go](https://go.dev/dl/).

```
go build -trimpath -ldflags "-s -w -H windowsgui" ./cmd/skimmer
go build -trimpath -ldflags "-s -w -H windowsgui" ./cmd/perch
```

To test, run each one with `--test some-folder`. A window opens, checks itself, writes a report and screenshots to that folder, and closes. The screenshots show your own apps and open windows, so look before you share them.

| Folder | What's in it |
| --- | --- |
| `cmd/skimmer` | The browser |
| `mcp` | The AI connector |
| `cmd/skimmer-mcp` | The AI connector alone, so directories can read the tool list on Linux. The browser itself needs Windows |
| `cmd/perch` | The home screen |
| `ui` | The pages both are drawn with |
| `look` | Saves how each program looks |
| `wv`, `win` | Thin layers over WebView2 and Windows |
| `link` | How programs talk to Skimmer |

Bug reports and pull requests are welcome.

## Licence

MIT. See [LICENSE](LICENSE), and [THIRD_PARTY.md](THIRD_PARTY.md) for the work this builds on.

Not made by or connected with Anthropic, Discord, Microsoft or Ollama.
