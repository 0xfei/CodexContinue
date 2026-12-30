// Package guidance contains the cc-live-4 action checks for an authenticated owner.
// It has no network listener. Never derive Offer or Current from a phone payload.
package guidance

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Kind string

const (
	Continue Kind = "continue"
	Text     Kind = "text"
	Steer    Kind = "steer"
	Queue    Kind = "queue"
	Replace  Kind = "replace"
	Cancel   Kind = "cancel"
	Allow    Kind = "allow"
	Decline  Kind = "decline"
)

type Target struct {
	BindingID  string `json:"bindingId"`
	Generation uint64 `json:"generation"`
	ThreadRef  string `json:"threadRef"`
	TurnRef    string `json:"turnRef"`
	Revision   string `json:"revision"`
}

type Action struct {
	Target
	CommandID   string `json:"commandId"`
	ActionRef   string `json:"actionRef"`
	Kind        Kind   `json:"kind"`
	Text        string `json:"text,omitempty"`
	ImageSHA256 string `json:"imageSHA256,omitempty"`
}

// Offer is an immutable, server-held confirmation. Preview is the exact
// instruction or approval detail shown to the user. Slot identifies one
// logical effect across all phones, choices and reissued challenges.
type Offer struct {
	Target
	Host, Owner, Connection, Slot, ActionRef, Challenge string
	Expires                                             time.Time
	Preview                                             string
	Kind                                                Kind
	RequestRef                                          string // present only for an approval
}

// Current is supplied by the owner under its serialized submit operation.
// A pending approval must identify the original connection, request and
// immutable parameters. A newly connected client cannot adopt a request.
type Current struct {
	Target
	Host, Owner, Connection, Slot, PendingRef            string
	Online, Idle                                         bool
	ReadResult, ConfirmSuggestion, SendText, ApproveOnce bool
	CanSteer, SendImage                                  bool
	// The owner only sets these for fully representable requests. Never
	// turn "cancel", session grants or policy amendments into these choices.
	CanAllow, CanDecline bool
	QueueAction          Kind // Exact operation permitted by the private queue owner.
	OperationKey         *ecdsa.PublicKey
}

var ErrDenied = errors.New("guidance unavailable or expired")

// cc-guide-3 is the fixed signature domain used by cc-live-4, not an invitation prefix.
// Digest binds the precise preview, identity and choice to a device signature.
// Strings are UTF-8 prefixed by an unsigned 32-bit big-endian byte length.
func Digest(o Offer, a Action) [32]byte {
	buf := []byte("cc-guide-3\x00")
	buf = binary.BigEndian.AppendUint64(buf, a.Generation)
	buf = binary.BigEndian.AppendUint64(buf, uint64(o.Expires.UnixMilli()))
	for _, field := range []string{o.Host, a.BindingID, a.ThreadRef, a.TurnRef, a.Revision,
		a.ActionRef, o.Challenge, a.CommandID, string(a.Kind), o.Preview, a.Text} {
		buf = binary.BigEndian.AppendUint32(buf, uint32(len(field)))
		buf = append(buf, field...)
	}
	if a.ImageSHA256 != "" {
		buf = binary.BigEndian.AppendUint32(buf, uint32(len(a.ImageSHA256)))
		buf = append(buf, a.ImageSHA256...)
	}
	return sha256.Sum256(buf)
}

func message(s string) bool {
	if len(s) > 4096 || !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if (unicode.IsControl(r) && r != '\n') || unicode.Is(unicode.Bidi_Control, r) {
			return false
		}
	}
	return true
}

// Check must run with live authorization and a pinned, distinct operation key.
// Success alone is not permission to dispatch: the caller must also consume
// the challenge and slot durably and submit conditionally to the same owner.
func Check(now time.Time, c Current, o Offer, a Action, sig []byte) error {
	if !c.Online || c.Target != o.Target || o.Target != a.Target || a.Generation == 0 ||
		c.Host != o.Host || c.Owner != o.Owner || c.Connection != o.Connection || c.Slot != o.Slot ||
		o.ActionRef != a.ActionRef || o.Kind != a.Kind || now.UnixMilli() >= o.Expires.UnixMilli() ||
		o.Expires.Sub(now) > 30*time.Second || !message(o.Preview) {
		return ErrDenied
	}
	for _, s := range []string{c.Host, c.Owner, c.Connection, c.Slot, c.BindingID, c.ThreadRef, c.TurnRef,
		c.Revision, o.Challenge, a.ActionRef, a.CommandID} {
		if len(s) == 0 || len(s) > 256 || strings.IndexFunc(s, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
			return ErrDenied
		}
	}
	if a.ImageSHA256 != "" && (!c.SendImage || len(a.ImageSHA256) != 64 ||
		(a.Kind != Text && a.Kind != Steer && a.Kind != Queue && a.Kind != Replace)) {
		return ErrDenied
	}
	content := a.Text
	if content == "" && a.ImageSHA256 != "" {
		content = "image:" + a.ImageSHA256
	}
	switch a.Kind {
	case Queue, Replace, Cancel:
		if c.QueueAction != a.Kind || !c.ReadResult || !c.SendText || c.Idle || c.PendingRef != "" || o.RequestRef != "" {
			return ErrDenied
		}
		if a.Kind == Cancel {
			if a.Text != "" || a.ImageSHA256 != "" || o.Preview != "cancel" {
				return ErrDenied
			}
		} else if content != o.Preview {
			return ErrDenied
		}
	case Steer:
		if !c.CanSteer || c.Idle || c.PendingRef != "" || o.RequestRef != "" || content != o.Preview {
			return ErrDenied
		}
	case Continue, Text:
		if !c.ReadResult || !c.Idle || c.PendingRef != "" || o.RequestRef != "" {
			return ErrDenied
		}
		if a.Kind == Continue && (!c.ConfirmSuggestion || a.Text != "") {
			return ErrDenied
		}
		if a.Kind == Text && (!c.SendText || content != o.Preview) {
			return ErrDenied
		}
	case Allow, Decline:
		if !c.ApproveOnce || c.Idle || c.PendingRef == "" || c.PendingRef != o.RequestRef || a.Text != "" {
			return ErrDenied
		}
		if (a.Kind == Allow && !c.CanAllow) || (a.Kind == Decline && !c.CanDecline) {
			return ErrDenied
		}
	default:
		return ErrDenied
	}
	key := c.OperationKey
	if key == nil || key.Curve != elliptic.P256() || key.X == nil || key.Y == nil ||
		!key.Curve.IsOnCurve(key.X, key.Y) {
		return ErrDenied
	}
	d := Digest(o, a)
	if !ecdsa.VerifyASN1(key, d[:], sig) {
		return ErrDenied
	}
	return nil
}
