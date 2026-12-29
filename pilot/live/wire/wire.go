// Package wire is a temporary v3 grant, independent of either read-only identity.
package wire

import (
	g "continue.local/readout/internal/guidance"
	"continue.local/readout/internal/link"
	"continue.local/readout/internal/pair"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	tc "github.com/tailscale/tailcat"
	"strings"
	"tailscale.com/types/key"
	"time"
)

const Prefix = "cc-live-4:"
const Port = 8879

type Invite struct {
	Address tc.Addr
	Token   string
	Expires int64
}

func (v Invite) QR() string { b, _ := json.Marshal(v); return Prefix + string(b) }
func (v Invite) Code(k key.NodePublic, pub []byte) string {
	b, _ := json.Marshal([]any{v.QR(), k, pub})
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%X %X", sum[:3], sum[3:5])
}
func Parse(q string) (v Invite, ok bool) {
	if len(q) > 2200 || !strings.HasPrefix(q, Prefix) || pair.Decode([]byte(q[len(Prefix):]), &v) != nil {
		return
	}
	now := time.Now().Unix()
	return v, len(v.Token) == 48 && v.Expires > now && v.Expires <= now+150 && link.ValidAddr(v.Address)
}

type Request struct {
	Op        string
	Token     string
	Public    []byte
	Command   *g.Action
	Signature []byte
	ID        string
}
type Video struct {
	ID     string
	Millis int64
}
type Window struct {
	Remaining int
	ResetsAt  int64
}
type Quota struct {
	Short  *Window `json:",omitempty"`
	Weekly *Window `json:",omitempty"`
}
type View struct {
	Quota                            *Quota `json:",omitempty"`
	Current                          *Row   `json:",omitempty"`
	Rows                             []Row  `json:",omitempty"`
	Operation, Object, Reason, Scope string
	Allow                            bool
	g.Target
	ActionRef  string `json:"actionRef"`
	Mode       string
	Phase      string
	Result     string
	Suggestion string
	Detail     string
	Until      int64
	CanEdit    bool
}
type Challenge struct {
	Nonce   string
	Host    string
	Expires int64
	Preview string
}
type Response struct {
	Body   string            `json:",omitempty"`
	Images map[string][]byte `json:",omitempty"`
	Status string
	Code   string     `json:",omitempty"`
	View   *View      `json:",omitempty"`
	Proof  *Challenge `json:",omitempty"`
}

type Row struct {
	History string  `json:",omitempty"`
	Updated int64   `json:",omitempty"`
	Videos  []Video `json:",omitempty"`
	g.Target
	ActionRef                                            string `json:"actionRef"`
	Title, Project, Summary, Detail, Suggestion, Blocked string
	Ended                                                int64
	Images                                               []string
	CanEdit                                              bool
	Job                                                  bool
}
