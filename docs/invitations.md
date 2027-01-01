# Invitations and contacts

An invitation lets its holder request a first call. Answering the call and
receiving the caller's card establishes a contact. A contact has its own
relationship with the recipient, independent of the invitation used to meet.

## Implemented locally

- The inviting side saves the new caller's card when an answered call proves
  the invitation. The verified address identifies the new contact. Matching
  names alone do not establish identity. If the book cannot be written, Say
  attempts to keep the card pending.
- An ordinary unknown caller's card still awaits confirmation. Opening a
  link, ringing, declining or exchanging no card creates no contact.
- The recipient's sharing rules govern photo, about and birthday separately.
  A forwardable invitation can include a photo only when public to everyone.
- Removing the contact restores the usual rules for strangers. The invitation
  leaves no permanent address exception. The current implementation uses a
  link with optional time and people limits.

## Editing on macOS and iOS

In the system interface, the ellipsis beside an active invitation opens
its editor. The editor opens with duration and guest limit dropdowns.
Existing names are preserved. An existing custom limit stays available, and a
finite limit must exceed the number already admitted.

Changes are saved automatically. Editing the name or guest limit preserves
the original expiry. Choosing a different duration starts it at the time
of the change. The navigation bar groups Share, Copy and QR with Delete. The trash button
in the navigation bar asks for confirmation before deleting the link.

## Device addresses

Share, Copy and QR use the same ordered list of Say addresses. The issuing
device comes first, followed by the other addresses on the owner's card and
any linked devices missing from that card. Matching addresses and ports are
included once. Device labels stay local.

The fragment starts with the original address, optional pass and name.
Additional Braille addresses follow the name, each preceded by a comma,
before the optional portrait. The page forwards the addresses to Say and
removes the pass from browser history. Older pages can still open the
first address. Run `node scripts/test-invite-page.mjs` to test the handoff.

Opening a multi-address invitation offers a choice of devices. The pass
belongs only to the issuing device. Other devices apply their ordinary
incoming call rules. Opening the link does not add anyone to contacts.

## Link management

The link and QR identify the same invitation. Sharing it again leaves
the counter and expiry intact. A limit of one closes the link after
the first accepted call. With higher limits, each person counts once.
Before the caller has a contact card, Say can only identify the caller
by address. Known devices on the same card count together.

Say checks limits when the call arrives and again on answer. Ringing,
declining or opening the link never increments the count. Disabling
a link while a call rings stops admission through that link. Existing
contacts retain their ordinary call permissions. An address typed
directly carries no invitation. A stranger calling this way needs
permission under the normal privacy rules.

## Remaining work

Persistent per-person passes on linked devices still need implementation.
Keep private credentials out of exported vCards and the system book.
See sayproto/docs/asking.md §1.2 and yggsync-tz.md §9.

Blocking should preserve the contact, hide it from the ordinary Say list,
and make it manageable in Privacy. The ban must apply to all linked devices
and prevent relay wake-ups. The current call check alone cannot stop a push.
