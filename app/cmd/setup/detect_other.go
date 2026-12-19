//go:build setup && !windows

package main

func detectInstalled() (dir, version string, ok bool) { return "", "", false }
