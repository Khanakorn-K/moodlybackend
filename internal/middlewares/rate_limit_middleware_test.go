package middlewares

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type rateLimitMockRedis struct {
	mu      sync.Mutex
	counts  map[string]int64
	expires map[string]time.Time
	failErr bool
	closed  bool
}

func startRateLimitMockRedis(t *testing.T) (*rateLimitMockRedis, *redis.Client) {
	t.Helper()
	m := &rateLimitMockRedis{
		counts:  make(map[string]int64),
		expires: make(map[string]time.Time),
	}

	client := redis.NewClient(&redis.Options{
		Addr:     "in-memory",
		Protocol: 2,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			m.mu.Lock()
			closed := m.closed
			m.mu.Unlock()
			if closed {
				return nil, errors.New("closed")
			}
			c1, c2 := net.Pipe()
			go m.serveConn(c2)
			return c1, nil
		},
	})

	t.Cleanup(func() {
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		_ = client.Close()
	})

	return m, client
}

func (m *rateLimitMockRedis) serveConn(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	for {
		args, err := readRESP(r)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}

		cmd := strings.ToUpper(args[0])
		switch cmd {
		case "PING":
			_, _ = w.WriteString("+PONG\r\n")
		case "CLIENT":
			_, _ = w.WriteString("+OK\r\n")
		case "EVALSHA":
			m.mu.Lock()
			fail := m.failErr
			m.mu.Unlock()
			if fail {
				_, _ = w.WriteString("-ERR simulated redis failure\r\n")
				break
			}
			// Simulate NOSCRIPT once so go-redis falls back to EVAL, or evaluate directly when EVAL arrives.
			_, _ = w.WriteString("-NOSCRIPT No matching script. Please use EVAL.\r\n")
		case "EVAL":
			// EVAL script numkeys key windowMs
			m.mu.Lock()
			fail := m.failErr
			m.mu.Unlock()
			if fail {
				_, _ = w.WriteString("-ERR simulated redis failure\r\n")
				break
			}
			if len(args) < 5 {
				_, _ = w.WriteString("-ERR wrong number of arguments\r\n")
				break
			}
			key := args[3]
			windowMs, _ := strconv.ParseInt(args[4], 10, 64)
			count, pttl := m.incrWindow(key, time.Duration(windowMs)*time.Millisecond)
			_, _ = fmt.Fprintf(w, "*2\r\n:%d\r\n:%d\r\n", count, pttl)
		default:
			_, _ = fmt.Fprintf(w, "-ERR unsupported command '%s'\r\n", cmd)
		}
		_ = w.Flush()
	}
}

func (m *rateLimitMockRedis) incrWindow(key string, window time.Duration) (int64, int64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	exp, exists := m.expires[key]
	if !exists || now.After(exp) {
		m.counts[key] = 0
		m.expires[key] = now.Add(window)
	}

	m.counts[key]++
	pttl := time.Until(m.expires[key]).Milliseconds()
	if pttl < 1 {
		pttl = 1
	}
	return m.counts[key], pttl
}

func readRESP(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) == 0 || line[0] != '*' {
		return nil, errors.New("expected array")
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		hdr = strings.TrimSuffix(strings.TrimSuffix(hdr, "\n"), "\r")
		if len(hdr) == 0 || hdr[0] != '$' {
			return nil, errors.New("expected bulk string")
		}
		sz, err := strconv.Atoi(hdr[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, sz+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:sz]))
	}
	return args, nil
}

