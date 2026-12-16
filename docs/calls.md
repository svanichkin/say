# Calls

[Documentation](README.md) › Calls

## Calling

Call a contact's device from **Contacts**, type an address into **Call an
address**, or start Say with the address or a contact's name:

```sh
say 200:abcd:1234:…                 # an address
say "[200:abcd:1234:…]:7001"        # with a port other than 7777
say "Jordan Lee"                    # a contact: the device called last, else the first
```

Choosing a device, or an address typed or pasted, opens two ways to call it:
**Call** and **Call in ghost mode** (see [Ghost mode](#ghost-mode)); the one
used last with that address is chosen first.

While the call is dialled, Say shows **DIALING**, who is called and how far it
got. `x` under the line (Enter, a click, or Esc) cancels it.

| Window | Terminal |
| --- | --- |
| ![](images/gui-dialing.png) | ![](images/term-dialing.png) |

The call rings on the other side and is answered there. If it is declined,
not answered within 30 seconds, or the other side is busy, Say plays a short
sound and goes back to the home screen. A call made from the home screen is
tried three times before Say gives up.

Say only calls devices that answered the last time it asked whether Say runs
there (the green dot), or a phone the relay can wake. A phone whose Say
answered lately is called directly first, and woken only if the call does not
ring there within 2 seconds; one asleep is woken at once. The wake carries who
calls, sealed for that phone alone (the relay, Apple and Google cannot read
it): the phone shows the caller's name, and their picture from its Contacts,
from the first ring.
It asks every 30 seconds while no call is on, and at once when it starts or
the contacts change.

## Answering

A call coming in shows **INCOMING CALL**, who is calling and their address,
and under a line **✓ Accept the call**, **✓ Accept the call in ghost mode**
and **x Decline the call**. Use ↑ ↓ and Enter, or click; Esc declines. The way
used last with that address is chosen first. A caller in ghost mode shows
**INCOMING CALL IN GHOST MODE**, with **Accept the call in ghost mode too**
chosen first. If the window was hidden, it comes back.

| Window | Terminal |
| --- | --- |
| ![](images/gui-incoming.png) | ![](images/term-incoming.png) |

While a call rings, or while one is on, any other caller gets a busy answer.
Both sides need a Say of protocol 19: a call with an older one is refused with
a message naming both versions.

## Ghost mode

A call in ghost mode, made or answered so, gives the other side nothing of
you but your Yggdrasil address:

- your voice is the one chosen in **Settings → Ghost mode → Voice**, made
  from your speech before it is sent: the words stay, your voice does not;
- your eyes, or the whole face (**Settings → Ghost mode → Appearance → Hide**), are under a
  rectangle, black, of your accent colour, of noise or a mosaic (**Fill**), drawn into
  the camera's frame before it is sent (your own view shows the same); a
  face whose eyes cannot be told for sure (found weakly, or the head on its
  side, the camera turned) has the whole face covered even when only the
  eyes are to be; while no face is found, the last covered frame stands, broken up by a glitch, and
  before there is one, black;
- no direct link (P2P), on either side's ghost mode, so neither learns the
  other's IP address;
- no cards either way, no computer's name and no Say version in the
  handshake.

The shield turns it on for a person, whether they are there or not. It is
kept on their card's file, as the attribute `ghost` (see
[Contacts](contacts.md#ghost-mode-on-a-card)); for an address of no card,
beside the settings. `-ghost` puts every call in ghost mode.

## The call view

Our camera is on the left, the peer's on the right. Under each pane is a
caption: frames per second, our sending rate (TX) or the peer's (RX) for
audio (A) and video (V), and between them the round trip to the peer. Below
the panes is the chat, as wide as both. In a narrow and tall window or
terminal the panes go one under the other, the chat under them, all as wide
as it lets them be.

| Window | Terminal |
| --- | --- |
| ![](images/gui-call.png) | ![](images/term-call.png) |

In the window the video is the picture itself, with an effect over it
(`-video-fx`, see [Window, tray and terminal](window.md)). In a terminal it is
drawn in text cells: each cell is one of Say's glyphs in two colours. Cmd+ and
Cmd− in the window (Ctrl on Windows) ask the peer for more or less detail.

## The video menus

← opens our pane's menu in its place, → the peer's. ↑ ↓ choose, Enter does it,
Esc closes the menu. In the window, the menu also shows while the pointer is
over its pane.

| Window | Terminal |
| --- | --- |
| ![](images/gui-call-menu.png) | ![](images/term-call-menu.png) |

- Our pane: **Microphone** and **Camera** (✓ on, `x` off), and `x` to hang
  up.
- The peer's pane: **Their sound** and **Their video**, to stop playing or
  showing them on our side. With Their video off the peer sends no video at
  all (from protocol 20); turned on, it comes back at once.

A click on a caption's A or V turns that sound or video off or on, as the
menus do. What is off shows as AMUTE or VMUTE in its caption.

Hanging up, on either side, takes both back to the home screen.

## Chat and files

Type a message and press Enter: yours appear on the left, the peer's on the
right. Typing goes to the chat even while a menu is open, and closes it.
If the line cannot be sent (no peer yet), it stays in the input until a peer is there.

To send a file, type, paste or drag its path (dropping a file into a terminal
pastes a `file://` address) and press Enter; in the window, drop the file on
it, or click the paperclip (📎) before the line to choose one. On a phone the
paperclip offers a photo or video, or a file. Both sides see its progress in
the chat (how much of how much, the percentage, the speed), then the result
with the size, the average speed and the time. The receiver is asked first:
the file's line shows **Accept** and **Decline**; the sender sees it waiting.
Without an answer it waits until the call ends. While it goes, either side can
**Cancel** it from its line (the part received is deleted). You can keep
chatting; a second file waits for the first. The receiver saves it to `~/Downloads` and
confirms; the sender sees **Sent** only after that, or the receiver's error.
Files go as fast as the path allows while keeping voice and video smooth.

Nothing of the chat is kept: it is cleared when a call starts and when it
ends, on every device.

## Cards

Right after a call connects, each side sends its own card: the names, the
nickname, and the devices with their labels and addresses. A card from an
address already in your contacts adds what it brings (a second device, a
nickname) to that card, and never overwrites; a device at a new address
with a label the card has already is written numbered (**Laptop 2**), and
the call shows a known device by the label your card gives it. A card from an unknown address
waits under **Unconfirmed** in the contacts until you confirm it, add it to
a contact, or delete it. See [Contacts](contacts.md).
