package content_test

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	"github.com/goceleris/celeris/middleware/compress"
	"github.com/goceleris/docs/examples/harness"
)

// "Of the encodings the client accepts with the highest q-value, the first one
// listed in Config.Encodings is used, whatever the order of the client's
// Accept-Encoding header. q=0 refuses an encoding. Only the first
// Accept-Encoding line and its first 64 entries are read. The default
// Encodings are gzip, zstd, br, in that order."
//
// Each case sends the Accept-Encoding lines as written (harness.Do, so no
// client adds or decodes anything) to a route whose body is text of 2400 bytes,
// well over MinLength (256), and reads Content-Encoding. "" is no encoding.
// On the host this runs on Std only; on Linux every engine.
func TestCompressChoice(t *testing.T) {
	body := strings.Repeat("compress me ", 200)
	filler := func(n int) string { // n distinct codings the server offers none of
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprintf("x%d", i+1)
		}
		return strings.Join(parts, ", ")
	}
	all := []string{"gzip", "zstd", "br"}
	tests := []struct {
		name      string
		encodings []string // Config.Encodings; nil is the default
		lines     []string // Accept-Encoding lines, in order
		want      string   // Content-Encoding
	}{
		// The default is gzip, zstd, br.
		{"default, client says gzip", nil, []string{"gzip"}, "gzip"},
		{"default, client says zstd", nil, []string{"zstd"}, "zstd"},
		{"default, client says br", nil, []string{"br"}, "br"},
		{"default, client says all three in reverse", nil, []string{"br, zstd, gzip"}, "gzip"},
		{"default, zstd and br: zstd is listed first", nil, []string{"br, zstd"}, "zstd"},
		{"default, a browser's header", nil, []string{"gzip, deflate, br, zstd"}, "gzip"},
		{"default, deflate alone is not offered", nil, []string{"deflate"}, ""},
		{"default, no Accept-Encoding", nil, nil, ""},
		{"default, an encoding the server does not know", nil, []string{"compress"}, ""},
		{"default equals the explicit list gzip, zstd, br", all, []string{"br, zstd, gzip"}, "gzip"},

		// On equal q the order of Config.Encodings decides, not the client's.
		{"server order br, gzip; client order gzip, br", []string{"br", "gzip"}, []string{"gzip, br"}, "br"},
		{"server order br, gzip; client order br, gzip", []string{"br", "gzip"}, []string{"br, gzip"}, "br"},
		{"server order zstd, br, gzip; a browser's header", []string{"zstd", "br", "gzip"}, []string{"gzip, deflate, br, zstd"}, "zstd"},
		{"server order gzip, br; client order br, gzip", []string{"gzip", "br"}, []string{"br, gzip"}, "gzip"},
		{"equal explicit q: server order decides", []string{"gzip", "br"}, []string{"br;q=0.7, gzip;q=0.7"}, "gzip"},
		{"deflate opted in and first", []string{"deflate", "gzip"}, []string{"gzip, deflate"}, "deflate"},

		// The highest q wins, whatever the order of the server.
		{"default, br at a higher q than gzip", nil, []string{"gzip;q=0.5, br"}, "br"},
		{"default, three weights", nil, []string{"gzip;q=0.5, br;q=0.8, zstd;q=0.6"}, "br"},
		{"server order gzip, br; client prefers br by q", []string{"gzip", "br"}, []string{"gzip;q=0.9, br"}, "br"},
		{"server order gzip, br; client prefers gzip by q", []string{"br", "gzip"}, []string{"br;q=0.1, gzip;q=0.2"}, "gzip"},

		// q=0 refuses.
		{"default, gzip refused", nil, []string{"gzip;q=0, br"}, "br"},
		{"default, gzip refused, zstd and br offered", nil, []string{"gzip;q=0, zstd, br"}, "zstd"},
		{"default, every encoding refused", nil, []string{"gzip;q=0, zstd;q=0, br;q=0"}, ""},
		{"default, a wildcard that excludes gzip", nil, []string{"gzip;q=0, *"}, "zstd"},
		{"default, everything refused but br", nil, []string{"*;q=0, br"}, "br"},
		{"default, q=0.000 refuses", nil, []string{"gzip;q=0.000, br"}, "br"},

		// Only the first Accept-Encoding line. The second names gzip, which wins the
		// tie of a merged header under the default order; read alone, line 1 says zstd.
		{"two lines: only the first", nil, []string{"zstd", "gzip"}, "zstd"},
		{"two lines: the first names nothing offered", nil, []string{"deflate", "gzip"}, ""},
		{"two lines: the first refuses what the second names", []string{"br", "gzip"}, []string{"gzip;q=0", "br"}, ""},

		// Only the first 64 entries.
		{"64th entry is read", nil, []string{filler(63) + ", gzip"}, "gzip"},
		{"65th entry is not read", nil, []string{filler(64) + ", gzip"}, ""},
		{"65th entry with the highest q is not read", nil, []string{"gzip;q=0.1, " + filler(63) + ", br"}, "gzip"},
		{"64th entry with the highest q is read", nil, []string{"gzip;q=0.1, " + filler(62) + ", br"}, "br"},
	}
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		// One server per Encodings value.
		type key = string
		servers := map[key]string{}
		start := func(encodings []string) string {
			k := strings.Join(encodings, ",")
			if encodings == nil {
				k = "<default>"
			}
			if addr, ok := servers[k]; ok {
				return addr
			}
			addr := harness.Start(t, celeris.Config{Engine: e}, func(s *celeris.Server) {
				s.Use(compress.New(compress.Config{Encodings: encodings}))
				s.GET("/text", func(c *celeris.Context) error { return c.Blob(200, "text/plain", []byte(body)) })
			})
			servers[k] = addr
			return addr
		}
		for _, tc := range tests {
			addr := start(tc.encodings)
			var header []string
			for _, l := range tc.lines {
				header = append(header, "Accept-Encoding: "+l)
			}
			got := harness.Do(t, addr, "GET", "/text", header...)
			enc := got.Header.Get("Content-Encoding")
			t.Logf("PROBE compress_choice engine=%s case=%q encodings=%v lines=%d status=%d content_encoding=%q want=%q bytes=%d",
				e, tc.name, tc.encodings, len(tc.lines), got.Status, enc, tc.want, len(got.Body))
			if got.Status != 200 || enc != tc.want {
				t.Errorf("%s: %d, Content-Encoding %q, want %q", tc.name, got.Status, enc, tc.want)
				continue
			}
			// The body is the text, encoded as named.
			var plain []byte
			var err error
			switch enc {
			case "":
				plain = []byte(got.Body)
			case "gzip":
				var zr *gzip.Reader
				if zr, err = gzip.NewReader(strings.NewReader(got.Body)); err == nil {
					plain, err = io.ReadAll(zr)
				}
			case "deflate":
				plain, err = io.ReadAll(flate.NewReader(bytes.NewReader([]byte(got.Body))))
			default: // zstd and br: the header is what is asserted; the size shows it was encoded
				if len(got.Body) >= len(body) {
					t.Errorf("%s: %s body is %d bytes for %d of text", tc.name, enc, len(got.Body), len(body))
				}
				continue
			}
			if err != nil || string(plain) != body {
				t.Errorf("%s: the %q body does not decode to the text: %v (%d bytes)", tc.name, enc, err, len(plain))
			}
		}
	})
}
