// Package link defines the complete, read-only protocol for one Mac and one iPhone.
package link

import (
	"crypto/sha256"
	"fmt"
	tc "github.com/tailscale/tailcat"
	"tailscale.com/envknob"
	"tailscale.com/logtail"
	"tailscale.com/types/key"
	"time"
)

const Port = 8877
const Prefix = "cc-read-1:"

type Invite struct {
	Address tc.Addr
	Ticket  string
	Expires int64
}
type Task struct {
	ID      string
	Name    string
	Started int64
}
type Snapshot struct {
	Machine string
	Tasks   []Task
	Error   string `json:",omitempty"`
}
type Reply struct {
	Status  string
	Address tc.Addr   `json:",omitempty"`
	Data    *Snapshot `json:",omitempty"`
}

func Code(ticket string, pub key.NodePublic) string {
	sum := sha256.Sum256([]byte(Prefix + ticket + pub.String()))
	return fmt.Sprintf("%X %X", sum[:3], sum[3:5])
}
func PrivateLogs() { envknob.SetNoLogsNoSupport(); logtail.Disable() }
func (i Invite) Valid() bool {
	return i.Expires > time.Now().Unix() && i.Expires <= time.Now().Unix()+180 && len(i.Ticket) == 48 && ValidAddr(i.Address)
}
func ValidAddr(a tc.Addr) bool {
	if len(a) > 1024 || len(a) < 32 {
		return false
	}
	ci, err := tc.ParseAddr(a)
	return err == nil && !ci.PresharedKey.IsZero() && !ci.ServerPublic.IsZero() && !ci.ServerDiscoPublic.IsZero() && validRegion(ci)
}
