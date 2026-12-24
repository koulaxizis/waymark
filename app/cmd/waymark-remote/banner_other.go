//go:build !windows && !linux && !darwin

package main

// No notice window: the Agent window asks and shows the session.
func nativeBanner() bannerUI { return nil }
