package main

import (
	"crypto/sha256"
	"encoding/hex"
)

const maxPhotos = 1 << 20

func photoBytes(photos [][]byte) int {
	n := 0
	for _, p := range photos {
		n += len(p)
	}
	return n
}
func validPhotos(photos [][]byte, hashes []string) bool {
	if len(photos) != len(hashes) || len(photos) > 4 || photoBytes(photos) > maxPhotos {
		return false
	}
	for i, p := range photos {
		if !validPhoto(p, hashes[i]) {
			return false
		}
	}
	return true
}
func storedPhotos(photos [][]byte) bool {
	h := make([]string, len(photos))
	for i, p := range photos {
		sum := sha256.Sum256(p)
		h[i] = hex.EncodeToString(sum[:])
	}
	return validPhotos(photos, h)
}
