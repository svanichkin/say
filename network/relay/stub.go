//go:build !nobignum

package relay

import "context"

// Which: not in this build.
func Which(ctx context.Context, dial DialFunc, self string, addrs []string) ([]string, error) {
	return nil, ErrUnavailable
}

// Wake: not in this build.
func Wake(ctx context.Context, dial DialFunc, self, to string) error {
	return ErrUnavailable
}

// Register: not in this build.
func Register(ctx context.Context, dial DialFunc, platform, token string, sandbox bool) error {
	return ErrUnavailable
}

// Unregister: not in this build.
func Unregister(ctx context.Context, dial DialFunc) error { return ErrUnavailable }
