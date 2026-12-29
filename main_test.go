package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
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

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

type installCase struct {
	name                  string
	raw, packed           []byte
	rawDigest, gzipDigest string
	want                  string
}

func installCases(t *testing.T) []installCase {
	t.Helper()
	good := bytes.Repeat([]byte("devsy"), 20000)
	packed := gzipped(t, good)
	cut := packed[:len(packed)-4]
	junk := append(slices.Clone(packed), "junk"...)
	other := gzipped(t, []byte("other"))
	sum := digest(good)
	bad := digest([]byte("bad"))
	return []installCase{
		{"prefers compressed", nil, packed, sum, digest(packed), "ok"},
		{"old release", good, nil, sum, "", "ok"},
		{"compressed without digest", good, []byte("unused"), sum, "", "ok"},
		{"compressed digest of another kind", good, []byte("unused"), sum, "sha512:00", "ok"},
		{"raw corrupt", []byte("bad"), nil, sum, "", "fail"},
		{"raw missing", nil, nil, sum, "", "fail"},
		{"compressed missing", good, nil, sum, digest(packed), "fail"},
		{"compressed digest mismatch", good, packed, sum, bad, "fail"},
		{"executable digest mismatch", good, other, sum, digest(other), "fail"},
		{"not gzip", good, good, sum, digest(good), "fail"},
		{"truncated gzip", good, cut, sum, digest(cut), "fail"},
		{"data after gzip", good, junk, sum, digest(junk), "fail"},
		{"no executable digest", good, packed, "", digest(packed), "fail"},
	}
}

func TestInstall(t *testing.T) {
	name, err := assetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	for _, c := range installCases(t) {
		t.Run(c.name, func(t *testing.T) { checkInstall(t, name, c) })
	}
}

func checkInstall(t *testing.T, name string, c installCase) {
	t.Helper()
	files := map[string][]byte{"/raw": c.raw, "/gz": c.packed}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if files[r.URL.Path] == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(files[r.URL.Path])
	}))
	defer server.Close()
	rel := release{Tag: "v1", Assets: []asset{{name, server.URL + "/raw", c.rawDigest}}}
	if c.packed != nil || c.gzipDigest != "" {
		rel.Assets = append(rel.Assets, asset{name + "-compressed.gz", server.URL + "/gz", c.gzipDigest})
	}
	temp := t.TempDir()
	binary, err := install(context.Background(), rel, temp)
	if c.want == "ok" {
		checkExecutable(t, binary, err, c.rawDigest)
		return
	}
	left, globErr := filepath.Glob(filepath.Join(temp, "*"))
	if err == nil || globErr != nil || len(left) != 0 {
		t.Errorf("err = %v, glob err = %v, files left = %q", err, globErr, left)
	}
}

func checkExecutable(t *testing.T, path string, installErr error, want string) {
	t.Helper()
	if installErr != nil {
		t.Fatal(installErr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if digest(data) != want || info.Mode()&0o100 == 0 {
		t.Errorf("installed %s with mode %v, expected an executable matching %s", digest(data), info.Mode(), want)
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
