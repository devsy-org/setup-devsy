package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	repository = "devsy-org/devsy"
	publicAPI  = "https://api.github.com"
)

type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

type release struct {
	Tag    string  `json:"tag_name"`
	Assets []asset `json:"assets"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() > 0 {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "::error::%v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	rel, err := findRelease(ctx, publicAPI, os.Getenv("INPUT_VERSION"), token())
	if err != nil {
		return err
	}
	binary, err := install(ctx, rel, os.Getenv("RUNNER_TEMP"))
	if err != nil {
		return err
	}
	if err := appendLine(os.Getenv("GITHUB_PATH"), filepath.Dir(binary)); err != nil {
		return err
	}
	if err := appendLine(os.Getenv("GITHUB_OUTPUT"), "version="+rel.Tag); err != nil {
		return err
	}
	command := os.Getenv("INPUT_RUN")
	if strings.TrimSpace(command) == "" {
		return nil
	}
	err = checkTrust(os.Getenv("GITHUB_EVENT_NAME"), os.Getenv("GITHUB_EVENT_PATH"), os.Getenv("INPUT_TRUST"))
	if err != nil {
		return err
	}
	if err := os.Unsetenv("INPUT_TOKEN"); err != nil {
		return err
	}
	if err := ensureProvider(ctx, binary); err != nil {
		return err
	}
	return devsy(ctx, binary, ciArgs(os.Getenv("INPUT_WORKSPACE"), os.Getenv("INPUT_ARGS"), command)...)
}

func token() string {
	if server := os.Getenv("GITHUB_SERVER_URL"); server != "" && server != "https://github.com" {
		return ""
	}
	return os.Getenv("INPUT_TOKEN")
}

func assetName(goos, goarch string) (string, error) {
	if (goos != "linux" && goos != "darwin") || (goarch != "amd64" && goarch != "arm64") {
		return "", fmt.Errorf("unsupported runner %s/%s: use Linux or macOS on x64 or arm64", goos, goarch)
	}
	return "devsy-" + goos + "-" + goarch, nil
}

func releaseURL(api, version string) string {
	base := api + "/repos/" + repository + "/releases/"
	version = strings.TrimSpace(version)
	if version == "" || version == "latest" {
		return base + "latest"
	}
	if !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	return base + "tags/" + version
}

func get(ctx context.Context, url, token string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "setup-devsy")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

func findRelease(ctx context.Context, api, version, token string) (release, error) {
	var rel release
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	body, err := get(ctx, releaseURL(api, version), token)
	if err != nil {
		return rel, fmt.Errorf("find Devsy release %q: %w", version, err)
	}
	defer func() { _ = body.Close() }()
	err = json.NewDecoder(body).Decode(&rel)
	return rel, err
}

func install(ctx context.Context, rel release, temp string) (string, error) {
	name, err := assetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	for _, a := range rel.Assets {
		if a.Name != name {
			continue
		}
		want, ok := strings.CutPrefix(a.Digest, "sha256:")
		if !ok {
			return "", fmt.Errorf("release %s has no checksum for %s", rel.Tag, name)
		}
		dir, err := os.MkdirTemp(temp, "devsy-")
		if err != nil {
			return "", err
		}
		binary := filepath.Join(dir, "devsy")
		if err := download(ctx, a.URL, binary, want); err != nil {
			return "", err
		}
		fmt.Printf("Installed Devsy %s\n", rel.Tag)
		return binary, nil
	}
	return "", fmt.Errorf("release %s has no asset %s", rel.Tag, name)
}

func download(ctx context.Context, url, path, want string) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	body, err := get(ctx, url, "")
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, hash), body); err != nil {
		return err
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fmt.Errorf("checksum of %s is %s, expected %s", url, got, want)
	}
	return nil
}

func appendLine(path, line string) (err error) {
	if path == "" {
		return nil
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	_, err = fmt.Fprintln(file, line)
	return err
}

func ensureProvider(ctx context.Context, binary string) error {
	if exec.CommandContext(ctx, binary, "provider", "use", "docker").Run() == nil {
		return nil
	}
	return devsy(ctx, binary, "provider", "add", "docker")
}

func ciArgs(workspace, extra, command string) []string {
	args := []string{"ci", "--provider", "docker"}
	for _, line := range strings.Split(extra, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			args = append(args, line)
		}
	}
	if workspace = strings.TrimSpace(workspace); workspace == "" {
		workspace = "."
	}
	return append(args, "--run-cmd", command, workspace)
}

func devsy(ctx context.Context, binary string, args ...string) error {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Minute
	return cmd.Run()
}
