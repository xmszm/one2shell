//go:build setup && windows

package main

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// detectInstalled looks for a previous per-user one2shell install registered
// by the installer. It returns the directory to reuse and the installed
// version, if found.
func detectInstalled() (dir, version string, ok bool) {
	const uninstall = `Software\Microsoft\Windows\CurrentVersion\Uninstall\app.one2shell.desktop`
	if k, err := registry.OpenKey(registry.CURRENT_USER, uninstall, registry.QUERY_VALUE); err == nil {
		loc, _, _ := k.GetStringValue("InstallLocation")
		ver, _, _ := k.GetStringValue("DisplayVersion")
		icon, _, _ := k.GetStringValue("DisplayIcon")
		uninst, _, _ := k.GetStringValue("UninstallString")
		k.Close()
		loc = strings.Trim(strings.TrimSpace(loc), `"`)
		if loc == "" && icon != "" {
			icon = strings.Trim(strings.TrimSpace(strings.Split(icon, ",")[0]), `"`)
			if icon != "" {
				loc = filepath.Dir(icon)
			}
		}
		if loc == "" && uninst != "" {
			uninst = strings.Trim(strings.TrimSpace(strings.Split(uninst, " ")[0]), `"`)
			if uninst != "" {
				loc = filepath.Dir(uninst)
			}
		}
		if loc != "" && hasInstalledExe(loc) {
			return loc, strings.TrimSpace(ver), true
		}
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\App Paths\one2shell.exe`, registry.QUERY_VALUE); err == nil {
		exe, _, _ := k.GetStringValue("")
		k.Close()
		exe = strings.Trim(strings.TrimSpace(exe), `"`)
		if exe != "" && hasInstalledExe(filepath.Dir(exe)) {
			return filepath.Dir(exe), "", true
		}
	}
	if loc := defaultDir(); hasInstalledExe(loc) {
		return loc, "", true
	}
	return "", "", false
}

func hasInstalledExe(dir string) bool {
	if dir == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, "one2shell.exe"))
	return err == nil && !st.IsDir()
}
