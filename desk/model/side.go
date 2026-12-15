package model

// The parts' column beside the page (a wide window): dragged by its edge
// from SideLeast to SideMost points wide, SideFirst until it is; the width
// kept, as the Mac's.
const (
	SideLeast = 180
	SideMost  = 360
	SideFirst = 220
)

// Side is the column's width from the one kept (none: 0) or dragged to.
func Side(width int) int {
	if width <= 0 {
		return SideFirst
	}
	return min(max(width, SideLeast), SideMost)
}
