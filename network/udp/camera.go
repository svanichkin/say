package udp

import (
	"context"
	"log"

	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/mediactrl"
)

// cameraWhileOn is the camera's frames while our camera is on
// (mediactrl.VideoEnabled), until ctx ends: the camera runs only then,
// started as it is turned on and stopped as it is turned off, so it does
// not run (nor its light) in a voice call or with the camera off. Turned
// on as the call begins, it is started before this returns: a cold start
// takes a second, done before the call's sound. The channel closes once
// the camera has stopped after ctx ends.
func cameraWhileOn(ctx context.Context) <-chan device.CameraFrame {
	out := make(chan device.CameraFrame, 1)
	turned := make(chan struct{}, 1)
	unsubscribe := mediactrl.Subscribe(func(mediactrl.State) {
		select {
		case turned <- struct{}{}:
		default:
		}
	})
	var (
		in   <-chan device.CameraFrame // the camera running (nil: stopped)
		halt context.CancelFunc
	)
	stop := func() {
		if halt != nil {
			halt()
			for range in { // the native capture stopped
			}
		}
		in, halt = nil, nil
	}
	follow := func() { // the camera as the switch is
		switch on := mediactrl.VideoEnabled(); {
		case on && halt == nil:
			cctx, cancel := context.WithCancel(ctx)
			src, err := device.StartCameraStream(cctx)
			if err != nil {
				cancel()
				log.Printf("[video] camera stream disabled: %v", err)
				return
			}
			in, halt = src, cancel
			log.Printf("[video] camera started")
		case !on && halt != nil:
			stop()
			log.Printf("[video] camera stopped")
		}
	}
	follow()
	go func() {
		defer close(out)
		defer stop()
		defer unsubscribe()
		for {
			select {
			case <-ctx.Done():
				return
			case <-turned:
				follow()
			case f, ok := <-in:
				if !ok { // the camera went away
					in, halt = nil, nil
					continue
				}
				select {
				case out <- f:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}
