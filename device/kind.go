package device

import "runtime"

// Kind is what this device is, for its label: "phone" (iOS, Android),
// "laptop" (it has a battery of its own) or "computer".
func Kind() string {
	switch {
	case runtime.GOOS == "ios" || runtime.GOOS == "android":
		return "phone"
	case hasBattery():
		return "laptop"
	}
	return "computer"
}
