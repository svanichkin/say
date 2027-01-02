# Privacy

Say is a voice and video call app with no server in between. This page says
what Say does with your data in every version: the iPhone and iPad app, the
Mac, Windows, Linux and Plan 9 programs.

## What Say does not do

- Say has no accounts. You do not give it a name, an email or a phone number.
- Say collects no analytics, no crash reports and no advertising identifiers,
  and tracks no one.
- Your calls, messages and files are not stored anywhere but on the two
  devices in the call.

## Calls

Every Say carries its own [Yggdrasil](https://yggdrasil-network.github.io/)
node. Your address is made from a key kept on your device. Every call, chat
message and file is end-to-end encrypted and goes straight between the two
devices whenever the network allows; when it does not, it goes through other
Yggdrasil nodes, which cannot read it.

The person you call learns your Yggdrasil address. Unless you call in ghost
mode, they may also learn your IP address (for a direct link), your device's
name and your contact card. In ghost mode they learn only your address.

## Interrupted file transfers

If you accept a file with resume enabled, Say can keep a partial copy
and a recovery record in your local profile for ten minutes. If Say is
closed, it removes expired parts on the next start. Restarting the app
does not resume a transfer automatically. Both people need a new call and
the recipient must accept the file again. Blocking a caller does not erase
an existing partial copy immediately.

## Service lookup

Automatic service lookup is off by default. In the classic interface and
the native Apple and Android call screens you can ask for a preview of an
unknown Say address. You can also enable automatic lookup under **Settings →
Privacy → Service lookup**. This choice applies across linked devices.

A lookup reveals your Yggdrasil address and Say version to the destination.
Opening a public Micron link sends the selected page path to the same
destination. Say does not send contact details or form values in these
requests. Looking at a personal About page never opens its links.

## Contacts

Say reads your address book (with your permission) to show the people you
can call. When you enable contact sync in **Settings → Sync**, Say shares
your profile and contacts with Say addresses between linked devices over
Yggdrasil. This includes notes, photos, birthdays and Say settings on the
cards. Other address book entries, phone numbers and email addresses are
excluded. Removing a device stops direct sync with it and leaves existing
copies on that device.

Linked devices share their display names, system types and available OS
versions in the signed device list. The list records when a device joined.
Renaming a device in Say updates the list on your other linked devices.

You can choose which data to exchange with a linked device. These rules
apply to the direct connection. Other linked devices or a shared address
book may still carry the same changes.

On iPhone and Mac builds with iCloud support, Say links devices automatically. Say uses Apple's
iCloud Key-Value Store to publish each device's public Say key, platform,
last activity time and whether it has an existing group. Devices on the
same Apple Account verify their addresses over Yggdrasil before linking.
This lets them exchange the enabled data without a QR code.
To stop direct sync with an already linked device, remove it separately.

Linked devices also exchange call and profile privacy rules, exceptions,
name display order, network preferences, interface style, menu sounds,
service lookup preferences and shortcuts. The exceptions carry Say addresses
and stable card identifiers. The devices use their own local address book
identifiers to show names. The three sync switches control their respective
data categories. They also synchronize across linked devices. Local file
paths, operating system permissions, private keys and command line overrides
stay on the device.

On supported Apple builds, the three sync switches follow your Apple
Account through iCloud Key-Value Store. Say also uses it for enabled
appearance and voice preferences, including voice names and effects.
When contact sync is on, linked devices can also exchange encrypted
pass records through this store. They include addresses, invitation IDs,
usage, grants and revocations. Say excludes recordings, contact cards
and device identity private keys from this store.
Turning off a switch leaves existing copies in place. Changes received
through iCloud may reach other linked devices through YggSync.

Contacts stored in an iCloud address book follow your system Contacts
settings, independently of Say.

Anyone with your invitation link or QR code can read the Say addresses
and ports on your own card and those of your linked devices. They can
use the invitation while it remains valid. Device labels
are omitted.

During calls Say shares your own card according to your privacy settings.
After an answered call, compatible peers exchange personal call passes
separately from the card. Ghost mode disables both exchanges.

## Camera and microphone

Say uses the camera and microphone for calls. It also uses the camera for
previews, contact photos and scanning an invitation. QR codes are read on
your device. Say sends no camera frames to a server for recognition.

## Waking a phone for a call

The phone registers its Apple or Google push token and the devices it
trusts to deliver call rules. With contact sync enabled, a trusted linked
device can send the latest signed wake policy while the phone sleeps.
The policy includes address fingerprints, public verification keys, expiry
times and the revision of the call rules. The relay keeps one policy per
phone. It does not synchronize devices or receive other preferences.
Changes take effect there after delivery. Say checks access again locally.
The relay does not receive private call passes. When someone calls
you, their Say asks the relay to wake your phone with a push. The relay
sees who asks to wake whom, but none of the call. Deleting the app ends the
registration: its push token stops working.

## Local network

With Local network enabled, Say uses multicast to find nearby Say devices
during calls and linked devices between calls when sync is enabled.
Other devices on the network can see the multicast traffic and your local
address. Only authorized linked devices can exchange sync data.

## Children

Say is not directed at children under 13 and knowingly collects nothing
from anyone.

## Contact

Questions: open an issue at https://github.com/svanichkin/say/issues.
