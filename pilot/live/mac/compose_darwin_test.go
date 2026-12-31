//go:build localtest && queuev5 && macoverlay

package main

import (
	"bytes"
	g "continue.local/readout/internal/guidance"
	w "continue.local/readout/pilot/live/wire"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/jpeg"
	"strings"
	"testing"
	"time"
)

func TestComposePhotos(t *testing.T) {
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil)
	photo := buf.Bytes()
	sum := sha256.Sum256(photo)
	hash := hex.EncodeToString(sum[:])
	if !validPhotos([][]byte{photo, photo}, []string{hash, hash}) || validPhotos([][]byte{photo}, []string{strings.Repeat("a", 64)}) || validPhotos([][]byte{photo}, nil) || storedPhotos(make([][]byte, 5)) {
		t.Fatal("photo limits")
	}
	f := fixtureNext(t, func(ev event) ownerReply {
		if ev.Op == "submit" {
			if len(ev.Photos) != 2 || len(ev.Photo) != 0 || ev.Text != "" {
				t.Fatal("wrong images")
			}
			return ownerReply{Status: "completed"}
		}
		return ownerReply{Status: "ok", Candidates: []queueTarget{{Revision: "ref", Identity: strings.Repeat("a", 64), Done: true}}, View: &w.View{Phase: "feed", Until: time.Now().Add(time.Minute).UnixMilli(), Rows: []w.Row{{Target: g.Target{ThreadRef: "t", TurnRef: "u", Revision: "ref"}, CanEdit: true, ActionRef: "x"}}}}
	})
	f.s.compose = true
	f.request(w.Request{Op: "read", ID: "feed:detail-1:queue-1"})
	a := g.Action{Target: g.Target{BindingID: "test", Generation: 7, ThreadRef: "t", TurnRef: "u", Revision: "ref"}, ActionRef: "x", CommandID: "12345678-1234-1234-1234-123456789012", Kind: g.Text, ImageSHA256s: []string{hash, hash}}
	r := f.request(w.Request{Op: "prepare", Command: &a})
	if r.Status != "sign" || r.Proof.Preview != "images:"+hash+","+hash {
		t.Fatal(r.Status)
	}
	digest := g.Digest(g.Offer{Host: r.Proof.Host, Challenge: r.Proof.Nonce, Expires: time.UnixMilli(r.Proof.Expires), Preview: r.Proof.Preview}, a)
	sig, _ := ecdsa.SignASN1(rand.Reader, f.priv, digest[:])
	bad := f.request(w.Request{Op: "commit", Command: &a, Signature: sig, Photos: [][]byte{photo, []byte("tampered")}})
	if bad.Status != "denied" {
		t.Fatal("tampered images")
	}
	good := w.Request{Op: "commit", Command: &a, Signature: sig, Photos: [][]byte{photo, photo}}
	if f.request(good).Status != "completed" || f.request(good).Status != "expired" {
		t.Fatal("dispatch or replay")
	}
}
