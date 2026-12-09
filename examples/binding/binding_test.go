package binding_test

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/goceleris/celeris"
	ex "github.com/goceleris/docs/examples/binding"
	"github.com/goceleris/docs/examples/harness"
	"github.com/goceleris/docs/examples/pagetable"
)

func send(t *testing.T, addr, method, path, ctype, body string, headers ...string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, strings.TrimSpace(string(b))
}

// "Bind reads JSON, or XML when the Content-Type says so."
func TestBindBody(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Create)
		if code, body := send(t, addr, "POST", "/users", "application/json", `{"name":"Ada","email":"ada@example.com"}`); code != 201 || !strings.Contains(body, `"Ada"`) {
			t.Errorf("json: %d %s", code, body)
		}
		if code, body := send(t, addr, "POST", "/users", "Application/XML; charset=utf-8", `<u><name>Ada</name></u>`); code != 201 || !strings.Contains(body, `"Ada"`) {
			t.Errorf("xml: %d %s", code, body)
		}
		if code, _ := send(t, addr, "POST", "/users", "text/plain", `{"name":"Ada"}`); code != 201 {
			t.Errorf("another type is read as JSON: %d", code)
		}
	})
}

// "BindAll: later sources win, the default applies only when no source supplied the field."
func TestBindAll(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Find)
		code, body := send(t, addr, "GET", "/orgs/acme/search?q=gophers", "", "", "X-Trace-Id", "t1")
		if code != 200 || body != `{"Org":"acme","Query":"gophers","Page":1,"Trace":"t1"}` {
			t.Errorf("%d %s", code, body)
		}
		if _, body := send(t, addr, "GET", "/orgs/acme/search?page=3&page=4", "", ""); !strings.Contains(body, `"Page":3`) {
			t.Errorf("duplicate: %s", body)
		}
		if _, body := send(t, addr, "GET", "/orgs/acme/search?page=", "", ""); !strings.Contains(body, `"Page":1`) {
			t.Errorf("empty: %s", body)
		}
	})
}

// "errors.As finds the BindError, with the key and the value."
func TestBindError(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Explain)
		if code, body := send(t, addr, "GET", "/items?limit=ten", "", ""); code != 400 || body != `{"field":"limit","value":"ten"}` {
			t.Errorf("%d %s", code, body)
		}
	})
}

// "The validator's error is the answer; a valid body passes."
func TestValidate(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Register)
		if code, _ := send(t, addr, "POST", "/signup", "application/json", `{"email":"nope"}`); code != 422 {
			t.Errorf("invalid: %d", code)
		}
		if code, _ := send(t, addr, "POST", "/signup", "application/json", `{"email":"a@b.c"}`); code != 204 {
			t.Errorf("valid: %d", code)
		}
		celeris.SetValidator(nil)
		if code, _ := send(t, addr, "POST", "/signup", "application/json", `{"email":"a@b.c"}`); code != 500 {
			t.Errorf("no validator: %d", code)
		}
	})
}

// The page's table of statuses, row by row.
func TestStatusTable(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		rows := pagetable.Read(t, "../../src/content/docs/binding-and-validation.md", "Request", "Status")
		addr := harness.Start(t, celeris.Config{Engine: e, MaxRequestBodySize: 64}, func(s *celeris.Server) {
			s.POST("/b", func(c *celeris.Context) error {
				var in struct {
					N    int    `query:"n" form:"n"`
					Name string `json:"name"`
				}
				if c.Query("form") != "" {
					if err := c.BindForm(&in); err != nil {
						return err
					}
				} else if c.Query("all") != "" {
					if err := c.BindAll(&in); err != nil {
						return err
					}
				} else if err := c.Bind(&in); err != nil {
					return err
				}
				return c.NoContent(204)
			})
			s.POST("/bad", func(c *celeris.Context) error {
				var in struct {
					C chan int `query:"c"`
					D int      `query:"d" default:"x"`
				}
				return c.BindQuery(&in)
			})
		})
		cases := map[string]func() int{
			"A value that does not convert, such as `n=abc` for an `int`": func() int {
				c, _ := send(t, addr, "POST", "/b?all=1&n=abc", "", "")
				return c
			},
			"A query string that does not decode, such as `n=%zz`": func() int {
				c, _ := send(t, addr, "POST", "/b?all=1&n=%zz", "", "")
				return c
			},
			"A form body that does not parse": func() int {
				c, _ := send(t, addr, "POST", "/b?form=1", "application/x-www-form-urlencoded", "n=%zz")
				return c
			},
			"A JSON or XML body that does not decode": func() int {
				c, _ := send(t, addr, "POST", "/b", "application/json", "{")
				return c
			},
			"An empty body, to `Bind`": func() int {
				c, _ := send(t, addr, "POST", "/b", "application/json", "")
				return c
			},
			"A body over `MaxRequestBodySize`": func() int {
				c, _ := send(t, addr, "POST", "/b", "application/json", `{"name":"`+strings.Repeat("x", 100)+`"}`)
				return c
			},
			"A field type the binders cannot fill, or a `default` that does not convert": func() int {
				c, _ := send(t, addr, "POST", "/bad?c=1", "", "")
				return c
			},
		}
		if len(rows) != len(cases) {
			t.Errorf("%d rows, %d cases", len(rows), len(cases))
		}
		for _, row := range rows {
			f, ok := cases[row[0]]
			if !ok {
				t.Errorf("no case for %q", row[0])
				continue
			}
			if got := f(); row[1] != strconv.Itoa(got) {
				t.Errorf("%s: %d, the page says %s", row[0], got, row[1])
			}
		}
	})
}

func itoa(n int) string {
	return strings.TrimSpace(strings.Repeat(" ", 0) + string(rune('0'+n/100)) + string(rune('0'+n/10%10)) + string(rune('0'+n%10)))
}

// "The path and a JSON body, or the path and a form, urlencoded or multipart, fill one struct."
func TestPathAndBody(t *testing.T) {
	harness.EachEngine(t, func(t *testing.T, e celeris.EngineType) {
		addr := harness.Start(t, celeris.Config{Engine: e}, ex.Update)
		want := `{"ID":7,"name":"Ada"}`
		for ctype, body := range map[string]string{
			"application/json":                  `{"name":"Ada"}`,
			"application/x-www-form-urlencoded": "name=Ada",
			"multipart/form-data; boundary=b":   "--b\r\nContent-Disposition: form-data; name=\"name\"\r\n\r\nAda\r\n--b--\r\n",
		} {
			if code, got := send(t, addr, "PUT", "/users/7", ctype, body); code != 200 || got != want {
				t.Errorf("%s: %d %s", ctype, code, got)
			}
		}
	})
}
