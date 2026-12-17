package main

import (
	"archive/zip"
	"io"
	"os"
)

func zipWriter(w io.Writer) *zip.Writer { return zip.NewWriter(w) }

func openZip(path string) (*zip.ReadCloser, error) { return zip.OpenReader(path) }

func zipFileHeader(name string, info os.FileInfo) (*zip.FileHeader, error) {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return nil, err
	}
	header.Name = name
	header.Method = zip.Deflate
	return header, nil
}
