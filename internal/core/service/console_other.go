//go:build !windows

package service

// leaveConsole does nothing: only Windows opens a window for a program that it starts at sign-in.
func leaveConsole() {}
