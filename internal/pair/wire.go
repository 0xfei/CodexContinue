// Package pair contains the shared frame codec and random identifier helper.
package pair

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
)

var ErrInvalid = errors.New("invalid pairing record")

func Random(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Both endpoints use the same Go codec. Require its one exact encoding, including
// case and field order, to reject duplicates, missing fields and trailing data.
func Decode(b []byte, dst any) error {
	if json.Unmarshal(b, dst) != nil {
		return ErrInvalid
	}
	canonical, e := json.Marshal(dst)
	if e != nil || !bytes.Equal(b, canonical) {
		return ErrInvalid
	}
	return nil
}
func ReadFrame(r io.Reader, limit int, dst any) error {
	b, e := bufio.NewReaderSize(r, limit+1).ReadSlice('\n')
	if e != nil || len(b) > limit+1 {
		return ErrInvalid
	}
	return Decode(b[:len(b)-1], dst)
}
