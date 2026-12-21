package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pickrole/pickrole/internal/config"
	"github.com/pickrole/pickrole/internal/fakeaws"
)

// --- Fake container tool ----------------------------------------------------
//
// The tests copy this test binary to a temp dir as `docker` (or podman /
// helm) and put only that dir on PATH. When that copy runs, TestMain sees
// PICKROLE_FAKE_TOOL and acts as the tool: it records its argv and the
// sha256 of stdin (never the stdin itself) and exits per mode.

type fakeToolRecord struct {
	Tool        string   `json:"tool"`
	Argv        []string `json:"argv"`
	StdinSha256 string   `json:"stdinSha256"`
}

func runFakeTool() int {
	mode := os.Getenv("PICKROLE_FAKE_TOOL_MODE")
	data, _ := io.ReadAll(os.Stdin)
	sum := sha256.Sum256(data)
	tool := filepath.Base(os.Args[0])
	tool = strings.TrimSuffix(tool, filepath.Ext(tool))
	rec := fakeToolRecord{Tool: tool, Argv: os.Args[1:], StdinSha256: hex.EncodeToString(sum[:])}
	if path := os.Getenv("PICKROLE_FAKE_TOOL_RECORD"); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			line, _ := json.Marshal(rec)
			_, _ = f.Write(append(line, '\n'))
			_ = f.Close()
		}
	}
	switch mode {
	case "daemon":
		fmt.Fprintln(os.Stderr, "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?")
		return 1
	case "fail":
		fmt.Fprintln(os.Stderr, "denied: requested access to the resource is denied")
		return 1
	case "echo-stdin":
		// Echoes the password it got on stdin back to stderr and fails:
		// the canary must still appear nowhere.
		fmt.Fprint(os.Stderr, string(data))
		return 1
	default:
		fmt.Println("Login Succeeded")
		return 0
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("PICKROLE_FAKE_TOOL") != "" {
		os.Exit(runFakeTool())
	}
	os.Exit(m.Run())
}

// installFakeTool copies the test binary as <name> in a dir that becomes
// the whole PATH, and returns the record file path.
func installFakeTool(t *testing.T, mode string, names ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	toolDir := t.TempDir()
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(toolDir, name+ext), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	record := filepath.Join(t.TempDir(), "tool-record.jsonl")
	t.Setenv("PATH", toolDir)
	t.Setenv("PICKROLE_FAKE_TOOL", "1")
	t.Setenv("PICKROLE_FAKE_TOOL_MODE", mode)
	t.Setenv("PICKROLE_FAKE_TOOL_RECORD", record)
	return record
}

