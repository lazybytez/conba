package docker_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/lazybytez/conba/internal/runtime/docker"
)

// newExecDaemon serves the parts of the Docker API Exec needs. onAttach owns the
// connection of the exec stream, and exitCode is what the exec reports.
func newExecDaemon(t *testing.T, exitCode int, onAttach func(net.Conn)) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/_ping", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Api-Version", "1.47")
	})
	mux.HandleFunc("/", func(writer http.ResponseWriter, request *http.Request) {
		if !strings.HasSuffix(request.URL.Path, "/start") {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(writer, `{"Id":"exec-1","ExitCode":%d}`, exitCode)

			return
		}

		conn, _, err := http.NewResponseController(writer).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)

			return
		}

		t.Cleanup(func() { _ = conn.Close() })

		_, _ = conn.Write([]byte("HTTP/1.1 101 UPGRADED\r\n" +
			"Content-Type: application/vnd.docker.raw-stream\r\n" +
			"Connection: Upgrade\r\nUpgrade: tcp\r\n\r\n"))

		onAttach(conn)
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return "tcp://" + strings.TrimPrefix(server.URL, "http://")
}

func TestExec_ReturnsWhenCancelled(t *testing.T) {
	t.Parallel()

	attached := make(chan struct{})
	host := newExecDaemon(t, 0, func(net.Conn) { close(attached) })

	client, err := docker.New(context.Background(), host)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() { done <- client.Exec(ctx, "db", []string{"dump"}, nil, &bytes.Buffer{}) }()

	<-attached
	cancel()

	select {
	case err = <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Exec() error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Exec() did not return after cancel")
	}
}

var errStdin = errors.New("stdin source failed")

func TestExec_ExitCodeBeatsStdinError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		exitCode int
		want     error
	}{
		{"failed command", 2, docker.ErrExecNonZeroExit},
		{"successful command", 0, errStdin},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			host := newExecDaemon(t, test.exitCode, endOutput)

			client, err := docker.New(context.Background(), host)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}

			err = client.Exec(context.Background(), "db", []string{"load"},
				iotest.ErrReader(errStdin), io.Discard)
			if !errors.Is(err, test.want) {
				t.Errorf("Exec() error = %v, want %v", err, test.want)
			}
		})
	}
}

// endOutput ends the output of the exec but keeps reading its stdin.
func endOutput(conn net.Conn) {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
	}
}
