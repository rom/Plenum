package bus

import (
	"errors"
	"testing"
)

// Mixed-version clusters (rolling upgrades, docs/UPGRADING.md): the
// envelope starts with a wire version ("PB1"). A future incompatible format
// must use a new magic, and a node that does not know it drops the message
// as malformed (counted as a bad bus message) even when it is correctly
// signed, rather than misparse it. A new message kind under the same magic
// is delivered with its Kind, and the receivers ignore kinds they do not
// know.
func TestCodec_WireVersion(t *testing.T) {
	key := DeriveKey([]byte("a shared secret of 32 bytes!!!!!"))
	a, b := NewCodec(key, "node-a"), NewCodec(key, "node-b")
	future := []byte{'P', 'B', '2', byte(KindFrame)}
	future = append(future, make([]byte, 8)...)
	future = append(future, byte(len("node-a")))
	future = append(future, "node-a"...)
	future = append(future, a.mac("s", future)...)
	if _, err := b.Open("s", future); !errors.Is(err, ErrMalformed) {
		t.Fatalf("future wire version: %v", err)
	}
	e, err := b.Open("s", a.Seal("s", Kind(200), []byte("new")))
	if err != nil || e.Kind != 200 || string(e.Payload) != "new" {
		t.Fatalf("unknown kind: %+v %v", e, err)
	}
}
