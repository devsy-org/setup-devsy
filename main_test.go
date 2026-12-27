package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReleaseURL(t *testing.T) {
	cases := map[string]string{
		"":       "x/repos/devsy-org/devsy/releases/latest",
		"latest": "x/repos/devsy-org/devsy/releases/latest",
		"1.35.0": "x/repos/devsy-org/devsy/releases/tags/v1.35.0",
		"v1.2.3": "x/repos/devsy-org/devsy/releases/tags/v1.2.3",
	}
	for version, want := range cases {
		if got := releaseURL("x", version); got != want {
			t.Errorf("releaseURL(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestCIArgs(t *testing.T) {
	got := ciArgs("", " --no-cache \n\n--remote-env=A=b c\n", "make test")
	want := []string{"ci", "--provider", "docker", "--no-cache", "--remote-env=A=b c", "--run-cmd", "make test", "."}
	if !slices.Equal(got, want) {
		t.Errorf("ciArgs = %q, want %q", got, want)
	}
}

func TestDownloadChecksum(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("devsy"))
	}))
	defer server.Close()
	sum := "83de3db71fe9d0df8fd4c29e22e9bea64b59d1ba2f3f6a0adcb1a1e6e39b4a6e"
	err := download(context.Background(), server.URL, filepath.Join(t.TempDir(), "devsy"), sum)
	if err == nil {
		t.Fatal("expected a checksum error")
	}
}

func TestTokenStaysOnGitHub(t *testing.T) {
	t.Setenv("INPUT_TOKEN", "secret")
	t.Setenv("GITHUB_SERVER_URL", "https://github.example.com")
	if token() != "" {
		t.Error("token from another server must not be sent")
	}
	_ = os.Unsetenv("GITHUB_SERVER_URL")
	if token() != "secret" {
		t.Error("expected the token")
	}
}
