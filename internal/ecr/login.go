package ecr

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pickrole/pickrole/internal/i18n"
)

// LoginTimeout bounds one tool login.
const LoginTimeout = 60 * time.Second

// maxCapture bounds what a tool may write while PickRole reads it only to
// classify the failure. The captured output is never returned or logged.
const maxCapture = 64 << 10

// Tools Login knows.
const (
	ToolDocker = "docker"
	ToolPodman = "podman"
	ToolHelm   = "helm"
)

// unavailableCode is the fixed code for a tool that is not there or whose
// daemon is down.
func unavailableCode(tool string) string {
	switch tool {
	case ToolPodman:
		return CodePodmanUnavailable
	case ToolHelm:
		return CodeHelmUnavailable
	default:
		return CodeDockerUnavailable
	}
}

// loginArgs is the exact argument list for a login. The password never
// appears here: it goes to the tool on stdin only.
func loginArgs(tool, registry string) []string {
	if tool == ToolHelm {
		return []string{"registry", "login", "--username", "AWS", "--password-stdin", registry}
	}
	return []string{"login", "--username", "AWS", "--password-stdin", registry}
}

// limitedBuffer keeps at most maxCapture bytes.
type limitedBuffer struct {
	buf []byte
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(b.buf) < maxCapture {
		b.buf = append(b.buf, p...)
		if len(b.buf) > maxCapture {
			b.buf = b.buf[:maxCapture]
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string { return string(b.buf) }

// daemonDownPhrases are the tool messages that mean "the tool (or its
// daemon) is not there", as opposed to a failed login.
var daemonDownPhrases = []string{
	"Cannot connect to the Docker daemon",
	"Is the docker daemon running",
	"Cannot connect to Podman",
	"connection refused",
}

// classify turns a tool run into a fixed error code, looking only at the
// bounded captured output. The output itself goes nowhere.
func classify(tool string, output string, timedOut bool) error {
	if timedOut {
		return i18n.New(CodeTimeout)
	}
	for _, phrase := range daemonDownPhrases {
		if strings.Contains(output, phrase) {
			return i18n.New(unavailableCode(tool))
		}
	}
	return i18n.New(CodeLoginFailed)
}

// Login logs tool (docker, podman or helm) in to registry, feeding the
// password on stdin. The environment is inherited unchanged, so
// DOCKER_HOST, DOCKER_CONFIG and credential helpers keep working; no
// shell is involved, ever.
func Login(ctx context.Context, tool, registry, password string) error {
	switch tool {
	case ToolDocker, ToolPodman, ToolHelm:
	default:
		return i18n.New(CodeLoginFailed)
	}
	if !registryHostRe.MatchString(registry) {
		return i18n.New(CodeBadEndpoint)
	}
	bin, err := exec.LookPath(tool)
	if err != nil {
		return i18n.New(unavailableCode(tool))
	}
	if runtime.GOOS == "windows" {
		// A .bat/.cmd would run through cmd.exe; treat it as unavailable.
		switch strings.ToLower(filepath.Ext(bin)) {
		case ".bat", ".cmd":
			return i18n.New(unavailableCode(tool))
		}
	}
	ctx, cancel := context.WithTimeout(ctx, LoginTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, loginArgs(tool, registry)...)
	cmd.Stdin = strings.NewReader(password)
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	hideWindow(cmd)

	err = cmd.Run()
	if err == nil {
		return nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return i18n.New(CodeTimeout)
	}
	return classify(tool, out.String(), false)
}
