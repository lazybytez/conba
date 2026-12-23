package tail_test

import (
	"testing"

	"github.com/lazybytez/conba/internal/support/tail"
)

func TestBuffer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		limit     int
		writes    []string
		want      string
		truncated bool
	}{
		{"below the limit", 16, []string{"hello"}, "hello", false},
		{"exactly the limit", 4, []string{"ab", "cd"}, "abcd", false},
		{"one large write", 4, []string{"abcdefgh"}, "efgh", true},
		{"large write after a small one", 4, []string{"xy", "abcdefgh"}, "efgh", true},
		{"many small writes", 4, []string{"aaa", "bbb", "ccd"}, "bccd", true},
		{"no room", 0, []string{"abc"}, "", true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			buffer := tail.NewBuffer(test.limit)

			for _, write := range test.writes {
				written, err := buffer.Write([]byte(write))
				if err != nil || written != len(write) {
					t.Fatalf("Write() = %d, %v, want %d, nil", written, err, len(write))
				}
			}

			if got := string(buffer.Bytes()); got != test.want {
				t.Errorf("Bytes() = %q, want %q", got, test.want)
			}

			if buffer.Truncated() != test.truncated {
				t.Errorf("Truncated() = %v, want %v", buffer.Truncated(), test.truncated)
			}
		})
	}
}
