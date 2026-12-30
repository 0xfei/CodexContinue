package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/jpeg"
	"testing"

	w "continue.local/readout/pilot/live/wire"
)

func TestInputPhoto(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 120, 80)), nil); err != nil {
		t.Fatal(err)
	}
	photo := buf.Bytes()
	hash := sha256.Sum256(photo)
	digest := hex.EncodeToString(hash[:])
	if !validPhoto(photo, digest) || !validPhoto(nil, "") ||
		validPhoto(nil, digest) || validPhoto(photo, "") || validPhoto(photo[:8], digest) ||
		validPhoto(make([]byte, maxPhoto+1), digest) {
		t.Fatal("image validation")
	}
	for _, bad := range [][]byte{[]byte("not jpeg"), photo[:len(photo)/2]} {
		sum := sha256.Sum256(bad)
		if validPhoto(bad, hex.EncodeToString(sum[:])) {
			t.Fatal("invalid JPEG")
		}
	}
	for _, op := range []string{"read", "prepare", "commit"} {
		buf.Reset()
		if err := json.NewEncoder(&buf).Encode(w.Request{Op: op, Photo: make([]byte, maxPhoto)}); err != nil {
			t.Fatal(err)
		}
		var q w.Request
		if readRequest(bytes.NewReader(buf.Bytes()), 32768, &q) {
			t.Fatal("legacy limit")
		}
		if readRequest(bytes.NewReader(buf.Bytes()), 32768+maxPhoto*4/3, &q) != (op == "commit") {
			t.Fatal("unexpected large frame", op)
		}
	}
}
