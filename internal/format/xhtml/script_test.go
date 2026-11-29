package xhtml

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func TestScriptsLeftOut(t *testing.T) {
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(`<p onclick="x()" class="a">Hi <a href=" java	script:alert(1)">l</a> <a href="https://example.com/">ok</a></p><script>x()</script>`), body)
	if err != nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	for _, n := range nodes {
		write(&w, n, nil)
	}
	got := w.String()
	for _, bad := range []string{"onclick", "script", "alert"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q left in: %s", bad, got)
		}
	}
	for _, good := range []string{`class="a"`, `href="https://example.com/"`} {
		if !strings.Contains(got, good) {
			t.Errorf("%q missing: %s", good, got)
		}
	}
}
