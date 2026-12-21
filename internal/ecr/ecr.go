// Package ecr fetches ECR authorization tokens and logs the local
// container tools (Docker, Podman, Helm) in to a registry with them.
//
// The password is only ever handed to the tool on stdin, like
// `docker login --password-stdin` expects, so the user's own
// credential helpers keep working and PickRole never has to touch
// ~/.docker/config.json. The password is never stored, logged or
// returned in an error: every failure is a fixed ecr.* code.
package ecr

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/smithy-go"

	"github.com/pickrole/pickrole/internal/awsenv"
	"github.com/pickrole/pickrole/internal/awsfiles"
	"github.com/pickrole/pickrole/internal/i18n"
)

// Fixed error codes. They are the only thing ever shown to the user or
// stored in the state file, so no SDK or tool output can leak a token.
const (
	CodeNoAccess          = "ecr.no_access"
	CodeTokenFailed       = "ecr.token_failed"
	CodeBadEndpoint       = "ecr.bad_endpoint"
	CodeDockerUnavailable = "ecr.docker_unavailable"
	CodePodmanUnavailable = "ecr.podman_unavailable"
	CodeHelmUnavailable   = "ecr.helm_unavailable"
	CodeTimeout           = "ecr.timeout"
	CodeLoginFailed       = "ecr.login_failed"
)

// ErrNoAccess means the loaded role cannot get an ECR token. Like
// CodeArtifact, that is expected for roles such as ReadOnly.
var ErrNoAccess = i18n.New(CodeNoAccess)

// Code returns the fixed ecr.* code of an error from this package, or ""
// for any other error.
func Code(err error) string {
	var e *i18n.Error
	if errors.As(err, &e) {
		return e.Key()
	}
	return ""
}

// Token is an ECR authorization token for one registry.
type Token struct {
	// Registry is the registry host only, e.g.
	// 123456789012.dkr.ecr.us-east-1.amazonaws.com. It comes from the
	// response's proxyEndpoint, never built here.
	Registry  string
	Password  string
	ExpiresAt time.Time
}

// GetToken asks ECR for an authorization token for registryID using the
// role credentials.
func GetToken(ctx context.Context, creds awsfiles.Credentials, region, registryID string) (Token, error) {
	cfg := aws.Config{
		Region:     region,
		HTTPClient: awsenv.HTTPClient(),
		Credentials: credentials.NewStaticCredentialsProvider(
			creds.AccessKeyID, creds.SecretAccessKey, creds.SessionToken),
	}
	client := ecr.NewFromConfig(cfg, func(o *ecr.Options) {
		o.BaseEndpoint = awsenv.Endpoint(awsenv.ECR)
	})
	out, err := client.GetAuthorizationToken(ctx, &ecr.GetAuthorizationTokenInput{
		RegistryIds: []string{registryID},
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && apiErr.ErrorCode() == "AccessDeniedException" {
			return Token{}, ErrNoAccess
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Token{}, i18n.New(CodeTimeout)
		}
		return Token{}, i18n.New(CodeTokenFailed)
	}
	if len(out.AuthorizationData) == 0 {
		return Token{}, i18n.New(CodeTokenFailed)
	}
	data := out.AuthorizationData[0]
	password, err := decodePassword(aws.ToString(data.AuthorizationToken))
	if err != nil {
		return Token{}, err
	}
	host, err := validateEndpoint(aws.ToString(data.ProxyEndpoint), registryID, region)
	if err != nil {
		return Token{}, err
	}
	return Token{
		Registry:  host,
		Password:  password,
		ExpiresAt: aws.ToTime(data.ExpiresAt),
	}, nil
}

// decodePassword decodes an authorizationToken: base64 of "AWS:<password>".
// The username must be AWS.
func decodePassword(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", i18n.New(CodeTokenFailed)
	}
	user, pass, ok := strings.Cut(string(raw), ":")
	if !ok || user != "AWS" || pass == "" {
		return "", i18n.New(CodeTokenFailed)
	}
	for i := 0; i < len(pass); i++ {
		if pass[i] < 0x20 || pass[i] == 0x7f {
			return "", i18n.New(CodeTokenFailed)
		}
	}
	return pass, nil
}

var registryHostRe = regexp.MustCompile(`^([0-9]{12})\.dkr\.ecr\.([a-z]{2}(?:-[a-z]+)+-[0-9]+)\.amazonaws\.com(\.cn)?$`)

// validateEndpoint checks the proxyEndpoint from the response and returns
// its host. The host is taken from the response only, and must be an
// https ECR host of registryID in region itself.
func validateEndpoint(endpoint, registryID, region string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", i18n.New(CodeBadEndpoint)
	}
	m := registryHostRe.FindStringSubmatch(u.Host)
	if m == nil || m[1] != registryID || m[2] != region {
		return "", i18n.New(CodeBadEndpoint)
	}
	return u.Host, nil
}

// MaskAccount shortens an account id for messages outside the account
// card: "…" plus the last 4 digits.
func MaskAccount(id string) string {
	if len(id) <= 4 {
		return "…" + id
	}
	return "…" + id[len(id)-4:]
}
