//go:build !windows && !darwin && !(linux && !android)

package remote

// NewInjector: no input API on this system.
func NewInjector() (Injector, error) { return nil, ErrUnsupported }
