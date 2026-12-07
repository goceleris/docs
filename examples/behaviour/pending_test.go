package behaviour_test

import (
	"net"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"context"
	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/jwt"
	"github.com/goceleris/docs/examples/harness"
	"net/http"
)

// Helpers and the defects still open in the library.

func ok(name string) celeris.HandlerFunc {
	return func(c *celeris.Context) error { return c.String(200, "%s %s", name, c.Param("id")) }
}

// ---- Looks like a defect: response headers ----

// SetHeader is documented to replace any existing value. After AddHeader has
// given a name two values, it replaces the first and leaves the second.
func TestDefectSetHeaderKeepsLaterValues(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
			s.GET("/", func(c *celeris.Context) error {
				c.AddHeader("x-a", "1")
				c.AddHeader("x-a", "2")
				c.SetHeader("x-a", "3")
				return c.NoContent(204)
			})
		})
		if got := harness.Do(t, addr, "GET", "/").Header.Values("x-a"); strings.Join(got, ",") != "3,2" {
			t.Errorf("x-a = %v, was [3 2] at the pinned commit", got)
		}
	})
}

// ShutdownTimeout does not bound a request in flight on the native engines: after
// the context is cancelled, StartWithContext returns only when the handler does,
// where Std returns at the deadline.
func TestDefectShutdownTimeoutNative(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("native engines are Linux only")
	}
	for _, e := range []celeris.EngineType{celeris.Epoll, celeris.IOUring, celeris.Adaptive} {
		t.Run(e.String(), func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := l.Addr().String()
			_ = l.Close()
			ctx, cancel := context.WithCancel(context.Background())
			s := celeris.New(celeris.Config{Engine: e, Addr: addr, ShutdownTimeout: 500 * time.Millisecond})
			started := make(chan struct{})
			var finished atomic.Bool
			s.GET("/hang", func(c *celeris.Context) error {
				close(started)
				time.Sleep(3 * time.Second)
				finished.Store(true)
				return c.NoContent(204)
			})
			// What a fix must also get right: the time the hooks have left when the
			// drain used the whole deadline, and the listener after the return.
			var hookLeft time.Duration
			var hookErr error
			s.OnShutdown(func(ctx context.Context) {
				if deadline, ok := ctx.Deadline(); ok {
					hookLeft = time.Until(deadline)
				}
				hookErr = ctx.Err()
			})
			done := make(chan error, 1)
			go func() { done <- s.StartWithContext(ctx) }()
			for range 500 {
				if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
					_ = c.Close()
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			go func() {
				if res, err := http.Get("http://" + addr + "/hang"); err == nil {
					res.Body.Close()
				}
			}()
			<-started
			cancel()
			begin := time.Now()
			<-done
			took := time.Since(begin)
			handlerDone := finished.Load()
			t.Logf("returned after %v, handler finished = %v; the hook ran with %v left, context error %v", took.Round(10*time.Millisecond), handlerDone, hookLeft.Round(10*time.Millisecond), hookErr)
			if took < 2500*time.Millisecond {
				t.Errorf("StartWithContext returned after %v, was 3s at the pinned commit", took)
			}
			// The address is free again, with a handler still running or not.
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				t.Errorf("the address is not free after the return: %v", err)
			} else {
				_ = ln.Close()
			}
		})
	}
}

// ---- Looks like a defect: jwt issuer and audience with a claims struct ----

// WithIssuer, WithAudience and WithSubject read the claim only from
// RegisteredClaims and MapClaims. With ClaimsFactory returning a struct of your
// own, even one that embeds jwt.RegisteredClaims, every token is refused with
// "token has invalid issuer", the right one included.
func TestDefectJWTIssuerWithClaimsStruct(t *testing.T) {
	type userClaims struct {
		jwt.RegisteredClaims
		Role string `json:"role"`
	}
	secret := []byte("a secret of more than thirty-two bytes")
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) {
		s.Use(jwt.New(jwt.Config{
			SigningKey:    secret,
			ClaimsFactory: func() jwt.Claims { return &userClaims{} },
			ParseOptions:  []jwt.ParserOption{jwt.WithIssuer("https://auth.example")},
		}))
		s.GET("/", func(c *celeris.Context) error { return c.NoContent(204) })
	})
	tok, err := jwt.SignToken(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "ada", "iss": "https://auth.example"}, secret)
	if err != nil {
		t.Fatal(err)
	}
	if got := harness.Do(t, addr, "GET", "/", "authorization: Bearer "+tok); got.Status != 401 {
		t.Errorf("a token from the right issuer: %d, was 401 at the pinned commit", got.Status)
	}
}
