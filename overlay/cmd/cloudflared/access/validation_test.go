package access

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"
)

func TestParseRequestHeaders(t *testing.T) {
	values := parseRequestHeaders([]string{"client: value", "secret: safe-value", "trash", "cf-trace-id: 000:000:0:1:asd"})
	assert.Len(t, values, 3)
	assert.Equal(t, "value", values.Get("client"))
	assert.Equal(t, "safe-value", values.Get("secret"))
	assert.Equal(t, "000:000:0:1:asd", values.Get("cf-trace-id"))
}

func TestBracketBareIPv6(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"https://::1", "https://[::1]"},
		{"https://::1/path", "https://[::1]/path"},
		{"https://::1:8080", "https://[::1:8080]"},
		{"https://::1:8080/path", "https://[::1:8080]/path"},
		{"https://::1?query=1", "https://[::1]?query=1"},         // query without path
		{"https://::1#fragment", "https://[::1]#fragment"},       // fragment without path
		{"https://[::1]", "https://[::1]"},                       // already bracketed
		{"https://[::1]:8080", "https://[::1]:8080"},             // already bracketed with port
		{"https://127.0.0.1", "https://127.0.0.1"},               // IPv4 unchanged
		{"https://example.com", "https://example.com"},           // hostname unchanged
		{"https://example.com:8080", "https://example.com:8080"}, // hostname:port unchanged
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, bracketBareIPv6(tt.input))
		})
	}
}

func TestParseURL(t *testing.T) {
	schemes := []string{
		"http://",
		"https://",
		"",
	}
	hosts := []struct {
		input    string
		expected string
	}{
		{"localhost", "localhost"},
		{"127.0.0.1", "127.0.0.1"},
		{"127.0.0.1:9090", "127.0.0.1:9090"},
		{"::1", "[::1]"},
		{"::1:8080", "[::1:8080]"},
		{"[::1]", "[::1]"},
		{"[::1]:8080", "[::1]:8080"},
		{":8080", ":8080"},
		{"example.com", "example.com"},
		{"hello.example.com", "hello.example.com"},
		{"bücher.example.com", "xn--bcher-kva.example.com"},
	}
	paths := []string{
		"",
		"/test",
		"/example.com?qwe=123",
	}
	for i, scheme := range schemes {
		for j, host := range hosts {
			for k, path := range paths {
				t.Run(fmt.Sprintf("%d_%d_%d", i, j, k), func(t *testing.T) {
					input := fmt.Sprintf("%s%s%s", scheme, host.input, path)
					expected := fmt.Sprintf("%s%s%s", "https://", host.expected, path)
					url, err := parseURL(input)
					require.NoError(t, err, "input: %s\texpected: %s", input, expected)
					assert.Equal(t, expected, url.String())
					assert.Equal(t, host.expected, url.Host)
					assert.Equal(t, "https", url.Scheme)
				})
			}
		}
	}

	t.Run("no input", func(t *testing.T) {
		_, err := parseURL("")
		assert.ErrorContains(t, err, "no input provided")
	})

	t.Run("missing host", func(t *testing.T) {
		_, err := parseURL("https:///host")
		assert.ErrorContains(t, err, "failed to parse Host")
	})

	t.Run("invalid path only", func(t *testing.T) {
		_, err := parseURL("/host")
		assert.ErrorContains(t, err, "failed to parse Host")
	})

	t.Run("invalid parse URL", func(t *testing.T) {
		_, err := parseURL("https://host\\host")
		assert.ErrorContains(t, err, "failed to parse as URL")
	})
}

func TestRequestHeadersFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bridge.hdr")
	require.NoError(t, os.WriteFile(path, []byte("# bridge token\n\nX-Session-Id: abc123\nextra: a: b\n"), 0o600))

	app := &cli.App{Flags: []cli.Flag{
		&cli.StringSliceFlag{Name: sshHeaderFlag},
		&cli.StringFlag{Name: sshHeaderFileFlag},
	}}
	set := flag.NewFlagSet("test", flag.ContinueOnError)
	for _, f := range app.Flags {
		require.NoError(t, f.Apply(set))
	}
	require.NoError(t, set.Parse([]string{"--header", "client: value", "--header-file", path}))

	headers, err := requestHeaders(cli.NewContext(app, set, nil))
	require.NoError(t, err)
	assert.Equal(t, "value", headers.Get("client"))
	assert.Equal(t, "abc123", headers.Get("X-Session-Id"))
	assert.Equal(t, "a: b", headers.Get("extra"))
}

func TestRequestHeadersFromFileMalformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bridge.hdr")
	require.NoError(t, os.WriteFile(path, []byte("X-Session-Id abc123\n"), 0o600))

	app := &cli.App{Flags: []cli.Flag{
		&cli.StringSliceFlag{Name: sshHeaderFlag},
		&cli.StringFlag{Name: sshHeaderFileFlag},
	}}
	set := flag.NewFlagSet("test", flag.ContinueOnError)
	for _, f := range app.Flags {
		require.NoError(t, f.Apply(set))
	}
	require.NoError(t, set.Parse([]string{"--header-file", path}))

	_, err := requestHeaders(cli.NewContext(app, set, nil))
	assert.ErrorContains(t, err, "expected 'Name: value'")
}
