// Package pair implements the second, explicitly activated read-only pairing protocol.
// It has no access to the installed host, system keychain, or Codex data.
package pair

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"continue.local/readout/internal/link"
	tc "github.com/tailscale/tailcat"
	"tailscale.com/types/key"
)

const (
	Prefix     = "cc-read-2:"
	Scope      = "read.status"
	InviteTTL  = 120 * time.Second
	PendingTTL = 5 * time.Minute
	Version    = 2
	Pending    = "pending"
	Active     = "active"
	Denied     = "denied"
)

var ErrInvalid = errors.New("invalid pairing record")
var ErrStorage = errors.New("pairing storage unavailable")

type Invitation struct {
	Version     int
	Transaction string
	Ticket      string
	Address     tc.Addr
	Host        key.NodePublic
	Scope       string
	Expires     int64
}

// Ref is echoed and compared in full. Neither a display ID nor a ticket grants access.
type Ref struct {
	Transaction string
	Binding     string
	Generation  uint64
	Scope       string
}
type Grant struct {
	Ref     Ref
	Address tc.Addr
	Until   int64
}
type Request struct {
	Version int
	Op      string
	Ref     Ref
	Ticket  string `json:",omitempty"`
}
type Response struct {
	Version int
	Status  string
	Ref     Ref
	Grant   *Grant         `json:",omitempty"`
	Data    *link.Snapshot `json:",omitempty"`
}

func Random(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
func validHex(s string, n int) bool {
	if len(s) != n*2 {
		return false
	}
	b, err := hex.DecodeString(s)
	return err == nil && hex.EncodeToString(b) == s
}
func (r Ref) Valid() bool {
	return validHex(r.Transaction, 16) && validHex(r.Binding, 16) && r.Generation > 0 && r.Scope == Scope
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
func AddressOK(a tc.Addr, host key.NodePublic) bool {
	if !link.ValidAddr(a) {
		return false
	}
	ci, e := tc.ParseAddr(a)
	return e == nil && !ci.Hybrid && ci.ServerPublic.NodePublic == host
}
func (i Invitation) Valid(now time.Time) bool {
	if i.Version != Version || i.Scope != Scope || !validHex(i.Transaction, 16) || !validHex(i.Ticket, 24) || i.Host.IsZero() ||
		i.Expires <= now.Unix() || i.Expires > now.Add(InviteTTL+30*time.Second).Unix() || !link.ValidAddr(i.Address) {
		return false
	}
	ci, e := tc.ParseAddr(i.Address)
	return e == nil && !ci.Hybrid && ci.ServerPublic.NodePublic != i.Host
}
func (i Invitation) QR() (string, error) {
	b, e := json.Marshal(i)
	if e != nil || len(b)+len(Prefix) > 2048 {
		return "", ErrInvalid
	}
	return Prefix + string(b), nil
}
func ParseQR(raw string, now time.Time) (Invitation, error) {
	var i Invitation
	if len(raw) > 2048 || !strings.HasPrefix(raw, Prefix) || Decode([]byte(raw[len(Prefix):]), &i) != nil || !i.Valid(now) {
		return Invitation{}, ErrInvalid
	}
	return i, nil
}
func (i Invitation) Code(phone key.NodePublic) string {
	// Canonical invitation includes the temporary address and pinned long-term key.
	b, _ := json.Marshal([]any{Prefix, i, phone})
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%X %X", sum[:3], sum[3:5])
}
func (i Invitation) Claim() Request {
	return Request{Version: Version, Op: "claim", Ref: Ref{Transaction: i.Transaction, Scope: i.Scope}, Ticket: i.Ticket}
}
func (r Ref) Request(op string) Request { return Request{Version: Version, Op: op, Ref: r} }
