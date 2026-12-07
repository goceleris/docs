package auth_test

import (
	"github.com/goceleris/celeris/middleware/basicauth"
	"time"

	"encoding/base64"
	"github.com/goceleris/celeris/middleware/jwt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"testing"

	"github.com/goceleris/celeris"
	ex "github.com/goceleris/docs/examples/auth"
	"github.com/goceleris/docs/examples/harness"
)

var secret = []byte("a secret of more than thirty-two bytes")

func basicHeader(user, pass string) string {
	return "authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

func TestBasic(t *testing.T) {
	hash := basicauth.HashPasswordPBKDF2("correct horse")
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { ex.Basic(s, hash) })
	if got := harness.Do(t, addr, "GET", "/me", basicHeader("alice", "correct horse")); got.Status != 200 || got.Body != "alice" {
		t.Errorf("%d %q", got.Status, got.Body)
	}
	bad := harness.Do(t, addr, "GET", "/me", basicHeader("alice", "wrong"))
	if bad.Status != 401 || bad.Header.Get("www-authenticate") != `Basic realm="admin"` {
		t.Errorf("%d %q", bad.Status, bad.Header.Get("www-authenticate"))
	}
	if got := harness.Do(t, addr, "GET", "/me"); got.Status != 401 {
		t.Errorf("no header: %d", got.Status)
	}
}

func TestKeys(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { ex.Keys(s) })
	if got := harness.Do(t, addr, "GET", "/key", "x-api-key: key-two"); got.Status != 200 || got.Body != "key-two" {
		t.Errorf("%d %q", got.Status, got.Body)
	}
	for _, h := range [][]string{{"x-api-key: nope"}, nil} {
		got := harness.Do(t, addr, "GET", "/key", h...)
		if got.Status != 401 || got.Header.Get("www-authenticate") == "" {
			t.Errorf("%v: %d %q", h, got.Status, got.Header.Get("www-authenticate"))
		}
	}
}

func TestTokens(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { ex.Tokens(s, secret) })
	tok, err := ex.Issue(secret, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if got := harness.Do(t, addr, "GET", "/who", "authorization: Bearer "+tok); got.Status != 200 || got.Body != "alice" {
		t.Errorf("%d %q", got.Status, got.Body)
	}
	if got := harness.Do(t, addr, "GET", "/who", "authorization: Bearer "+tok+"x"); got.Status != 401 {
		t.Errorf("tampered: %d", got.Status)
	}
	other, _ := ex.Issue([]byte("another secret of more than thirty-two bytes"), "alice")
	if got := harness.Do(t, addr, "GET", "/who", "authorization: Bearer "+other); got.Status != 401 {
		t.Errorf("other key: %d", got.Status)
	}
	if got := harness.Do(t, addr, "GET", "/who"); got.Status != 401 {
		t.Errorf("none: %d", got.Status)
	}
	old, _ := jwt.SignToken(jwt.SigningMethodHS256, jwt.MapClaims{"sub": "alice", "exp": jwt.NewNumericDate(time.Now().Add(-time.Hour))}, secret)
	if got := harness.Do(t, addr, "GET", "/who", "authorization: Bearer "+old); got.Status != 401 {
		t.Errorf("expired: %d", got.Status)
	}
	other512, _ := jwt.SignToken(jwt.SigningMethodHS512, jwt.MapClaims{"sub": "alice"}, secret)
	if got := harness.Do(t, addr, "GET", "/who", "authorization: Bearer "+other512); got.Status != 401 {
		t.Errorf("another algorithm: %d", got.Status)
	}
}

func TestStacked(t *testing.T) {
	addr := harness.Start(t, celeris.Config{Engine: celeris.Std}, func(s *celeris.Server) { ex.Stacked(s, secret) })
	tok, _ := ex.Issue(secret, "alice")
	cases := []struct {
		name   string
		header []string
		want   int
	}{
		{"token", []string{"authorization: Bearer " + tok}, 200},
		{"bad token and a key", []string{"authorization: Bearer junk", "x-api-key: key-one"}, 200},
		{"key", []string{"x-api-key: key-one"}, 200},
		{"wrong key", []string{"x-api-key: nope"}, 401},
		{"bad token and no key", []string{"authorization: Bearer junk"}, 401},
		{"nothing", nil, 401},
	}
	for _, c := range cases {
		if got := harness.Do(t, addr, "GET", "/api/data", c.header...); got.Status != c.want {
			t.Errorf("%s: %d, want %d", c.name, got.Status, c.want)
		}
	}
}

// "The session is in the store before the response leaves, and GetInt reads back
// what was stored in an earlier request."
func TestSessions(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) { ex.Sessions(s) })
		jar, _ := cookiejar.New(nil)
		client := &http.Client{Jar: jar}
		res, err := client.PostForm("http://"+addr+"/login", url.Values{"user": {"ada"}})
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res, err := http.Get("http://" + addr + "/me"); err != nil || res.StatusCode != 401 {
			t.Errorf("without a session: %v %v", res.StatusCode, err)
		}
		for i, want := range []string{"ada 1", "ada 2", "ada 3"} {
			res, err := client.Get("http://" + addr + "/me")
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if string(b) != want {
				t.Errorf("visit %d: %q, want %q", i+1, b, want)
			}
		}
		res, err = client.Post("http://"+addr+"/logout", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res, err := client.Get("http://" + addr + "/me"); err != nil || res.StatusCode != 401 {
			t.Errorf("after logout: %v %v", res.StatusCode, err)
		}
	})
}
