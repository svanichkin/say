package udp

import (
	"github.com/svanichkin/say/core/callstate"
	"sync"
	"testing"
	"time"

	"github.com/svanichkin/say/codec"
)

func TestVideoLossMeterCountsGapsAndFailures(t *testing.T) {
	var m videoLossMeter
	start := time.Now()
	// 100 frames, every 10th lost in the network, one more fails to decode.
	for i := 0; i < 100; i++ {
		if i%10 == 5 {
			continue
		}
		m.observe(byte(i), start.Add(time.Duration(i)*10*time.Millisecond))
	}
	m.failed()
	m.report(start.Add(1100 * time.Millisecond))
	loss, at := callstate.RxVideoLossSnapshot()
	if at.IsZero() || loss < 0.105 || loss > 0.115 {
		t.Fatalf("loss = %.3f, want 0.11 (10 missing + 1 undecodable of 100)", loss)
	}
	// The counter wraps at 256 without counting phantom loss.
	var w videoLossMeter
	for i := 250; i < 262; i++ {
		w.observe(byte(i), start)
	}
	if w.lost != 0 || w.expected != 12 {
		t.Fatalf("wrap-around: lost %d of %d, want 0 of 12", w.lost, w.expected)
	}
}

// Frames that arrive after their sound has played are never shown; the
// loss report must count them, or the sender never adapts to a path that
// delivers video late.
func TestVideoReceiverReportsLateFramesAsLoss(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lagTicks int32 // how far behind the playback clock frames arrive
		minLoss  float64
		maxLoss  float64
	}{
		{"on time", -20, 0, 0.01},
		{"two seconds late", 500, 0.9, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			clock := func() (uint16, bool) {
				return uint16(time.Since(start)/mediaTickDuration+1000) & mediaIndexMask, true
			}
			var wg sync.WaitGroup
			stop := make(chan struct{})
			in := make(chan []byte, 8)
			out := make(chan *codec.TextFrame, 64)
			go func() {
				for range out {
				}
			}()
			callstate.UpdateRxVideoLoss(0)
			startVideoReceiver(&wg, stop, in, out, clock)
			enc := codec.NewEncoder(false, 10, 0, false)
			img := make([]byte, 64*64*3)
			for i := range img {
				img[i] = byte(i)
			}
			deadline := time.Now().Add(1300 * time.Millisecond)
			for seq := 0; time.Now().Before(deadline); seq++ {
				payload, err := enc.Encode(codec.Frame{Data: img, Width: 64, Height: 64}, 16, 8)
				if err != nil {
					t.Fatal(err)
				}
				now, _ := clock()
				index := advanceMediaIndex(now, -tc.lagTicks)
				in <- lowPacket(index, byte(seq), payload)
				time.Sleep(33 * time.Millisecond)
			}
			close(stop)
			wg.Wait()
			close(out)
			loss, at := callstate.RxVideoLossSnapshot()
			if at.Before(start) || loss < tc.minLoss || loss > tc.maxLoss {
				t.Fatalf("reported loss %.2f (at %v), want %.2f..%.2f", loss, at, tc.minLoss, tc.maxLoss)
			}
		})
	}
}

