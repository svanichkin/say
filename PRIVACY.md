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

## Contacts

Say reads your address book (with your permission) to show the people you
can call. It stays on your device and is never sent anywhere. A contact card
of your own is sent only to the people you call, and not in ghost mode.

## Camera and microphone

Say uses the camera and the microphone only during a call, and only to send
your video and voice to the person you are calling.

## Waking a phone for a call

A phone asleep cannot answer a call by itself, so the iPhone and Android
apps register with Say's relay: it keeps your Yggdrasil address and the push
token Apple or Google gave the app, and nothing else. When someone calls
you, their Say asks the relay to wake your phone with a push. The relay
sees who asks to wake whom, but none of the call. Deleting the app ends the
registration: its push token stops working.

## Local network

Say looks for other Say on your local network (with your permission) so
that calls between devices nearby go straight between them.

## Children

Say is not directed at children under 13 and knowingly collects nothing
from anyone.

## Contact

Questions: open an issue at https://github.com/svanichkin/say/issues.
