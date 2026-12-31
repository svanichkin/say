module github.com/svanichkin/say/mobile

go 1.27.5

require (
	github.com/hajimehoshi/ebiten/v2 v2.10.5
	github.com/svanichkin/say v3.0.0+incompatible
	github.com/svanichkin/saycore v0.5.32
	golang.org/x/mobile v0.0.0-20261202152028-1141fba19917
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/Arceliar/ironwood v0.0.0-20261023231900-0712eccbb962 // indirect
	github.com/Arceliar/phony v0.0.0-20220903101357-530938a4b13d // indirect
	github.com/VoiceBlender/goamr-nb v1.1.0 // indirect
	github.com/bits-and-blooms/bitset v1.30.0 // indirect
	github.com/bits-and-blooms/bloom/v3 v3.7.2 // indirect
	github.com/bronlabs/bron-crypto v0.1.1-0.20261204173228-8090f5eb4944 // indirect
	github.com/bronlabs/errs-go v0.2.2 // indirect
	github.com/coder/websocket v1.8.16 // indirect
	github.com/cronokirby/saferith v0.33.0 // indirect
	github.com/danieldonoghue/govoip-dsp v0.1.0-rc.2 // indirect
	github.com/ebitengine/gomobile v0.0.0-20260820040257-d11f821a26a6 // indirect
	github.com/ebitengine/hideconsole v1.0.0 // indirect
	github.com/ebitengine/purego v0.11.0 // indirect
	github.com/fsnotify/fsnotify v1.9.0 // indirect
	github.com/fxamacker/cbor/v2 v2.9.0 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/godbus/dbus/v5 v5.2.4 // indirect
	github.com/gologme/log v1.3.0 // indirect
	github.com/google/btree v1.1.3 // indirect
	github.com/gotranspile/g722 v0.0.0-20240123003956-384a1bb16a19 // indirect
	github.com/hjson/hjson-go/v4 v4.7.1 // indirect
	github.com/jeandeaual/go-locale v0.0.0-20250612000132-0ef82f21eade // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/quic-go/quic-go v0.66.0 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/skip2/go-qrcode v0.0.0-20200617195104-da1b6568686e // indirect
	github.com/srwiley/rasterx v0.0.0-20220730225603-2ab79fcdd4ef // indirect
	github.com/svanichkin/babe v0.5.3 // indirect
	github.com/svanichkin/gocam v0.6.3 // indirect
	github.com/svanichkin/keyvault v0.2.0 // indirect
	github.com/svanichkin/sayproto v0.1.0 // indirect
	github.com/svanichkin/ygg v0.7.3 // indirect
	github.com/svanichkin/yggsync v0.0.12 // indirect
	github.com/thesyncim/gopus v0.2.2 // indirect
	github.com/wlynxg/anet v0.0.5 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/yggdrasil-network/yggdrasil-go v0.5.15 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/exp v0.0.0-20261210151726-b1bff2ab1152 // indirect
	golang.org/x/image v0.48.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	gvisor.dev/gvisor v0.0.0-20261211183550-f1f2ead70338 // indirect
)

// Say's mobile package is not released yet: the copy beside this one.
replace github.com/svanichkin/say => ../

replace github.com/ebitengine/hideconsole => ../third_party/hideconsole

replace github.com/Arceliar/ironwood => github.com/svanichkin/ironwood v0.0.0-20261211200108-1a907d44bc41

replace golang.org/x/crypto => github.com/svanichkin/crypto v0.61.1-0.20261212062024-fed9ff9ea718
