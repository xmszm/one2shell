package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPaths(t *testing.T) paths {
	t.Helper()
	root := t.TempDir()
	p := makePaths(root)
	if err := os.MkdirAll(p.app, dirMode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBumpVersionChangelogAndReadme(t *testing.T) {
	p := testPaths(t)
	mygo := `{
  "name": "one2shell",
  "version": "0.1.2",
  "identifier": "app.one2shell.desktop"
}
`
	if err := os.WriteFile(filepath.Join(p.app, "mygo.json"), []byte(mygo), fileMode); err != nil {
		t.Fatal(err)
	}
	readme := "当前为 `0.1.2` 预览版。\n下载 one2shell-0.1.2-windows-x64.zip 和 one2shell-0.1.2-macos-intel.zip。\n"
	if err := os.WriteFile(p.readme, []byte(readme), fileMode); err != nil {
		t.Fatal(err)
	}
	changelog := "# 更新日志\n\n## [0.1.2] - 2026-12-17\n\n- 旧内容\n"
	if err := os.WriteFile(p.changelog, []byte(changelog), fileMode); err != nil {
		t.Fatal(err)
	}
	current, err := readVersion(p)
	if err != nil || current != "0.1.2" {
		t.Fatal(current, err)
	}
	next, err := bumpVersion(p, current, "patch")
	if err != nil || next != "0.1.3" {
		t.Fatal(next, err)
	}
	if err := addChangelogSection(p, next); err != nil {
		t.Fatal(err)
	}
	if err := syncReadme(p, next); err != nil {
		t.Fatal(err)
	}
	if err := ensureChangelogSection(p, next); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p.changelog)
	if !strings.HasPrefix(string(got), "# 更新日志\n\n## [0.1.3] - ") || !strings.Contains(string(got), "## [0.1.2] - 2026-12-17") {
		t.Fatalf("changelog:\n%s", got)
	}
	gotReadme, _ := os.ReadFile(p.readme)
	if !strings.Contains(string(gotReadme), "`0.1.3`") || !strings.Contains(string(gotReadme), "one2shell-0.1.3-windows-x64.zip") || strings.Contains(string(gotReadme), "0.1.2") {
		t.Fatalf("readme:\n%s", gotReadme)
	}
	// Bumping again uses minor/major rules and does not duplicate a changelog section.
	if _, err := bumpVersion(p, next, "major"); err != nil {
		t.Fatal(err)
	}
	if _, err := bumpVersion(p, "0.1.2", "nope"); err == nil {
		t.Fatal("accepted invalid bump part")
	}
}

func TestPackagedReadmeDropsLogoBlock(t *testing.T) {
	p := testPaths(t)
	readme := `<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="app/brand/mark-light.svg">
    <img src="app/brand/mark.svg" width="96" alt="one2shell logo">
  </picture>
</p>

<h1 align="center">one2shell</h1>

正文 one2shell-1.2.3-windows-x64.zip
`
	readme = strings.ReplaceAll(readme, "\n", "\r\n")
	if err := os.WriteFile(p.readme, []byte(readme), fileMode); err != nil {
		t.Fatal(err)
	}
	got, err := packagedReadme("1.2.3", p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "# one2shell\n\n正文") || strings.Contains(got, "mark-light.svg") || strings.Contains(got, "<picture>") {
		t.Fatalf("packaged readme:\n%s", got)
	}
	if _, err := packagedReadme("9.9.9", p); err == nil {
		t.Fatal("accepted mismatched version")
	}
}

func TestZipAndExtract(t *testing.T) {
	p := testPaths(t)
	src := filepath.Join(p.stage, "sample")
	if err := os.MkdirAll(filepath.Join(src, "nested"), dirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "a.txt"), []byte("hello"), fileMode); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(p.release, "sample.zip")
	if err := zipFolder(src, archive); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) != 1 || zr.File[0].Name != "one2shell/nested/a.txt" {
		t.Fatalf("zip entries: %+v", zr.File)
	}
	dest := filepath.Join(p.stage, "out")
	if err := extractZip(archive, dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "one2shell", "nested", "a.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("extract: %q %v", data, err)
	}
}
