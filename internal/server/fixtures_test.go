package server

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
	"time"

	"github.com/rom/plenum/internal/auth"
)

// ---- deck builders ----

type obj = map[string]any

func options(labels ...string) []any {
	out := []any{}
	for i, l := range labels {
		out = append(out, obj{"id": string(rune('a' + i)), "label": l})
	}
	return out
}

func deck(title string, slides ...obj) obj {
	s := []any{}
	for _, x := range slides {
		s = append(s, x)
	}
	return obj{"title": title, "slides": s}
}

func mc(title string, labels ...string) obj {
	return obj{"type": "multiple_choice", "title": title, "options": options(labels...)}
}

func quiz(title string, correct int, labels ...string) obj {
	o := options(labels...)
	o[correct].(obj)["correct"] = true
	return obj{"type": "quiz", "title": title, "options": o, "time_limit": 600}
}

func qa(title string, moderation bool) obj {
	return obj{"type": "qa", "title": title, "moderation": moderation, "allow_upvotes": true}
}

func openEnded(title string) obj {
	return obj{"type": "open_ended", "title": title, "max_entries": 5}
}

func wordCloud(title string) obj { return obj{"type": "word_cloud", "title": title} }

func content(title string) obj { return obj{"type": "content", "title": title, "body": "hello"} }

// ---- binary fixtures ----

// tinyPNG is a valid 1x1 PNG.
func tinyPNG() []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(typ string, data []byte) {
		_ = binary.Write(&b, binary.BigEndian, uint32(len(data)))
		b.WriteString(typ)
		b.Write(data)
		crc := crc32.NewIEEE()
		crc.Write([]byte(typ))
		crc.Write(data)
		_ = binary.Write(&b, binary.BigEndian, crc.Sum32())
	}
	chunk("IHDR", []byte{0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0})
	chunk("IDAT", []byte{0x78, 0x9c, 0x63, 0x60, 0, 0, 0, 2, 0, 1})
	chunk("IEND", nil)
	return b.Bytes()
}

// ---- TOTP ----

// totpGen yields codes for strictly increasing time steps inside the
// server's ±1 step window so replay protection never rejects a fresh code.
type totpGen struct {
	secret string
	last   int64
}

func (g *totpGen) code(t testing.TB) string {
	t.Helper()
	// Stay clear of a step boundary so the server sees the same step.
	if rem := 30 - time.Now().Unix()%30; rem < 2 {
		time.Sleep(time.Duration(rem)*time.Second + 100*time.Millisecond)
	}
	now := time.Now().Unix() / 30
	s := now - 1
	if s <= g.last {
		s = g.last + 1
	}
	if s > now+1 {
		t.Fatalf("totp: ran out of fresh steps (last=%d now=%d)", g.last, now)
	}
	g.last = s
	c, err := auth.TOTPCode(g.secret, time.Unix(s*30, 0))
	if err != nil {
		t.Fatal(err)
	}
	return c
}
