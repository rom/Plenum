package failpoint

import "testing"

func TestFailpoint(t *testing.T) {
	Hit("nothing enabled") // no-op
	n := 0
	Enable(WriterBeforeApply, func() { n++ })
	Hit(WriterBeforeApply)
	Hit(WriterAfterApply) // another name: not affected
	if n != 1 {
		t.Fatal(n)
	}
	Disable(WriterBeforeApply)
	Hit(WriterBeforeApply)
	if n != 1 || armed.Load() {
		t.Fatal(n, armed.Load())
	}
}
