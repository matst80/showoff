package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/matst80/showoff/internal/httpx"
	"github.com/matst80/showoff/internal/proto"
)

// activeTunnels tracks currently active proxy tunnels (established data connections).
var activeTunnels sync.WaitGroup

// headerModifier is a reusable header modification engine created at startup.
// Using a single instance avoids per-request allocation for better performance.
var headerModifier *httpx.Modifier

// waitForDrain waits for all active tunnels to finish or the timeout, whichever first.
func waitForDrain(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() { activeTunnels.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Initialize header modifier at startup (reusable for all requests)
	var err error
	headerModifier, err = httpx.NewModifier(cfg.HeaderConfig, nil)
	if err != nil {
		log.Fatalf("failed to create header modifier: %v", err)
	}

	log.Printf("showoff client starting name=%s target=%s server=%s data=%s", cfg.Name, cfg.Target, cfg.ServerAddr, cfg.DataAddr)
	for {
		if ctx.Err() != nil {
			if cfg.GracePeriod > 0 {
				if waitForDrain(cfg.GracePeriod) {
					log.Printf("all tunnels drained; shutdown complete")
				} else {
					log.Printf("grace period expired; exiting with active tunnels still open")
				}
			} else {
				log.Printf("shutdown complete")
			}
			return
		}
		if err := runOnce(ctx, &cfg); err != nil {
			if ctx.Err() != nil { // shutting down
				log.Printf("exiting: %v", ctx.Err())
				return
			}
			log.Printf("control connection ended: %v", err)
		}
		// Reconnect delay or exit if shutting down.
		select {
		case <-ctx.Done():
			if cfg.GracePeriod > 0 {
				log.Printf("shutdown requested; waiting up to %s for active tunnels (%s) to drain", cfg.GracePeriod, cfg.Name)
				if waitForDrain(cfg.GracePeriod) {
					log.Printf("tunnels drained; exiting")
				} else {
					log.Printf("tunnels not drained before grace timeout; exiting")
				}
			}
			return
		case <-time.After(2 * time.Second):
		}
		log.Printf("reconnecting...")
	}
}

func runOnce(ctx context.Context, cfg *Config) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	c, err := net.Dial("tcp", cfg.ServerAddr)
	if err != nil {
		return err
	}
	defer c.Close()
	// Ensure the control connection is closed promptly on shutdown to unblock reads.
	go func() {
		<-ctx.Done()
		_ = c.Close()
	}()
	if err := writeJSONLine(c, proto.Auth{Token: cfg.Token, Name: cfg.Name, Target: cfg.Target}); err != nil {
		return err
	}
	rd := bufio.NewReader(c)
	line, err := rd.ReadString('\n')
	if err != nil {
		return err
	}
	if strings.Contains(line, "error") {
		return fmt.Errorf("auth failed: %s", line)
	}
	log.Printf("registered name=%s", cfg.Name)
	// Listen for requests
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			return err
		}
		line = strings.TrimSpace(line)
		if line == "" { // keepalive maybe
			continue
		}
		var req proto.Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			log.Printf("invalid request line: %s", line)
			continue
		}
		go handleRequest(req, cfg)
	}
}

func handleRequest(req proto.Request, cfg *Config) {
	// Establish data connection first so server doesn't time out.
	dataConn, err := net.Dial("tcp", cfg.DataAddr)
	if err != nil {
		log.Printf("dial data error: %v", err)
		return
	}
	if err := writeJSONLine(dataConn, proto.Data{ID: req.ID}); err != nil {
		log.Printf("write data handshake error: %v", err)
		_ = dataConn.Close()
		return
	}
	// Now connect to local target.
	local, err := net.Dial("tcp", cfg.Target)
	if err != nil {
		// Send a quick HTTP 502 so the user sees a response.
		_, _ = dataConn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain\r\nContent-Length: 11\r\n\r\nBad Gateway"))
		_ = dataConn.Close()
		log.Printf("dial local error (sent 502): %v", err)
		return
	}
	// Intercept and possibly modify the initial HTTP headers from dataConn before passing to local.
	rd := bufio.NewReader(dataConn)

	// Parse HTTP request headers (64KB limit for consistency with server)
	const maxHeaderBytes = 64 * 1024
	parsed, _, err := httpx.ParseRequest(rd, maxHeaderBytes, nil)
	if err != nil {
		log.Printf("header parse error (closing connection): %v", err)
		_, _ = dataConn.Write([]byte("HTTP/1.1 400 Bad Request\r\nContent-Type: text/plain\r\nContent-Length: 18\r\n\r\nMalformed request"))
		_ = dataConn.Close()
		_ = local.Close()
		return
	}

	// Apply header modifications using the reusable modifier
	if err := headerModifier.Apply(parsed, ""); err != nil {
		log.Printf("header modification error (closing connection): %v", err)
		_, _ = dataConn.Write([]byte("HTTP/1.1 500 Internal Server Error\r\nContent-Type: text/plain\r\nContent-Length: 26\r\n\r\nHeader modification failed"))
		_ = dataConn.Close()
		_ = local.Close()
		return
	}

	// Write modified headers to local target
	if _, err := parsed.WriteTo(local); err != nil {
		log.Printf("failed to write headers to local target: %v", err)
		_ = dataConn.Close()
		_ = local.Close()
		return
	}
	// Continue streaming: requests (remaining from rd) to local; responses back to dataConn.
	activeTunnels.Add(1)
	var wg sync.WaitGroup
	var once sync.Once
	closeBoth := func() { _ = local.Close(); _ = dataConn.Close() }
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(local, rd)
		once.Do(closeBoth)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(dataConn, local)
		once.Do(closeBoth)
	}()
	go func() { // signal tunnel completion precisely when both copy loops finish
		wg.Wait()
		activeTunnels.Done()
	}()
}

func writeJSONLine(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

func proxy(dst net.Conn, src net.Conn) {
	defer dst.Close()
	defer src.Close()
	_, _ = io.Copy(dst, src)
}
