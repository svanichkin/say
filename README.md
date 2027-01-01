# Say

Say is a voice and video call app with no server in between. Each Say carries
its own [Yggdrasil](https://yggdrasil-network.github.io/) node (via
[ygg](https://github.com/svanichkin/ygg)): your address is made from your key,
every call is end-to-end encrypted, and it goes straight between the two
machines whenever the network allows. There is no account to make and nobody
in the middle who could keep your calls, your contacts or your address.

Say is two programs: **Say**, the window (macOS, Windows, Plan 9), and
**say**, the terminal utility (any terminal on macOS, Linux, the BSDs,
Windows and Plan 9, over SSH too). The same calls, menus and keys in both.

![A call in the window](docs/images/gui-call.png)

The same call in a terminal, the video drawn in text cells:

![A call in a terminal](docs/images/term-call.png)

## Highlights

- **No server, no account.** Give someone your address and they can call
  you. Your contacts are your system's address book or a folder of vCards.
- **[Sync your devices](docs/contacts.md#syncing-your-devices).** Open
  **Settings → Sync → +** to link a device with a one-time QR code or
  text code. Choose whether to share Say contacts and your profile,
  appearance, and voice settings. Other address book entries stay out of
  Say sync.
- **Ghost mode.** A call that gives the other side nothing of you but your
  address: your voice replaced, your eyes or your face covered, no direct
  link and so no IP address, no contact card, no computer name, no version.
  See [Ghost mode](#ghost-mode) below.
- **Its own video codec.** [Babe](https://github.com/svanichkin/Babe) sends
  only what changed in the picture: tens of kilobits a second for a person
  talking, a few hundred bytes a second for a still one; a frame the camera
  hardly changed is not sent.
- **Light voice.** AMR-NB at 4.75 kbit/s by default (Opus or G.722 if you
  like), with the system's echo cancellation and noise suppression on macOS
  and Windows.
- **Built for bad networks.** The send rate follows the path as WebRTC's
  does, a lost packet costs only itself, and NAT hole punching finds a
  direct link.
- **Offline sync.** Linked devices can find each other on a local network
  between calls, even without internet access. You can turn off local discovery.
- **Chat and files** during a call, as fast as the path allows: a file is asked about before it comes, and either side can stop it.
- **No one sees whether you are online**: Say asks no one and tells no one.
  A call goes to all of a person's devices at once and rings before it is
  answered.
- **One interface everywhere**: the same menus, keys, colours and short menu
  sounds in the window and in a terminal, in 40 languages. On macOS Say
  lives in the menu bar (or the Dock, if you like).

## Install

Package managers install the terminal utility `say`; the window (Say.app,
Say.exe, Say) is on the [Releases](https://github.com/svanichkin/say/releases)
page (see below).

On macOS with Homebrew:

```sh
brew install svanichkin/tap/say
```

`say` goes into Homebrew's bin (`/opt/homebrew/bin` or `/usr/local/bin`),
which comes before the system's text-to-speech `/usr/bin/say`. `brew
upgrade` brings new releases; `brew uninstall say` removes it.

On Windows with winget (built into Windows 10 and 11):

```powershell
winget install svanichkin.Say
```

It puts `say.exe`, the terminal utility, on your `PATH`: `say` in a console
works in it. The window, `Say.exe`, is its own download (below). There is no
Start menu shortcut (winget's portable packages make none). `winget upgrade svanichkin.Say` brings new releases;
`winget uninstall svanichkin.Say` removes it.

On Debian, Ubuntu, Fedora and others with apt or dnf (amd64, arm64, armv7):

```sh
curl -fsSL https://svanichkin.github.io/packages/install.sh | sudo sh
```

It adds Say's signed package repository and installs `say` with a launcher
in the desktop's menu; `sudo apt upgrade` / `sudo dnf upgrade` bring new
releases, `sudo apt remove say` / `sudo dnf remove say` removes it. The
package conflicts with GNUstep's `gnustep-gui-runtime`, which has its own
`/usr/bin/say`.

Download your system's build from
[Releases](https://github.com/svanichkin/say/releases):

**`say-gui-…` is Say with a window: take this one.** `say-terminal-…` is the
`say` command, which runs inside a terminal.

| System | Window (GUI) | Terminal |
| --- | --- | --- |
| macOS (Apple silicon and Intel) | `say-gui-macos.zip`: `Say.app`, one for both processors, signed and notarized; move it to Applications | `say-terminal-macos.tar.gz`: `say` |
| Windows (on ARM too, as x64) | `say-gui-windows-amd64.zip`: `Say.exe` | `say-terminal-windows-amd64.zip` (or `.tar.gz`): `say.exe` |
| Linux (amd64, arm64) | `say-gui-linux.tar.gz`: `Say` (it starts the build for this processor, `Say-amd64` or `Say-arm64`), for GTK 4.14 and libadwaita 1.5 or later (Ubuntu 24.04, Debian 13, Fedora 40) | `say-terminal-linux-<arch>.tar.gz`: `say` |
| FreeBSD (amd64) | `say-gui-freebsd-amd64.tar.gz`: `Say`, with the packages `gtk4` and `libadwaita` | `say-terminal-freebsd-amd64.tar.gz`: `say` |
| Linux (armv7), OpenBSD, NetBSD (amd64) | — (not yet) | `say-terminal-<system>-<arch>.tar.gz`: `say` |
| Plan 9 (amd64, 386, arm) | `say-gui-plan9-<arch>.tar.gz`: `Say`, in a rio window of its own | `say-terminal-plan9-<arch>.tar.gz`: `say`, in `vt` |
| Android | `say-android.apk` | — |
| iPhone, iPad | [the App Store](https://apps.apple.com/app/id6844020626) (`say-ios.ipa` in the release is not signed: AltStore or Sideloadly sign it with your Apple ID) | — |

On Linux, `amd64` runs on any x86-64 CPU and `amd64-v3` is faster on one
with AVX2 (the install script picks).

You can also use the install script, which puts the terminal utility `say`
on your `PATH`:

```sh
curl -fsSL https://raw.githubusercontent.com/svanichkin/say/main/scripts/install-release.sh | bash
```

It installs to `/usr/local/bin` on macOS (ahead of the system's text-to-speech
`/usr/bin/say`), to `~/.local/bin` on Linux and BSD, and to
`%USERPROFILE%\AppData\Local\Programs\say` on Windows (MSYS, Git Bash).
`INSTALL_DIR`, `VERSION` and `REPO` override the place, the tag and the
repository.

To build Say yourself, see [Building](docs/building.md). (The `say` package in
the AUR is an old 0.1.3, no longer kept up.)

Say 3 calls and answers Say 3 only: its handshake and its video changed, and
older versions cannot show its picture. Update both sides.

## First call

1. Start Say. The first time, a few steps come first: Say in one line and
   **Start**; access to the address book (refused, or where there is none:
   the folder Say keeps cards in, which you may change, or the system's
   book); who you are (the card the system knows as yours, **Is this you?**,
   or one chosen from your cards, searched by name, or a new one with a
   photo and a name); who sees your photo, everyone or only your contacts.
   Then the home screen opens with **Contacts**, the field **Call an
   address** and **Settings**. **Settings → Profile** changes your card and
   who sees your photo later.
2. Open **Invite a friend** and select **+**. In the classic interface,
   enter a name or choose a limit and leave the form. Open the invitation
   and share its link or QR code with your friend.
3. Your friend opens the invitation or pastes the link into **Call an
   address** and calls you. Choose **Accept the call** to answer.
   To link your own devices, open **Settings → Synchronization**.

![The home screen](docs/images/gui-contacts.png)

From a terminal you can call straight away: `say 200:abcd:…`, or
`say "Jordan Lee"` for a contact.

## Ghost mode

Choose **Call in ghost mode** for a call, or **Accept the call in ghost mode**
for one coming in. While you are in it, the other side gets:

- **not your voice**: your speech goes out through a synthetic voice, the
  words kept, your voice gone. **Settings → Ghost mode → Voice** chooses it
  (**Ghost**, **Robot**, or one of your own) and tunes it, heard as you
  tune it, on a sample voice or a recording of yours.
- **not your eyes**: your eyes, or your whole face, are covered by a
  rectangle (black, your colour, noise or a mosaic) in the camera's frame
  before it leaves your machine. A face Say cannot read for sure (turned,
  half seen) is covered whole; a frame with no face found is not sent, the
  last covered one stands in for it. **Settings → Appearance**
  shows your own camera covered as the other side will see it.
- **not your address**: no direct link is made, so neither side learns the
  other's IP address; no contact cards, no computer name and no Say version
  go either way.

| Voice | Appearance |
| --- | --- |
| ![The ghost voice and its settings](docs/images/gui-ghost-voice.png) | ![Your camera, covered](docs/images/gui-ghost-look.png) |

More in [Calls](docs/calls.md#ghost-mode) and [Menus and keys](docs/menus.md).

## Documentation

- [Menus and keys](docs/menus.md): the home screen and how every menu works
- [Calls](docs/calls.md): dialling, answering, ghost mode, the call view,
  chat and files
- [Contacts](docs/contacts.md): the address book or a vCard folder, your card,
  cards sent in a call
- [Window, tray and terminal](docs/window.md): the two programs, hiding and
  quitting, the tray, video effects
- [Command line](docs/options.md): every option, the configuration files
- [How it works](docs/network.md): Yggdrasil, direct calls, rate control, the
  codecs (Babe for video), protocol versions
- [Building](docs/building.md): from source, debug builds, the macOS app,
  releases, these screenshots

## License

Copyright (c) 2025–2026 s.vanichkin

Say is dual-licensed:

- **AGPL-3.0-only** ([LICENSE](LICENSE)): free to use, change and distribute.
  If you distribute a program with Say in it, or let people use a changed Say
  over a network, you must offer them the source of the whole program under the
  AGPL.
- **Commercial licence** ([COMMERCIAL.md](COMMERCIAL.md)) for closed-source
  products: s.vanichkin@me.com.

### Donate

Monero 41uoDd1PNKm7j4LaBHHZ77ZPbEwEJzaRHhjEqFtKLZeWjd4sNfs3mtpbw1mcQrnNLBKWSJgui9ELEUz217Ui6kF13SmF4t5

## Call passes

[Protocol 27](https://github.com/svanichkin/sayproto/blob/main/docs/asking.md#12-call-passes)
adds personal passes after answer. Protocol 26 supports invitation proofs.
Linked devices share pass records when contact sync is enabled.