func TestRateLimitMiddleware_BlocksAfterLimitAndResets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, client := startRateLimitMockRedis(t)

	r := gin.New()
	r.Use(RateLimitMiddleware(client, RateLimitConfig{
		Limit:  2,
		Window: 150 * time.Millisecond,
		Prefix: "auth",
	}))
	r.GET("/ping", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// Request 1 -> 200, Remaining: 1
	req1 := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req1.RemoteAddr = "10.0.0.1:1234"
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 on req 1, got %d", w1.Code)
	}
	if w1.Header().Get("X-RateLimit-Limit") != "2" || w1.Header().Get("X-RateLimit-Remaining") != "1" {
		t.Fatalf("unexpected headers on req 1: %v", w1.Header())
	}

	// Request 2 -> 200, Remaining: 0
	req2 := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req2.RemoteAddr = "10.0.0.1:1234"
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK || w2.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("expected 200 and remaining 0 on req 2, got %d (%s)", w2.Code, w2.Header().Get("X-RateLimit-Remaining"))
	}

	// Request 3 -> 429 Too Many Requests
	req3 := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req3.RemoteAddr = "10.0.0.1:1234"
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on req 3, got %d", w3.Code)
	}
	if w3.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}

	// Different IP should have separate quota -> 200
	reqOtherIP := httptest.NewRequest(http.MethodGet, "/ping", nil)
	reqOtherIP.RemoteAddr = "10.0.0.2:1234"
	wOther := httptest.NewRecorder()
	r.ServeHTTP(wOther, reqOtherIP)
	if wOther.Code != http.StatusOK {
		t.Fatalf("expected 200 for separate IP, got %d", wOther.Code)
	}

	// Wait for window expiry -> should reset and allow 10.0.0.1 again
	time.Sleep(180 * time.Millisecond)
	reqAfter := httptest.NewRequest(http.MethodGet, "/ping", nil)
	reqAfter.RemoteAddr = "10.0.0.1:1234"
	wAfter := httptest.NewRecorder()
	r.ServeHTTP(wAfter, reqAfter)
	if wAfter.Code != http.StatusOK {
		t.Fatalf("expected 200 after window reset, got %d", wAfter.Code)
	}
}

func TestRateLimitMiddleware_UsesAuthenticatedUserID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, client := startRateLimitMockRedis(t)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		if uid := c.GetHeader("X-Test-User"); uid != "" {
			id, _ := strconv.Atoi(uid)
			c.Set("user_id", uint(id))
		}
		c.Next()
	})
	r.Use(RateLimitMiddleware(client, RateLimitConfig{
		Limit:  1,
		Window: time.Minute,
		Prefix: "api",
	}))
	r.GET("/data", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// User 1 first request -> 200, second -> 429
	for i, want := range []int{http.StatusOK, http.StatusTooManyRequests} {
		req := httptest.NewRequest(http.MethodGet, "/data", nil)
		req.RemoteAddr = "10.0.0.1:1234"
		req.Header.Set("X-Test-User", "1")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("user 1 request %d: expected %d, got %d", i+1, want, w.Code)
		}
	}

	// User 2 from the SAME IP should still be allowed (200)
	reqU2 := httptest.NewRequest(http.MethodGet, "/data", nil)
	reqU2.RemoteAddr = "10.0.0.1:1234"
	reqU2.Header.Set("X-Test-User", "2")
	wU2 := httptest.NewRecorder()
	r.ServeHTTP(wU2, reqU2)
	if wU2.Code != http.StatusOK {
		t.Fatalf("expected user 2 on same IP to be allowed, got %d", wU2.Code)
	}
}

func TestRateLimitMiddleware_FailsOpenOnNilOrError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Case 1: nil client
	rNil := gin.New()
	rNil.Use(RateLimitMiddleware(nil, RateLimitConfig{Limit: 1, Window: time.Minute, Prefix: "api"}))
	rNil.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	wNil := httptest.NewRecorder()
	rNil.ServeHTTP(wNil, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if wNil.Code != http.StatusOK {
		t.Fatalf("expected fail-open 200 on nil client, got %d", wNil.Code)
	}

	// Case 2: Redis error
	mr, client := startRateLimitMockRedis(t)
	mr.mu.Lock()
	mr.failErr = true
	mr.mu.Unlock()

	rErr := gin.New()
	rErr.Use(RateLimitMiddleware(client, RateLimitConfig{Limit: 1, Window: time.Minute, Prefix: "api"}))
	rErr.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	wErr := httptest.NewRecorder()
	rErr.ServeHTTP(wErr, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if wErr.Code != http.StatusOK {
		t.Fatalf("expected fail-open 200 on redis error, got %d", wErr.Code)
	}
}
