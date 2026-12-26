package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
)

// referenceImage は生成に使った参考の絵の記録（DES-NG-12）。
type referenceImage struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// readReference は参考の絵を読み、PNG としてデコードしてから記録を作る（DES-NG-12）。
func readReference(path string) (referenceImage, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return referenceImage{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return referenceImage{}, err
	}
	if !info.Mode().IsRegular() {
		return referenceImage{}, fmt.Errorf("通常のファイルを指定してください")
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return referenceImage{}, err
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		return referenceImage{}, fmt.Errorf("PNG を読めません: %w", err)
	}
	return referenceImage{Path: abs, SHA256: fmt.Sprintf("%x", sha256.Sum256(raw))}, nil
}
