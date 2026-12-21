package ecr

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

func TestDecodePassword(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString([]byte("AWS:s3cr3t-value"))
	got, err := decodePassword(enc)
	if err != nil || got != "s3cr3t-value" {
		t.Errorf("decodePassword = %q, %v", got, err)
	}
	bad := []string{
		"not base64!",
		base64.StdEncoding.EncodeToString([]byte("bob:s3cr3t")),
		base64.StdEncoding.EncodeToString([]byte("AWS:")),
		base64.StdEncoding.EncodeToString([]byte("no-colon")),
		base64.StdEncoding.EncodeToString([]byte("AWS:bad\nvalue")),
		base64.StdEncoding.EncodeToString([]byte("AWS:bad\rvalue")),
		base64.StdEncoding.EncodeToString([]byte("AWS:bad\tvalue")),
		base64.StdEncoding.EncodeToString([]byte("AWS:bad\x7fvalue")),
		base64.StdEncoding.EncodeToString([]byte("AWS:bad\x00value")),
	}
	for _, in := range bad {
		if _, err := decodePassword(in); Code(err) != CodeTokenFailed {
			t.Errorf("decodePassword(%q): err = %v, want %s", in, err, CodeTokenFailed)
		}
	}
}

func TestValidateEndpoint(t *testing.T) {
	id := "123456789012"
	ok := "https://" + id + ".dkr.ecr.us-east-1.amazonaws.com"
	host, err := validateEndpoint(ok, id, "us-east-1")
	if err != nil || host != id+".dkr.ecr.us-east-1.amazonaws.com" {
		t.Errorf("validateEndpoint(ok) = %q, %v", host, err)
	}
	cn := "https://" + id + ".dkr.ecr.cn-north-1.amazonaws.com.cn"
	if _, err := validateEndpoint(cn, id, "cn-north-1"); err != nil {
		t.Errorf("validateEndpoint(cn) = %v", err)
	}
	bad := map[string]string{
		"http":          "http://" + id + ".dkr.ecr.us-east-1.amazonaws.com",
		"wrong host":    "https://example.com",
		"other account": "https://999999999999.dkr.ecr.us-east-1.amazonaws.com",
		"not ecr":       "https://" + id + ".dkr.ecr.us-east-1.example.com",
		"userinfo":      "https://user@" + id + ".dkr.ecr.us-east-1.amazonaws.com",
		"garbage":       "://noscheme",
		"loose region":  "https://" + id + ".dkr.ecr.us-east1.amazonaws.com",
	}
	for name, in := range bad {
		if _, err := validateEndpoint(in, id, "us-east-1"); Code(err) != CodeBadEndpoint {
			t.Errorf("%s: err = %v, want %s", name, err, CodeBadEndpoint)
		}
	}
	// The host's region label must equal the requested region.
	if _, err := validateEndpoint(ok, id, "eu-west-1"); Code(err) != CodeBadEndpoint {
		t.Errorf("wrong region: err = %v, want %s", err, CodeBadEndpoint)
	}
}

func TestLoginRejectsBadRegistry(t *testing.T) {
	for _, registry := range []string{
		"",
		"--password-stdin",
		"-evil.example.com",
		"example.com",
		"https://123456789012.dkr.ecr.us-east-1.amazonaws.com",
		"123456789012.dkr.ecr.us-east-1.amazonaws.com/path",
		"12345678901.dkr.ecr.us-east-1.amazonaws.com",
		"123456789012.dkr.ecr.us-east1.amazonaws.com",
	} {
		err := Login(context.Background(), ToolDocker, registry, "s3cr3t-value")
		if Code(err) != CodeBadEndpoint {
			t.Errorf("Login(registry=%q): err = %v, want %s", registry, err, CodeBadEndpoint)
		}
	}
}

func TestLoginArgsNeverContainPassword(t *testing.T) {
	const registry = "123456789012.dkr.ecr.us-east-1.amazonaws.com"
	const secret = "s3cr3t-value-that-must-not-appear"
	for tool, want := range map[string][]string{
		ToolDocker: {"login", "--username", "AWS", "--password-stdin", registry},
		ToolPodman: {"login", "--username", "AWS", "--password-stdin", registry},
		ToolHelm:   {"registry", "login", "--username", "AWS", "--password-stdin", registry},
	} {
		got := loginArgs(tool, registry)
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s args = %v, want %v", tool, got, want)
		}
		for _, a := range got {
			if strings.Contains(a, secret) {
				t.Errorf("%s arg %q contains the password", tool, a)
			}
		}
	}
	if got := loginArgs(ToolDocker, registry); strings.Contains(strings.Join(got, " "), secret) {
		t.Error("args contain the password")
	}
}

func TestClassifyStderr(t *testing.T) {
	cases := []struct {
		tool, out, want string
	}{
		{ToolDocker, "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?", CodeDockerUnavailable},
		{ToolDocker, "permission denied while trying to connect", CodeLoginFailed},
		{ToolPodman, "Cannot connect to Podman", CodePodmanUnavailable},
		{ToolHelm, "connection refused", CodeHelmUnavailable},
	}
	for _, c := range cases {
		if err := classify(c.tool, c.out, false); Code(err) != c.want {
			t.Errorf("classify(%s, %q) = %v, want %s", c.tool, c.out, err, c.want)
		}
	}
	if err := classify(ToolDocker, "", true); Code(err) != CodeTimeout {
		t.Errorf("classify(timeout) = %v, want %s", err, CodeTimeout)
	}
}

func TestMaskAccount(t *testing.T) {
	if got := MaskAccount("123456789012"); got != "…9012" {
		t.Errorf("MaskAccount = %q", got)
	}
}

func TestLimitedBufferBounds(t *testing.T) {
	var b limitedBuffer
	b.Write([]byte(strings.Repeat("x", maxCapture*2)))
	if len(b.buf) != maxCapture {
		t.Errorf("buffer = %d bytes, want %d", len(b.buf), maxCapture)
	}
}
