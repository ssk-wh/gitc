//go:build !windows

package main

func defaultInstallDir() string { return "" }

func ensureUserPath(string) (bool, error) { return false, nil }
