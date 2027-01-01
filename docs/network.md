# How it works

[Documentation](README.md) › How it works

## Yggdrasil

Say carries its own [Yggdrasil](https://yggdrasil-network.github.io/) node
([ygg](https://github.com/svanichkin/ygg)); no separate daemon is needed. An
address comes from its owner's public key, and all traffic is encrypted end
to end by Yggdrasil. Peers in the same local network (or on the same machine)
find each other by multicast and connect directly. With **Local network** enabled, linked devices can also
discover each other between calls for enabled sync categories. They use a
separate discovery group. Other nodes on the LAN can still see multicast
traffic and the local address. Offline sync needs a network that allows
IPv6 multicast and connections between clients.

Calls use the common Say discovery group. **P2P** enables direct links
over the internet only during calls. Ghost mode disables both kinds of
discovery and direct links. Use `-nolan` or `-nodirect` to disable the
corresponding feature.

## Direct calls

By default a call goes straight between the two machines, without public
Yggdrasil peers in between: they connect through their NATs (UDP hole
punching, as WebRTC does), for lower latency and fewer drop-outs, and fall
back to the Yggdrasil route when the direct link does not get through or is
worse. Each side then sees the other's public IP address, which Yggdrasil
otherwise hides, and Say asks public STUN servers (Google, Cloudflare, Sipnet)
for its own. With **P2P** off in the settings (or `-nodirect`) on either
side, or a call in ghost mode on either side, the call stays on Yggdrasil.
Each side lets only the peer of the call have a direct link with it, from
just before the call is answered to its end; any other node's request is
refused.

## A call

1. The caller connects over TCP and sends HELLO with its protocol and Say
   versions. A peer that cannot talk to ours is refused with a message naming
   both versions.
2. The callee rings (protocol 17): RING, then OK or DECLINED. The line is
   taken meanwhile: other callers get BUSY.
3. Both sides send their cards (protocol 15).
4. Voice and video go over UDP; the chat and files over the TCP connection.

One call at a time; a peer that reconnects after a drop replaces its stale
call.

## Nobody is told whether you are online

Before protocol 25 every Say asked each of its contacts every 30 seconds
whether Say ran there, and answered whoever asked: anyone who knew your
address could watch when you were online. Now Say asks no one, and a
connection that is not a call gets no answer. A call goes to all of a person's
devices, and only it shows whether one is there. The relay tells no one which
addresses are phones either.

Say still takes connections on its port, so a program made for it can find out
that a device is on.

A Say of protocol 24 (3.0) takes a newer one for not online, since it gets no
answer, and does not call a computer until it is updated itself.

## Voice

- **Codecs**, all pure Go: AMR-NB at 4.75 kbit/s with silence suppression
  (default), Opus at 12 kbit/s, G.722 at 48 kbit/s. Each side announces its
  codec in the handshake and decodes the other's, so they may differ.
- **The system's voice processing** (`-sysaudio`, on by default on macOS and
  Windows): VoiceProcessingIO on macOS (as FaceTime; the Mic Mode chosen in
  Control Center applies), the Voice Capture DSP on Windows. The system then
  knows it is a call and lowers other sounds; on Linux the streams have the
  phone role (`media.role=phone`).
- **Say's own audio** elsewhere: miniaudio and Say's echo canceller, with a
  reference delay estimated from the speaker buffer.
- **Small fixed buffers**: a 10 ms × 2 speaker buffer and a 40 ms jitter
  buffer; clock drift between the two sound cards is corrected by at most one
  sample per 20 ms frame. The audio thread only moves samples through
  lock-free rings filled at the priority the system gives audio.

## Video

- The camera's frames are cut to 352×288 and coded by Babe's coder (blocks of
  an error-split tree that copy the frame before, moved or not, or are drawn
  anew); a frame the camera hardly changed is not sent. The window shows the
  pixels; the terminal turns them into its cells. `-video-codec say` sends
  Say's cell video instead, only the cells that changed after a full frame.
- **Rate control as WebRTC's**: the receiver reports every 100 ms what
  arrived, its loss and the standing queue; the sender cuts its rate below
  what arrived when a queue stands, gently on heavy loss, and raises it on a
  clean path. Quality, then frames left out, meet the rate.
- **Loss**: a frame recovers from the newest one the receiver decoded, and
  after a loss every frame is coded against one the receiver acknowledged,
  so a lost datagram is lost alone. `-video-band` splits the picture further.
- Video is synchronised with the same peer's audio.

## Files in a call

A file goes over the call's TCP connection as fast as the path allows, while
keeping the delay it adds small so voice and video stay smooth. The receiver
saves it to `~/Downloads` and confirms; the sender shows **Sent** only then.

## Protocol versions

The protocol's history is in [saycore](https://github.com/svanichkin/saycore)'s `network/tcp/hello.go`; the main steps:

| Version | |
| --- | --- |
| 14 | Change-only video frames |
| 15 | Each side sends its own card after the handshake |
| 16 | PING / PONG: is Say running there (gone in 25) |
| 17 | A call rings before it is answered: RING, OK, DECLINED |
| 18 | Ghost mode: `ghost=1` in HELLO and OK; no direct link, no cards |
| 19 | Babe's new marks in the video; older peers are not talked to |
| 20 | Their video off asks the peer for none (a 0x0 size): no video traffic until it is shown again; 19 is still talked to |
| 25 | Nobody is told whether Say runs there: no PING, no answer to what is not a call; 24 is still talked to |

## Audio diagnostics

To compare the raw microphone, the echo reference and the processed
microphone, start Say with:

```sh
SAY_AUDIO_TRACE=/tmp/say-audio say
```

Each call writes a private three-channel WAV (8 kHz, 16-bit): the microphone,
the exact reference given to the echo filter, and its output. These files hold
the call's audio; nothing is recorded without the variable.
