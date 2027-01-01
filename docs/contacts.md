# Contacts

[Documentation](README.md) › Contacts

Say keeps no contact list of its own. It reads and writes your system's
address book (macOS) or a folder of vCard files, so the same people show up
in Say and in your other apps, and can be synced like any other contacts.

## Where they come from

You choose in **Settings → Contacts**: **OS address book** (macOS) or
**Contacts folder**, the one in use ticked. Until you choose, Say uses:

| System | Default |
| --- | --- |
| macOS | The address book (Contacts). The system asks for access the first time; refused, `~/Library/Application Support/say/contacts` |
| Windows | `%USERPROFILE%\Contacts` |
| Linux, BSD | `~/.local/share/contacts` (`$XDG_DATA_HOME/contacts`, where vdirsyncer and khard keep cards) |
| Plan 9 | `$home/lib/contacts` |

Under them, the folder's path walks the folders from the top down to it;
entering one chooses it, `<` goes up a level. `-contacts <folder>` on the
command line chooses one too. On the phone the folder is the app's own
(Files → On My iPhone → Say → Contacts).

**On Android** Say keeps its contacts in its own folder until you choose
otherwise in **Settings → Contacts storage**. **OS address book** uses the
phone's Contacts: a person's Say addresses are kept as website links on their
card, so your account syncs them. Removing a person in Say takes only those
links off the card. **Choose a folder** keeps the cards in any folder of the
phone or of a cloud app; **Say's folder** goes back to its own.

**On Linux with GNOME** **OS address book** is Evolution's, the one GNOME
Contacts shows. Say uses it only once you choose it.

**On Linux with KDE** there is nothing to choose: KDE's Personal Contacts and
Say keep their cards in the same folder, `~/.local/share/contacts`, so people
added in one show up in the other. When Say changes a card, its file gets the
next name (`Ann Bell 2.vcf`): KDE reads a changed card only under a new name.

## The vCard folder

The folder holds `.vcf` files: versions 2.1, 3.0 and 4.0 are read, 3.0 is
written, as macOS Contacts writes it. A file may hold several cards. A
person's devices are their Say addresses, each a link with a label:

```
BEGIN:VCARD
VERSION:3.0
FN:Alice Ivanova
N:Ivanova;Alice;;;
item1.URL:say://[200:abcd::1]
item1.X-ABLabel:home
item2.URL:say://[201:1::2]:7001
item2.X-ABLabel:phone
UID:6F1E…
END:VCARD
```

The port is written only when it is not 7777. A card Say changes keeps every
line it does not know (photos, phones, notes). Older cards with
`IMPP;X-SERVICE-TYPE=Say` addresses are read and rewritten as links.

