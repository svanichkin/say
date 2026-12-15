# Say for iOS and Android

One project for both phones: Say's Go core
([`github.com/svanichkin/saycore/api`](https://github.com/svanichkin/saycore/tree/main/api))
bound with ebitenmobile (gomobile; iOS draws Say's window in its own view, as the Mac's system window does), a static `Api.xcframework` for iOS and an
`.aar` for Android, and the apps around it native, as a phone's calls must
be: PushKit and CallKit on iOS, FCM and a full-screen call notification on
Android.

## Now

- The Yggdrasil node comes up, its key in the app's own folder: the phone's
  address, for good, on the screen.
- The push token (APNs VoIP, FCM) is registered with the relay
  ([svanichkin/relay](https://github.com/svanichkin/relay)) under that address.
- A call from Say to that address wakes the phone: iOS shows CallKit's
  incoming call (Android: a full-screen notification, not built yet).
- iOS calls: answered in CallKit, the screen in two halves (our front
  camera on top, mirrored as a mirror; the peer below), smooth video, the
  system's voice processing (its echo cancelling). The local network and P2P
  are turned on for the call, as Say does. The sound goes to the
  loudspeaker; held to the ear, to the ear speaker, the screen dark and our
  camera off (the voice goes on); headphones keep it. The screen stays on.
- The core's log goes to `Documents/say.log` in the app's container (begun
  anew at each start): `xcrun devicectl device copy from --device <id>
  --domain-type appDataContainer --domain-identifier ru.at.say --source
  Documents/say.log --destination say.log`.
- Say's menu through the core's API, in two looks chosen in Settings →
  Interface (the menu stays where it is as they change): Classic, Say's own: Say's window, as on a Mac (the core's
  say/gui drawing say/ui: the menu, the call being dialled and the call in
  one view, its text a little larger; in a menu a swipe anywhere is the arrow
  that way, a tap anywhere is on the chosen item, a field's brings the
  keyboard up; in a call a tap is the window's click), or System, native lists (the first column as tabs
  at the bottom, + and x in the navigation bar, ticks for choices). The
  contacts (a green or red dot: online or not), a call to any of their
  devices from it, an address to call, our addresses (a tap copies one),
  the settings (the system's address book or the app's own folder
  `Documents/Contacts`, seen in Files; this phone's label; the network;
  ghost mode, its Appearance with our camera over the menu). A new
  person's form has a device's label and address in it, another pair once
  an address is typed. A person opens to their card (names, then a call to
  all their devices at once, as round buttons in the system look, then
  their devices); the list shows each card's picture, or initials. No
  status line: Settings → Diagnostics shows the network, the relay and
  the registration. The
  address tab (Address) has the field and the two round call buttons;
  the trash can in the navigation bar deletes. The menu's words are in the
  phone's language (api.SetLanguages). A tap outside a field or a scroll hides the
  keyboard. A call made from the menu shows its status, a red button
  hangs up. iOS 16 or later.

## Build

```sh
cd mobile
make ios        # build/Api.xcframework, then ios/Say.xcodeproj (XcodeGen)
open ios/Say.xcodeproj   # run on a phone: VoIP pushes do not reach the simulator
make android    # android/app/libs/saycore.aar (Android SDK and NDK needed)
cd android && gradle assembleDebug   # app/build/outputs/apk/debug/app-debug.apk
```

The Android core links with `-checklinkname=0` (wlynxg/anet, Android's
network interfaces, reaches into the standard library's net). The Android
app is still the first sketch: the address, the relay registration and an
incoming call's Answer and Hang up; the menu is the iPhone's alone.

iOS: bundle `ru.at.say`, team `9T562547W8`; the App ID needs Push
Notifications (Xcode's automatic signing turns it on). A debug build
registers with APNs' sandbox.

Android: `android/app/google-services.json` from Firebase (project
`say-b4a73`: add an Android app `ru.at.say`), not in git.

Not in Say's public git: a local git of its own in this folder, never pushed. A Go module of its own inside Say's folder: the windows
are Say's own code (`replace` to `../`), the core comes by its tag. `callview` is built for a phone only.

## Next

1. A voice heard as it is chosen, the ringback tone of a call made.
2. Android built and tried.

## License

Copyright (c) 2025–2026 s.vanichkin

Say is dual-licensed:

- **AGPL-3.0-only** ([LICENSE](LICENSE)): free to use, change and distribute.
  If you distribute a program with Say in it, or let people use a changed Say
  over a network, you must offer them the source of the whole program under the
  AGPL.
- **Commercial licence** ([COMMERCIAL.md](COMMERCIAL.md)) for closed-source
  products: s.vanichkin@me.com.
