package redis

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// Value is one RESP2 reply.
type Value struct {
	// Kind is the RESP type byte: '+' simple string, '-' error, ':'
	// integer, '$' bulk string, '*' array.
	Kind  byte
	Str   string
	Int   int64
	Array []Value
	// Null marks a null bulk string or null array.
	Null bool
}

// Text returns the string of a simple or bulk string reply.
func (v Value) Text() string { return v.Str }

// Error is an error reply sent by the server (-ERR ..., -NOSCRIPT ...).
type Error string

func (e Error) Error() string { return "redis: " + string(e) }

// ErrProtocol reports a malformed or oversized reply; the connection that
// produced it is discarded.
var ErrProtocol = errors.New("redis: protocol error")

const (
	maxLine     = 64 << 10
	maxArrayLen = 1 << 20
	maxDepth    = 8
)

// writeCommand encodes a command as a RESP array of bulk strings.
func writeCommand(w *bufio.Writer, args []string) error {
	w.WriteByte('*')
	w.WriteString(strconv.Itoa(len(args)))
	w.WriteString("\r\n")
	for _, a := range args {
		w.WriteByte('$')
		w.WriteString(strconv.Itoa(len(a)))
		w.WriteString("\r\n")
		w.WriteString(a)
		w.WriteString("\r\n")
	}
	return w.Flush()
}

// reader decodes replies with size bounds.
type reader struct {
	r       *bufio.Reader
	maxBulk int
}

func (rd *reader) line() ([]byte, error) {
	var out []byte
	for {
		chunk, err := rd.r.ReadSlice('\n')
		if err == nil {
			out = append(out, chunk...)
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
		out = append(out, chunk...)
		if len(out) > maxLine {
			return nil, fmt.Errorf("%w: line too long", ErrProtocol)
		}
	}
	if len(out) > maxLine {
		return nil, fmt.Errorf("%w: line too long", ErrProtocol)
	}
	if len(out) < 3 || out[len(out)-2] != '\r' {
		return nil, fmt.Errorf("%w: bad line ending", ErrProtocol)
	}
	return out[:len(out)-2], nil
}

func (rd *reader) read(depth int) (Value, error) {
	if depth > maxDepth {
		return Value{}, fmt.Errorf("%w: nesting too deep", ErrProtocol)
	}
	ln, err := rd.line()
	if err != nil {
		return Value{}, err
	}
	v := Value{Kind: ln[0]}
	body := string(ln[1:])
	switch ln[0] {
	case '+':
		v.Str = body
	case '-':
		v.Str = body
	case ':':
		if v.Int, err = strconv.ParseInt(body, 10, 64); err != nil {
			return Value{}, fmt.Errorf("%w: bad integer", ErrProtocol)
		}
	case '$':
		n, err := strconv.Atoi(body)
		if err != nil || n < -1 {
			return Value{}, fmt.Errorf("%w: bad bulk length", ErrProtocol)
		}
		if n == -1 {
			v.Null = true
			return v, nil
		}
		if n > rd.maxBulk {
			return Value{}, fmt.Errorf("%w: bulk reply of %d bytes exceeds the limit", ErrProtocol, n)
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(rd.r, buf); err != nil {
			return Value{}, err
		}
		if buf[n] != '\r' || buf[n+1] != '\n' {
			return Value{}, fmt.Errorf("%w: bad bulk terminator", ErrProtocol)
		}
		v.Str = string(buf[:n])
	case '*':
		n, err := strconv.Atoi(body)
		if err != nil || n < -1 || n > maxArrayLen {
			return Value{}, fmt.Errorf("%w: bad array length", ErrProtocol)
		}
		if n == -1 {
			v.Null = true
			return v, nil
		}
		v.Array = make([]Value, 0, min(n, 64))
		for i := 0; i < n; i++ {
			e, err := rd.read(depth + 1)
			if err != nil {
				return Value{}, err
			}
			v.Array = append(v.Array, e)
		}
	default:
		return Value{}, fmt.Errorf("%w: unknown reply type %q", ErrProtocol, ln[0])
	}
	return v, nil
}