The folder can be kept in step with a CardDAV server by vdirsyncer, or synced
by iCloud Drive, Dropbox or Syncthing. Say notices changes made by other
programs (FSEvents or kqueue on macOS, inotify on Linux,
ReadDirectoryChangesW on Windows, the address book's own notices); on Plan 9
it rereads only after its own writes.

## Syncing your devices

Choose **Settings → Sync** to turn **Say contacts and Me**, **Appearance**
and **Voice** on or off. Select a linked device to see its details and
limit what that pair exchanges. A change can still reach a device via
another linked device or a shared address book.

On supported Apple builds, devices using the same iCloud account discover
one another automatically. Say uses iCloud for enabled appearance and voice
settings and the three switches. YggSync also carries appearance and voice
changes between linked devices. The newer value wins whichever path delivers
it first. With **Local network** enabled on both devices, YggSync can work
over Wi-Fi without internet while Say is running. System Contacts follows
its own account settings.

To link devices manually, open **Settings → Sync → +** on both.

1. On the device whose profile you want to keep, select **Show QR code**
   or **Copy code**. The invitation expires after ten minutes.
2. On the other device, select **Scan QR code** with the iPhone camera or
   the Mac system interface. Alternatively, paste the copied 52-character code
   into **Enter code**. Spaces and hyphens are optional.
   Say checks the code as soon as you type or paste the last character.
3. Confirm the address, then verify the requesting device on the first
   screen and approve it. Only approve a request you initiated.
   When contact sync is enabled, the joining device adopts the first
   device’s profile. Each device keeps its own address book.

Say keeps a signed list of linked devices beside its settings. Adding an
address to your own contact card cannot grant access. In **Settings → Sync**,
select a device and confirm **Delete** to revoke access. Other linked
devices learn about the removal when they reconnect. Existing copies remain.

When Say is running on both devices, YggSync exchanges cards directly over
Yggdrasil on TCP port 7778. Windows vCard files can sync with macOS Contacts
or another folder. Two system address books skip direct card sync to avoid
duplicating cloud contacts. A system contact forwarded via a folder does
not create a new entry in another system book.

Say shares your profile and cards with Say addresses, including names,
nicknames, birthdays, notes, pictures, appearance and ghost settings.
Other contacts, phone numbers, email addresses, call history and privacy
preferences stay out of this exchange.

Edits made offline travel when the devices reconnect. If both edit the
same card independently, YggSync keeps the newer version of the whole
card. The time an offline edit was first detected can decide which wins.
A card larger than 1 MiB encoded, including its photo, cannot sync.
Removing a Say contact also removes it on your other devices. In the
system book the person stays, with the Say links removed.

## Changing a card

In the system look a person's card, and each of their devices, is shown as
text. The pencil in the window's title makes its lines editable, the tick in
its place ends that. In the classic look a line is typed in as it is chosen.

## Your card

Your card comes first in **Contacts**. It holds this device, labelled with its
kind (**Laptop** when it has a battery, **Phone** on a phone, else
**Computer**) unless you name it in **Settings → This device**. Say puts this device's address on your card and
takes it off any other.

- **In a folder**, your card is the file marked `me`: an extended attribute
  named `user.me` on every system, so a file carried from one to another
  keeps it (on FreeBSD and NetBSD `me` of the user's namespace, on Windows
  the alternate data stream `file.vcf:user.me`), whose value is the card's
  UID. A mark under the old name `me` (macOS and Windows before) is renamed
  when Say reads it. Renaming the file keeps the mark.
  If another program rewrites the file and loses the mark, Say puts it back on
  the one card with this device's address.
- **In the address book**, it is the card Contacts has as yours, unless you
  choose another in **My card**. Where the system has no card as yours (a
  phone), the first line reads **Choose my contact** until you pick one: it
  opens the cards at once, and `+` makes a new one in the address book.
- **With a folder and no card of yours**, the first start asks who you are:
  a card of the folder, or a new one. Those who had Say with a card of
  theirs before skip these steps.

In a call Say sends your card; its photo goes to everyone, or with **Show my
photo → To my contacts** only to those in your book (**Settings → Profile**).

In the classic interface, the phone and video icons below the device list
call all available devices on the card. On your own card, these icons sit
after the copy action and call your other devices.

Open a device on a contact card to see its label
and address once. The ghost mode switch applies to both types of calls.
Below the line, ⧉ copies the device link, 📞 starts a voice call and 📽 starts
a video call. For this device, only its label appears above the line. You can
still copy its address using ⧉ below the line.

In the system interface and in **Settings → Device**, the two link rows
offer the ordinary address and its Braille form. The ordinary link includes
the port when it differs from 7777, e.g. `say://[200:abcd::1]:7001`. In the
system interface the device card’s pencil lets you edit its label.

**Share** (⧉,
the system's share button where there is one) gives your card away as a
`.vcf` with your names, nickname, picture and Say addresses only, nothing
else of the card; where nothing can share, the file is copied. A `say:` link
(`say://[200:abcd::1]:7001`; `say:[200:abcd::1]`, as older cards have it, too)
opened with Say on a Mac, Windows, Linux or a phone (Say on Windows and
Linux makes `say:` links its own at each start: the scheme in the user's
registry, its launcher in the user's applications; a link opened while Say
runs goes to the Say running) opens the Contacts tab at the card of
whoever has that address, your own included, from whatever was open; an
address no one has, the Call tab with it in the field, ready to call. The Call
tab's field takes either, pasted or typed: a Braille address shows as the
usual one. A `.vcf`
opened with Say waits among the new cards, open, to confirm.

## Ghost mode on a card

The shield on a card puts calls with that person in
[ghost mode](calls.md#ghost-mode). It is kept on the card itself, as a
link of Say's own beside the addresses (`say://ghost/…`), so it goes with the
card to your other devices. Your own card keeps your picture for invitations
the same way (`say://face/…`). Say sends neither to anyone.

## Adding, editing and deleting

- Use **Invite a friend** to share an invitation. You can also confirm a
  received card. After an answered call without a card, open the history
  entry and enter a first name, last name or nickname to save the contact.
  The device address comes from the call. For an unanswered call with no
  card, you can call back.
- Edit names, nicknames and device labels on the card. Device addresses
  come from the other person's card. To link your own devices, use
  **Settings → Synchronization**. To enter an address manually, use
  **Call an address**.
- Use 🗑 on the device to remove it or on the person to remove the contact.
  Press again to confirm.
- Deleting a person deletes a card Say made. A card made elsewhere (the
  system's book, a folder shared with other programs) loses only its Say
  addresses. Your own card has no `🗑`.

## Calling a person

**Call** and **Call in ghost mode** on a person call all their devices at
once: computers directly, phones asleep woken first. The first device to
answer is the call; the others stop ringing. Not called: this device, and a
device asked and not answering (red). Declined anywhere and answered
nowhere, the call ends as declined; then busy, then unanswered. A device's
own **Call** calls it alone.

## Pictures

The picture on a card (a vCard's `PHOTO`, or the system book's) is shown at
the right of its person in the list, its middle cut to the shape chosen in
**Appearance** (until one is: the golden ratio, wider than tall, its corners
round); without one, the initials. It can be set as the card is made: a new
contact's form begins with it. A terminal
shows the initials.

## Whether someone is there

Say does not show it and does not ask: anyone who had your address could
then see when you are online. Whether a person is there shows only in a call
to them. See [Calls](calls.md#calling) and
[How it works](network.md#nobody-is-told-whether-you-are-online).

## Cards sent in a call

Right after a call connects, each side sends its own card (the names, the
nickname, the devices with their labels and addresses; nothing else). Without
a card of your own, a card of this device alone is sent.

- A card from an address already in your contacts is that person's for sure:
  an Yggdrasil address comes from its owner's key. What it adds is written to
  their card; nothing is overwritten. A device at a new address with a label
  the card has already gets the first free number: **Laptop 2**, **Laptop 3**.
  A call from a device in your contacts shows its label as your card has it.
- A card from an unknown address waits under **Unconfirmed N** in
  **Contacts**: **Confirm** (a new contact, opened at once), **Add to <name>** (a contact of
  the same name), or **Delete**. Pending cards are kept apart from your
  contacts, in `config-contacts-pending/`.

## Settings files

How names show, the source, the folder, who was called last and your card in
the address book (when you chose another than Contacts' own) are kept in
`config-contacts.json` beside the configuration. See [Command
line](options.md#files).
