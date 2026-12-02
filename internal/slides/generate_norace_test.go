//go:build !race

package slides

import (
	"fmt"
	"strings"
	"testing"
)

// TestParsePPTX_SizeResource_TotalBomb decompresses 64 MiB, which takes
// ~25s under the race detector, so it only runs in non-race builds.
func TestParsePPTX_SizeResource_TotalBomb(t *testing.T) {
	parts := map[string]string{}
	chunk := strings.Repeat(" ", maxPPTXSlideBytes)
	for i := 1; i <= maxPPTXTotalBytes/maxPPTXSlideBytes+1; i++ {
		parts[fmt.Sprintf("ppt/slides/slide%d.xml", i)] = chunk
	}
	if _, err := ParsePPTX(makeZip(t, parts)); err == nil || !strings.Contains(err.Error(), "decompressed") {
		t.Errorf("total bomb: %v", err)
	}
}