func fakeToolRecords(t *testing.T, record string) []fakeToolRecord {
	t.Helper()
	data, err := os.ReadFile(record)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []fakeToolRecord
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var r fakeToolRecord
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// setupECR starts a logged-in service against the fake AWS with ECR on.
// mutate may adjust the config before it is saved.
func setupECR(t *testing.T, opts fakeaws.Options, mutate func(*config.Config)) (*Service, *fakeaws.Server) {
	t.Helper()
	isolate(t)
	opts.AutoApprove = true
	if opts.PollInterval == 0 {
		opts.PollInterval = time.Second
	}
	fake := fakeaws.New(opts)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	t.Setenv("AWS_ENDPOINT_URL", srv.URL)
	t.Setenv("AWS_ENDPOINT_URL_ECR", srv.URL)

	svc, start := New(Build{Version: "test"})
	start(context.Background(), &fakePlatform{})
	cfg := svc.DefaultConfig()
	cfg.SSO.StartURL = "https://pickrole-fake.awsapps.com/start"
	cfg.CodeArtifact.Enabled = false
	cfg.ECR.Enabled = true
	cfg.ECR.Tools = config.ECRTools{Docker: true}
	if mutate != nil {
		mutate(&cfg)
	}
	if _, err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartLogin(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.WaitLogin(); err != nil {
		t.Fatal(err)
	}
	return svc, fake
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestECRLoginDeveloper(t *testing.T) {
	expiry := time.Now().Add(12 * time.Hour).Truncate(time.Second)
	record := installFakeTool(t, "ok", "docker")
	const password = "fake-ecr-password"
	svc, _ := setupECR(t, fakeaws.Options{ECRPassword: password, ECRExpiresAt: expiry}, nil)

	res, err := svc.LoadProfile("111111111111", "Developer")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Active.ECR {
		t.Errorf("Active.ECR = false, warnings %v", res.Warnings)
	}
	if !res.Active.ECRExpiresAt.Equal(expiry) {
		t.Errorf("ECRExpiresAt = %v, want %v", res.Active.ECRExpiresAt, expiry)
	}
	if res.Active.ECRError != "" {
		t.Errorf("ECRError = %q", res.Active.ECRError)
	}
	if !svc.Overview().ECRAccess["111111111111/Developer"] {
		t.Errorf("ecrAccess = %v", svc.Overview().ECRAccess)
	}
	recs := fakeToolRecords(t, record)
	if len(recs) != 1 {
		t.Fatalf("tool runs = %d, want 1", len(recs))
	}
	wantArgv := []string{"login", "--username", "AWS", "--password-stdin",
		"111111111111.dkr.ecr.us-east-1.amazonaws.com"}
	if strings.Join(recs[0].Argv, " ") != strings.Join(wantArgv, " ") {
		t.Errorf("argv = %v, want %v", recs[0].Argv, wantArgv)
	}
	if recs[0].StdinSha256 != sha256Hex(password) {
		t.Errorf("stdin sha does not match the fake password")
	}
}

func TestECRNoAccessReadOnly(t *testing.T) {
	record := installFakeTool(t, "ok", "docker")
	svc, _ := setupECR(t, fakeaws.Options{}, nil)

	res, err := svc.LoadProfile("111111111111", "ReadOnly")
	if err != nil {
		t.Fatal(err)
	}
	if res.Active.ECR || res.Active.ECRError != "ecr.no_access" {
		t.Errorf("active ECR = %v error %q", res.Active.ECR, res.Active.ECRError)
	}
	if svc.Overview().ECRAccess["111111111111/ReadOnly"] {
		t.Errorf("ecrAccess should be false: %v", svc.Overview().ECRAccess)
	}
	if recs := fakeToolRecords(t, record); len(recs) != 0 {
		t.Errorf("tool must not run without a token: %v", recs)
	}
}

func TestECRNoDockerOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	svc, _ := setupECR(t, fakeaws.Options{}, nil)

	res, err := svc.LoadProfile("111111111111", "Developer")
	if err != nil {
		t.Fatal(err)
	}
	if res.Active.ECR || res.Active.ECRError != "ecr.docker_unavailable" {
		t.Errorf("active ECR = %v error %q warnings %v", res.Active.ECR, res.Active.ECRError, res.Warnings)
	}
}

func TestECRDaemonDown(t *testing.T) {
	installFakeTool(t, "daemon", "docker")
	svc, _ := setupECR(t, fakeaws.Options{}, nil)

	res, err := svc.LoadProfile("111111111111", "Developer")
	if err != nil {
		t.Fatal(err)
	}
	if res.Active.ECR || res.Active.ECRError != "ecr.docker_unavailable" {
		t.Errorf("active ECR = %v error %q warnings %v", res.Active.ECR, res.Active.ECRError, res.Warnings)
	}
}

func TestECRProductionSkippedUnlessAllowed(t *testing.T) {
	t.Run("skipped", func(t *testing.T) {
		record := installFakeTool(t, "ok", "docker")
		svc, fake := setupECR(t, fakeaws.Options{}, nil)
		res, err := svc.LoadProfile("111111111113", "Developer") // platform-prod
		if err != nil {
			t.Fatal(err)
		}
		if res.Active.ECR || fake.ECRCalls() != 0 {
			t.Errorf("ECR must be skipped in production: ecr=%v calls=%d", res.Active.ECR, fake.ECRCalls())
		}
		if recs := fakeToolRecords(t, record); len(recs) != 0 {
			t.Errorf("tool must not run: %v", recs)
		}
	})
	t.Run("allowed", func(t *testing.T) {
		record := installFakeTool(t, "ok", "docker")
		svc, _ := setupECR(t, fakeaws.Options{}, func(c *config.Config) {
			c.ECR.InProduction = true
		})
		res, err := svc.LoadProfile("111111111113", "Developer")
		if err != nil {
			t.Fatal(err)
		}
		if !res.Active.ECR {
			t.Errorf("expected an ECR login in production, warnings %v", res.Warnings)
		}
		if recs := fakeToolRecords(t, record); len(recs) != 1 ||
			!strings.Contains(strings.Join(recs[0].Argv, " "), "111111111113.dkr.ecr.") {
			t.Errorf("records = %v", recs)
		}
	})
}

func TestECRLogsInToEachAccountsOwnHost(t *testing.T) {
	record := installFakeTool(t, "ok", "docker")
	svc, _ := setupECR(t, fakeaws.Options{}, nil)

	if _, err := svc.LoadProfile("111111111111", "Developer"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoadProfile("222222222221", "Developer"); err != nil {
		t.Fatal(err)
	}
	recs := fakeToolRecords(t, record)
	if len(recs) != 2 {
		t.Fatalf("tool runs = %d, want 2", len(recs))
	}
	for i, id := range []string{"111111111111", "222222222221"} {
		host := id + ".dkr.ecr.us-east-1.amazonaws.com"
		if got := recs[i].Argv[len(recs[i].Argv)-1]; got != host {
			t.Errorf("run %d host = %q, want %q", i, got, host)
		}
	}
}

func TestECRLogsInToOwnAccountRegions(t *testing.T) {
	record := installFakeTool(t, "ok", "docker")
	svc, _ := setupECR(t, fakeaws.Options{}, func(c *config.Config) {
		c.SSO.Region = "sa-east-1"
		c.ECR.Regions = []string{"us-east-1", "eu-west-1"}
	})

	res, err := svc.LoadProfile("111111111111", "Developer")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Active.ECR {
		t.Errorf("Active.ECR = false, warnings %v", res.Warnings)
	}
	if !svc.Overview().ECRAccess["111111111111/Developer"] {
		t.Errorf("ecrAccess = %v", svc.Overview().ECRAccess)
	}
	recs := fakeToolRecords(t, record)
	if len(recs) != 2 {
		t.Fatalf("tool runs = %d, want 2: %v", len(recs), recs)
	}
	for i, region := range []string{"us-east-1", "eu-west-1"} {
		host := "111111111111.dkr.ecr." + region + ".amazonaws.com"
		if got := recs[i].Argv[len(recs[i].Argv)-1]; got != host {
			t.Errorf("run %d host = %q, want %q", i, got, host)
		}
		for _, rec := range recs {
			if strings.Contains(strings.Join(rec.Argv, " "), ".dkr.ecr.sa-east-1.") {
				t.Errorf("must not log in to the SSO region when regions are set: %v", rec.Argv)
			}
		}
	}
}

func TestECRRenewalDueOnECRExpiry(t *testing.T) {
	expiry := time.Now().Add(5 * time.Minute).Truncate(time.Second)
	record := installFakeTool(t, "ok", "docker")
	svc, _ := setupECR(t, fakeaws.Options{ECRExpiresAt: expiry}, nil)

	res, err := svc.LoadProfile("111111111111", "Developer")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Active.ECR {
		t.Fatalf("expected ECR login, warnings %v", res.Warnings)
	}
	// Credentials still have ~1h, but the ECR token expires in 5 minutes.
	renewed, err := svc.renewDue(time.Now())
	if err != nil || !renewed {
		t.Fatalf("renewDue = %v, %v; want a renewal", renewed, err)
	}
	if recs := fakeToolRecords(t, record); len(recs) != 2 {
		t.Errorf("tool runs after renewal = %d, want 2", len(recs))
	}
}

func TestECRCanaryNotLeaked(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mode    string
		wantECR bool
	}{
		{"ok", "ok", true},
		{"tool echoes stdin to stderr and fails", "echo-stdin", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := installFakeTool(t, tc.mode, "docker")
			rnd := make([]byte, 16)
			if _, err := rand.Read(rnd); err != nil {
				t.Fatal(err)
			}
			canary := "pickrole-canary-" + hex.EncodeToString(rnd)
			svc, _ := setupECR(t, fakeaws.Options{ECRPassword: canary}, nil)

			// Capture this process's stdout/stderr during the flow.
			capture, err := os.Create(filepath.Join(t.TempDir(), "captured.txt"))
			if err != nil {
				t.Fatal(err)
			}
			oldOut, oldErr := os.Stdout, os.Stderr
			os.Stdout, os.Stderr = capture, capture
			res, loadErr := svc.LoadProfile("111111111111", "Developer")
			os.Stdout, os.Stderr = oldOut, oldErr
			if err := capture.Close(); err != nil {
				t.Fatal(err)
			}
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if tc.wantECR {
				if !res.Active.ECR {
					t.Fatalf("expected ECR login, warnings %v", res.Warnings)
				}
			} else {
				if res.Active.ECR || res.Active.ECRError != "ecr.login_failed" {
					t.Fatalf("expected a failed ECR login, got ecr=%v error %q warnings %v",
						res.Active.ECR, res.Active.ECRError, res.Warnings)
				}
			}

			b64Canary := base64.StdEncoding.EncodeToString([]byte(canary))
			b64Token := base64.StdEncoding.EncodeToString([]byte("AWS:" + canary))
			assertClean := func(where, text string) {
				t.Helper()
				for _, secret := range []string{canary, b64Canary, b64Token} {
					if strings.Contains(text, secret) {
						t.Errorf("secret leaked into %s", where)
					}
				}
			}

			// Files under the config and cache dirs.
			for _, base := range []string{configDir(t), cacheDirOf(t)} {
				_ = filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
					if err != nil || info.IsDir() {
						return nil
					}
					data, rerr := os.ReadFile(path)
					if rerr != nil {
						return nil
					}
					assertClean(path, string(data))
					return nil
				})
			}
			captured, _ := os.ReadFile(capture.Name())
			assertClean("captured stdout/stderr", string(captured))

			recData, _ := os.ReadFile(record)
			assertClean("tool record", string(recData))
			// Only the stdin sha may match the password: check it does, so the
			// flow really used this password.
			recs := fakeToolRecords(t, record)
			if len(recs) != 1 || recs[0].StdinSha256 != sha256Hex(canary) {
				t.Errorf("expected one tool run with the canary on stdin: %+v", recs)
			}

			resJSON, _ := json.Marshal(res)
			assertClean("LoadResult JSON", string(resJSON))
			ovJSON, _ := json.Marshal(svc.Overview())
			assertClean("Overview JSON", string(ovJSON))
			assertClean("warnings", strings.Join(res.Warnings, "\n"))
		})
	}
}

func configDir(t *testing.T) string {
	t.Helper()
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func cacheDirOf(t *testing.T) string {
	t.Helper()
	base, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(base, "pickrole")
}