// Without an audio clock (the peer's microphone is off) frames that arrive
// in a burst are skipped for the newest one. The path delivers unevenly;
// that is not loss, and a smaller stream would not change it.
func TestVideoReceiverBurstsAreNotLoss(t *testing.T) {
	start := time.Now()
	var wg sync.WaitGroup
	stop := make(chan struct{})
	in := make(chan []byte, 8)
	out := make(chan *codec.TextFrame, 64)
	go func() {
		for range out {
		}
	}()
	callstate.UpdateRxVideoLoss(0)
	startVideoReceiver(&wg, stop, in, out, func() (uint16, bool) { return 0, false })
	enc := codec.NewEncoder(false, 10, 0, false)
	img := make([]byte, 64*64*3)
	for i := range img {
		img[i] = byte(i * 7)
	}
	deadline := time.Now().Add(1300 * time.Millisecond)
	for seq := 0; time.Now().Before(deadline); {
		for k := 0; k < 3; k++ { // three frames at once, then a pause
			payload, err := enc.Encode(codec.Frame{Data: img, Width: 64, Height: 64}, 16, 8)
			if err != nil {
				t.Fatal(err)
			}
			index := uint16(time.Since(start)/mediaTickDuration) & mediaIndexMask
			in <- lowPacket(index, byte(seq), payload)
			seq++
		}
		time.Sleep(100 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
	close(out)
	if loss, at := callstate.RxVideoLossSnapshot(); at.Before(start) || loss > 0.01 {
		t.Fatalf("bursts reported as %.2f loss (at %v), want 0", loss, at)
	}
}

// A gap in the frame counter asks the peer for a keyframe, and asks again
// only after videoKeyframeRetry while frames keep failing.
func TestVideoReceiverRequestsKeyframeOnLoss(t *testing.T) {
	recoveryRequests()
	var wg sync.WaitGroup
	stop := make(chan struct{})
	in := make(chan []byte, 64)
	out := make(chan *codec.TextFrame, 64)
	go func() {
		for range out {
		}
	}()
	startVideoReceiver(&wg, stop, in, out, nil)
	enc := codec.NewEncoder(false, 0, 0, false)
	enc.SetRefs(true) // as the sender codes: a frame names the one it is coded against
	enc.SetShapeHold(10)
	img := make([]byte, 64*64*3)
	for i := range img {
		img[i] = byte(i * 3)
	}
	encode := func(seq int) []byte {
		for i := 0; i < 8*64*3; i++ { // a small part changes: change frames
			img[i] = byte(i*3 + seq*40)
		}
		payload, err := enc.Encode(codec.Frame{Data: img, Width: 64, Height: 64}, 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		return payload
	}
	send := func(seq int) { in <- lowPacket(uint16(seq), byte(seq), encode(seq)) }
	requests := func() int {
		// A frame after a gap waits videoReorderWait for the one before.
		time.Sleep(videoReorderWait + 70*time.Millisecond)
		return recoveryRequests()
	}
	send(0)
	send(1)
	if n := requests(); n != 0 {
		t.Fatalf("%d keyframe requests without loss", n)
	}
	encode(2) // lost on the way
	send(3)   // coded against frame 2
	if n := requests(); n != 1 {
		t.Fatalf("%d keyframe requests after a loss, want 1", n)
	}
	send(4) // still no base: within the retry time, no new request
	if n := requests(); n != 0 {
		t.Fatalf("asked again %d times within %v", n, videoKeyframeRetry)
	}
	time.Sleep(videoKeyframeRetry)
	send(5)
	if n := requests(); n != 1 {
		t.Fatalf("%d requests after the retry time, want 1", n)
	}
	close(stop)
	wg.Wait()
	close(out)
}

// lowPacket is a video datagram's part after the media header, as the
// video receiver gets it: the media index, the datagram counter, the frame
// as the one band's (its own counter the same).
func lowPacket(index uint16, seq byte, frame []byte) []byte {
	return bandPacket(index, seq, 8, frame)
}

// bandPacket is lowPacket for a frame rows rows tall.
func bandPacket(index uint16, seq byte, rows int, frame []byte) []byte {
	videoBandRows = 0 // one band: the whole frame
	pkt := []byte{byte(index >> 8), byte(index), seq}
	pkt = appendLayerHead(pkt, layerHead{gen: 1, rows: rows, bands: 1, seq: seq})
	return append(pkt, frame...)
}

// recoveryRequests counts (and takes) the keyframe and recovery requests
// waiting for the control connection.
func recoveryRequests() int {
	n := 0
	for len(callstate.VideoCtlOut()) > 0 {
		if msg := <-callstate.VideoCtlOut(); len(msg) > 0 && (msg[0] == ctlKeyframe || msg[0] == ctlRecover) {
			n++
		}
	}
	return n
}

// After a long silence frames may have been lost unnoticed (the 8-bit
// counter wraps), so the next frame is taken as the next whatever its
// counter, and its reference decides: coded against a frame the receiver
// holds it is shown, with no request; against one it never got, it asks to
// recover.
func TestVideoReceiverTreatsSilenceAsLoss(t *testing.T) {
	recoveryRequests()
	var wg sync.WaitGroup
	stop := make(chan struct{})
	in := make(chan []byte, 8)
	out := make(chan *codec.TextFrame, 8)
	go func() {
		for range out {
		}
	}()
	startVideoReceiver(&wg, stop, in, out, nil)
	enc := codec.NewEncoder(false, 0, 0, false)
	enc.SetRefs(true)
	enc.SetShapeHold(10)
	img := make([]byte, 64*64*3)
	for i := range img {
		img[i] = byte(i * 3)
	}
	encode := func(seq int) []byte {
		for i := 0; i < 8*64*3; i++ {
			img[i] = byte(i*3 + seq*40)
		}
		payload, err := enc.Encode(codec.Frame{Data: img, Width: 64, Height: 64}, 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		return payload
	}
	send := func(seq int) { in <- lowPacket(uint16(seq), byte(seq), encode(seq)) }
	wait := func() int {
		time.Sleep(videoReorderWait + 70*time.Millisecond)
		return recoveryRequests()
	}
	send(0)
	send(1)
	time.Sleep(videoLayerSilence + 100*time.Millisecond)
	send(2) // after a silence, against frame 1, which the receiver holds
	if n := wait(); n != 0 {
		t.Fatalf("%d requests for a frame coded against one held", n)
	}
	encode(3) // lost in the silence
	time.Sleep(videoLayerSilence + 100*time.Millisecond)
	send(4) // against frame 3, never received
	if n := wait(); n != 1 {
		t.Fatalf("%d requests after %v of silence and a frame against a lost one, want 1", n, videoLayerSilence)
	}
	close(stop)
	wg.Wait()
	close(out)
}

// A frame's bands come in datagrams of their own and are decoded in
// separate drains. They make one frame waiting for its sound, not one per
// band: with a slot per band the queue held a fraction of a second, and
// frames waiting a second for their sound were dropped as lost.
func TestVideoBandsQueueAsOneFrame(t *testing.T) {
	defer func(rows int) { videoBandRows = rows }(videoBandRows)
	videoBandRows = 1
	const bands = 12
	start := time.Now()
	clock := func() (uint16, bool) {
		return uint16(time.Since(start)/mediaTickDuration+1000) & mediaIndexMask, true
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	in := make(chan []byte, 64)
	out := make(chan *codec.TextFrame, 256)
	shown := make(chan int)
	go func() {
		n := 0
		for range out {
			n++
		}
		shown <- n
	}()
	callstate.UpdateRxVideoLoss(0)
	startVideoReceiver(&wg, stop, in, out, clock)
	encs := make([]*codec.Encoder, bands)
	for b := range encs {
		encs[b] = codec.NewEncoder(false, 10, 0, false)
	}
	img := make([]byte, 64*16*3)
	deadline := time.Now().Add(2 * time.Second)
	for seq := 0; time.Now().Before(deadline); seq++ {
		for i := range img {
			img[i] = byte(i + seq*13)
		}
		now, _ := clock()
		index := advanceMediaIndex(now, int32(time.Second/mediaTickDuration)) // a second ahead of its sound
		for b := 0; b < bands; b++ {
			payload, err := encs[b].Encode(codec.Frame{Data: img, Width: 64, Height: 16}, 16, 1)
			if err != nil {
				t.Fatal(err)
			}
			pkt := []byte{byte(index >> 8), byte(index), byte(seq)}
			pkt = appendLayerHead(pkt, layerHead{layer: byte(b), gen: 1, rows: bands, bands: bands, seq: byte(seq)})
			in <- append(pkt, payload...)
			time.Sleep(2500 * time.Microsecond) // the next band in another drain
		}
	}
	time.Sleep(200 * time.Millisecond)
	close(stop)
	wg.Wait()
	close(out)
	n := <-shown
	loss, _ := callstate.RxVideoLossSnapshot()
	// About 2 s of frames at 30 fps were sent, the first second still waits
	// for its sound: some 25 shown.
	if n < 15 || loss > 0.1 {
		t.Fatalf("%d frames shown, loss %.2f reported; want about 25 shown and no loss", n, loss)
	}
}
