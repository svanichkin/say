# Window, tray and terminal

[Documentation](README.md) › Window, tray and terminal

Say is two programs with the same interface: **Say**, the window, and
**say**, the terminal utility. The window shows the video as a picture with
an effect over it, neon frames and a glow, faint waves behind them; the
terminal draws the video in
text cells and the frames in lines.

## Two programs

| Program | Where | Draws in |
| --- | --- | --- |
| `Say` (`Say.app` on macOS, `Say.exe` on Windows) | macOS, Windows, Linux (GTK 4.14, libadwaita 1.5), Plan 9 (a rio window of its own, drawterm too) | a window of its own: pixels, the tray, the system's file choosers |
| `say` | any terminal: macOS, Linux, the BSDs, Windows' console, Plan 9's `vt` (16 colours), over SSH | the terminal's text cells |

Why two: what draws them differs, not the system. A terminal is there
almost everywhere, a window not; and on Windows a program is either a
console program or a windowed one (say.exe and Say.exe). The terminal
utility carries no window code, so it is smaller and runs where there is no
screen.

On Windows `say.exe` started with a double click reopens itself in Windows
Terminal (`-nowt` keeps the classic console). Elsewhere, started without a
terminal (a launcher, a file manager), it opens one.

The window opens where it was closed, at the same size (kept in
`config-window.json` beside the configuration). The classic and the system
look share that place, so switching between them leaves the window where it
was; on Windows and Linux it also goes on filling the screen. On Wayland a window
is not told where it stands: only its size is shared.

## Hiding and quitting (window)

- `x` in the first column of the home menu, and the window's own close
  button, hide the window. Say keeps running and waits for calls. The close
  button during a call hangs up, and while a call is dialled cancels it. A
  call coming in brings the window back (in the system look, a
  notification: see the tray); so does a click on the Dock icon or
  **Open Say** in the tray.
- Cmd+Q (macOS), **Quit** in the Dock's or the tray's menu, or Ctrl+C quit.
- On Windows closing the window hides it: Say stays in the notification area
  waiting for calls.
- In the terminal utility, `x` in the first column quits.

## The tray

Say lives in the tray: an icon in the menu bar, and one in the Dock only
while the window is open (hidden, Say leaves the Dock). On Windows Say's
icon is in the notification area: a click opens Say, its right-click menu
has **Open Say** and **Quit**.

**Settings → Interface** is the look of Say's window (on macOS the menu under the tray's icon is the same panel in either look):

- **Classic**: Say's window itself, its menu in Say's own look (the window
  is that look; nothing else draws it). On macOS a click on the tray's icon
  shows Say's menu under it, as in **System**; **Open Say** in it opens
  Say's window.
- **System**: Say's menu under the icon, the same as the window's, in
  macOS's own look: a panel of native rows, the contacts (a green or red dot
  before each), the settings, then **Open Say** and **Quit**; `<`, `+`, `−`
  and `x` at the bottom, a long list scrolls. In
  **Appearance** your camera's picture stands over that menu.

  Say's window is then macOS's own too: the iPhone's and iPad's screens
  (the same SwiftUI files) in a Mac window, the tabs Contacts, Call and
  Settings in its title bar. A call is dialled, talked and chatted in it
  as on an iPad. A call coming in is a macOS notification with **Accept**,
  **Accept in ghost mode** and **Decline**, the ring Say's own; a click on
  it opens the window with the same three answers, and without the
  permission to notify the window opens by itself.

  On Windows the system look is a window of Windows' own controls, laid
  out as the Mac's: the tabs (Contacts, Call, Settings) along the top, the
  tab's parts in a list at the left, the chosen one at the right in rows. A switch is a toggle, a choice made has a check,
  a row that opens another has a … button that opens it (the row itself
  only does what it does, as on the Mac and the phones; Linux the same). People's faces take the shape
  chosen in **Face shape**, their initials when there is no picture. A call
  dialled, ringing or on fills the window: faces, video, switches, chat. An
  incoming call also shows Windows' notification.

  A narrow window (under 600 points; it can be made 360 wide) shows one
  column, as the iPhone: the list of parts, a part chosen over it, back to
  the list. Begun narrow, or on a tab not opened yet, the list comes
  first, nothing chosen in it; narrowed, the part shown stays, its list a
  step back, while the other tabs show their lists; each tab keeps its
  own. The tabs then float at the bottom (on the Mac also while the part
  at the right is too narrow for them beside its name). The same on the
  Mac, Windows and Linux (a Linux phone too: Phosh and Plasma Mobile show
  the window maximized, down to 360×294), and on an iPad or a folding
  phone made narrow. 600 or wider, a phone on its side too (iPhone,
  Android), shows the list and the part side by side.

Either one is chosen on the go; the choice is kept in `config-tray.json`.

## Video in the window

- `-video-fx NAME`: the effect over both video panes. `hologram` by default:
  its own exposure and a faint grid of dots, light on dark and dark on light.
  Also `neon`, `thermal`, `duotone`, `bladerunner`, `poster`, `aberration`,
  `crt`, `glitch`, or `none`.
- `-video-light`: shadows lifted and highlights held, each place by its own
  light, then the levels stretched (the hologram does this anyway).
- `-video-sharp N`: sharpness in percent, 100 by default, `0` off.
- Cmd+ and Cmd− (Ctrl on Windows) ask the peer for one row more or less of
  detail, up to twice the pane's size within the codec's 160×80 cells.
- `-red`, `-orange`, `-yellow`, `-green`, `-teal`, `-blue`, `-purple`, `-pink`,
  `-gray`, `-bw`: a tinted monochrome filter on both panes. In the window `-bw`
  shows each pane in its owner's colour.

All of these change only what you see; the stream sent is not touched.

The text windows (menus, the status, the chat) have the same faint grid of
dots behind their text, as an old monitor; fainter in inactive columns.

## Terminal

The terminal needs 24-bit colour for the frames (most terminals today). One
that shows images (kitty, Ghostty) has the window's frames, the menus' too.
`-colors 16` uses the 16 ANSI colours with dithering and a plain layout, for
terminals without it, such as Plan 9's `vt` (the default there). On Windows,
started by a double click, Say reopens itself in Windows Terminal when it is
installed (the classic console has no font fallback); `-nowt` stays in the
classic console.

## Plan 9

Started in a rio window of its own, Say draws the window through `/dev/draw`,
drawn by the CPU at Unifont's 8×16 cells, sending only what changed. Keys come
from `/dev/cons` (Del or Ctrl-C stop Say), clicks from `/dev/mouse`; the
window can be resized. Without a camera, `-camera clip.y4m` plays a file as
one.

## Linux and BSD desktops

On Linux the system look is a window of GNOME's own controls (GTK 4,
libadwaita), light or dark as the desktop is, laid out as the Mac's: the tabs
in the header bar, the tab's parts at the left, the one chosen at the right. A
call coming in is also a notification with its three answers. Closing the
window hides it; Say's icon in the panel (KDE, Ubuntu, GNOME with
AppIndicator) or Say started again brings it back, **Quit** is in the icon's
menu and in the window's.

`make install-desktop` puts Say into the desktop's menu for this user (a
launcher and the icon): on Linux the window (`Say` must be on the `PATH`), on
a BSD `say` in a terminal. Started without a terminal in a graphical session (a double
click in a file manager), Say reopens itself in one: `$TERMINAL`, then
`x-terminal-emulator`, then the common terminals (GNOME's, Konsole, Xfce's,
kitty, Ghostty, Alacritty, WezTerm, foot, xterm).
