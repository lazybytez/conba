// Package tail provides a writer that keeps only the end of what is written.
package tail

// Buffer is an io.Writer that retains the last bytes written to it, so that a
// program flooding its output cannot exhaust memory.
type Buffer struct {
	buf       []byte
	limit     int
	truncated bool
}

// NewBuffer creates a Buffer that keeps at most limit bytes.
func NewBuffer(limit int) *Buffer {
	return &Buffer{buf: nil, limit: max(limit, 0), truncated: false}
}

// Write appends data and discards all but the last bytes. It always reports the
// full length as written.
func (b *Buffer) Write(data []byte) (int, error) {
	total := len(data)

	if len(b.buf)+len(data) > b.limit {
		b.truncated = true
	}

	if len(data) > b.limit {
		data = data[len(data)-b.limit:]
	}

	if excess := len(b.buf) + len(data) - b.limit; excess > 0 {
		b.buf = append(b.buf[:0], b.buf[excess:]...)
	}

	b.buf = append(b.buf, data...)

	return total, nil
}

// Bytes returns the retained end. The slice aliases the internal buffer and must
// not be changed.
func (b *Buffer) Bytes() []byte {
	return b.buf
}

// Truncated reports whether any written bytes were discarded.
func (b *Buffer) Truncated() bool {
	return b.truncated
}
