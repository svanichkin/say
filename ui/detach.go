package ui

// DetachGrid runs after the host has stopped accepting input. The session
// and its draft survive. Each subsequent grid starts with fresh listeners.
func DetachGrid() {
	StopRenderer()
	StopHome()
	stopHomePreview()
	updateNoiseAnimation(false)
	gridCall.Lock()
	c := gridCall.current
	gridCall.current = nil
	gridCall.Unlock()
	if c != nil {
		c.Stop()
	}
	menuHits.Lock()
	menuHits.items = nil
	menuHits.Unlock()
	setCaptionHits(nil)
	setStatusItems(nil)
	pixelFrames.Lock()
	pixelFrames.frames = nil
	pixelFrames.Unlock()
	homePhotos.Lock()
	homePhotos.by = nil
	homePhotos.Unlock()
}
