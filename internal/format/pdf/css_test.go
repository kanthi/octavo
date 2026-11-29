package pdf

import (
	"strings"
	"testing"
)

func TestCSSString(t *testing.T) {
	cases := map[string]string{
		`Plain`:            `"Plain"`,
		`Say "hi"`:         `"Say \"hi\""`,
		`C:\path`:          `"C:\\path"`,
		`end\`:             `"end\\"`,
		"two\nlines":       `"two lines"`,
		`"; } body { x: "`: `"\"; } body { x: \""`,
		`</style><script>`: `"\3c /style>\3c script>"`,
	}
	for in, want := range cases {
		if got := cssString(in); got != want {
			t.Errorf("cssString(%q) = %s, want %s", in, got, want)
		}
		if strings.Contains(strings.ToLower(cssString(in)), "</style") {
			t.Errorf("cssString(%q) left </style unescaped: %s", in, cssString(in))
		}
	}
}

func TestFileURL(t *testing.T) {
	if got := fileURL("/tmp/my book/a.html"); got != "file:///tmp/my%20book/a.html" {
		t.Errorf("unix fileURL = %q", got)
	}
	if got := fileURL("C:/Users/me/book.html"); got != "file:///C:/Users/me/book.html" {
		t.Errorf("windows fileURL = %q", got)
	}
}
