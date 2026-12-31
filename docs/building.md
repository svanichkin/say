# Building

[Documentation](README.md) › Building

## Requirements

- Go 1.27.3 or later, with cgo (a C compiler: Xcode's command line tools on
  macOS, gcc or clang elsewhere, mingw for Windows from another system).
- Building `Say.app` on macOS requires Swift and the macOS SDK. The packaging
  script builds `libSaySystem.dylib` for the architectures in the executable.
  System and Classic share the native window. The terminal build is separate.
- Linux: the ALSA or PulseAudio development packages; for the window also GTK's
  and libadwaita's and Ebitengine's (`libgtk-4-dev libadwaita-1-dev
  libgl1-mesa-dev xorg-dev libxkbcommon-dev`). From another system:
  `bash scripts/linux.sh build` (Docker);
  `bash scripts/linux.sh view` opens it in the browser, from any system. Cameras through V4L2:
  every `/dev/video*` capture node is tried (`-camera` picks one); SoC cameras
  with a media controller (PinePhone and similar) are set up automatically,
  `GOCAM_SENSOR=ov5640` picks a sensor. The user needs the `video` group, and
  for SoC cameras `/dev/media*` and `/dev/v4l-subdev*`. Raw Bayer sensors are
  not supported.
- The core ([`github.com/svanichkin/saycore`](https://github.com/svanichkin/saycore):
  the node, the calls, the media, the contacts, the texts, through its `api`)
  is a module of its own, taken by its tag; a change to it is tagged there,
  then `go get github.com/svanichkin/saycore@<tag>` here.
- Babe, the video coder (`github.com/svanichkin/Babe`), is an ordinary public
  module, fetched as any other. Working on both, a `go.work` beside `go.mod`
  (ignored by git) builds against a Babe checkout: `go work init . ../Babe`.

## Make

```sh
git clone https://github.com/svanichkin/say.git
cd say
make                       # bin/say (the terminal) and bin/app/Say (the window), release builds
make app                   # bin/Say.app (macOS), the window in it
make debug                 # a debug build
make build-all             # every system make knows, into bin/<os>-<arch>/ (the window in app/)
make build-windows/amd64 CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++
bash scripts/check.sh      # gofmt, vet, the tests, the Windows, Plan 9 and Linux builds
```

Without make: `CGO_ENABLED=1 go build -tags nobignum ./cmd/say` (the
terminal) and `./cmd/sayapp` (the window; `-ldflags -H=windowsgui` on
Windows, and `-o Say` for its name), or `go install -tags nobignum
github.com/svanichkin/say/cmd/say@latest` (on Windows, set `CGO_ENABLED=1`
first).

Say builds with `-tags nobignum` (make and check.sh pass it). `go install`
without it builds a Say that does not wake phones. `make build` seals Say's
part of the push keys (`../keys/parts/say.kv`, or `SAY_KV` in CI) and the
address of the relay that wakes phones (`../keys/parts/relay.addr`, or
`SAY_RELAY` in CI) into the binary. A build of your own has neither: it does
not wake phones, asks no relay and shows none, at the start or in
Diagnostics. Everything else is the same.

A release build has no debugging information (`-trimpath -s -w`: a third of
the size; a crash still names its functions).

## Debug build

`make debug` (or `-tags debug`) logs more of a call: `[debug]` lines with
`-log debug`, and on Windows a debug log without any flags. It keeps the
debugging information for a debugger. It is for chasing problems; nothing of
the log leaves your machine.

## The macOS app

`make app` puts `Say.app` into `bin/`, signed ad hoc: macOS may ask for the
camera and the microphone again after each build.

`make notarize` signs it with the Developer ID and the hardened runtime (the
camera, the microphone and the contacts: `scripts/say.entitlements`), has
Apple notarize it, staples the ticket and packs `bin/Say-macos.zip`. Once, the
notary's API key into the keychain:

```sh
xcrun notarytool store-credentials say-notary --key AuthKey_<ID>.p8 --key-id <ID> --issuer <issuer ID>
```

### Optional iCloud preferences

The iOS target and the Mac app share the Key-Value Store
`9T562547W8.ru.at.say`. The iOS entitlements come from
`mobile/ios/project.yml`. A Mac build can use iCloud when
built with a matching Mac provisioning profile for
`io.github.svanichkin.say` and the key-value store entitlement.

```sh
SAY_DEV_ID="Apple Development: …" SAY_KVS_PROFILE="/path/to/Say.provisionprofile" make app
```

For notarization, use a Developer ID profile and its signing identity for
both signing steps (`SAY_DEV_ID` and `SAY_SIGN_ID`). Keep profiles outside
the repository. Check the signed apps with `codesign -d --entitlements -`.
The value for `com.apple.developer.ubiquity-kvstore-identifier` must match
on both platforms.

To test iCloud settings, use the same Apple Account on both devices.
In **Settings → Sync**, enable Appearance and disable Voice. Check that
both switches propagate. Change the shape on one device and check it on
the other. Voice changes should stay local until Voice is enabled.
Changes propagate on Apple's schedule.

To test automatic linking separately, open Say on two fresh devices on the
same Apple Account, with Yggdrasil online and no outstanding invitation.
Leave the three sync switches off. The other device should appear
under Linked Devices on each side once iCloud delivers both public records.
Removing a device should prevent automatic rejoining with that key.

## Releases

A tag `v*.*.*` runs `.github/workflows/go.yml`: the tests of `check.sh`, then
the builds for Linux (amd64, arm64), Windows, macOS (amd64, arm64: the bare
`say` and a `Say.app` of each, signed and notarized) and Plan 9 (amd64, 386,
arm), and a release with their checksums. Its secrets: `DEVELOPER_ID_P12` and
`DEVELOPER_ID_P12_PASSWORD` (the Developer ID certificate), `NOTARY_KEY`,
`NOTARY_KEY_ID` and `NOTARY_ISSUER_ID` (an App Store Connect API key). Without
the certificate the apps are signed ad hoc.

## The screenshots

`docs/images` is drawn by Say itself (`shots_test.go`): its screens in
English, with made-up contacts and two pictures as the cameras, the window's
by the software renderer with the default video effect, the terminal's its
cells. After the interface changes:

```sh
make shots SELF=me.png PEER=them.png FACE=face.png
make shots-ghost FACE=face.png   # ghost mode's two screens alone
```

`FACE` is the camera in **Appearance**: a face whose eyes Say
finds, covered as in a call (`SELF` when not given). The pictures are not
kept in the repository.
