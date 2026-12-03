package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/404tk/cloudtoolkit/pkg/providers/internal/httpclient"
)

// Token is a cached bearer token.
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
}

// OAuthError preserves the raw Azure AD OAuth2 token endpoint error payload
// while tagging it as a remote authentication failure.
type OAuthError struct {
	StatusCode  int
	Code        string
	Description string
	Body        string
}

func (e *OAuthError) Error() string {
	if e == nil {
		return ""
	}
	code := strings.TrimSpace(e.Code)
	msg := strings.TrimSpace(e.Description)
	if idx := strings.Index(msg, "Trace ID:"); idx >= 0 {
		msg = strings.TrimSpace(msg[:idx])
	}
	parts := make([]string, 0, 2)
	if code != "" {
		parts = append(parts, code)
	}
	if msg != "" {
		parts = append(parts, msg)
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	return fmt.Sprintf("status=%d %s", e.StatusCode, strings.TrimSpace(e.Body))
}

func (e *OAuthError) IsRemoteError() bool {
	return e != nil
}

func (e *OAuthError) IsAuthFailure() bool {
	if e == nil {
		return false
	}
	if e.StatusCode == http.StatusBadRequest || e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden {
		return true
	}
	return strings.Contains(strings.ToUpper(e.Description), "AADSTS")
}

// TokenSource fetches and caches OAuth2 client credentials tokens.
type TokenSource struct {
	cred    Credential
	http    *http.Client
	clock   func() time.Time
	mu      sync.Mutex
	current Token
	scope   string

	tokenURL string
}

// NewTokenSource returns a TokenSource bound to the ARM resource scope of the
// credential's cloud.
func NewTokenSource(cred Credential, httpClient *http.Client) *TokenSource {
	return NewTokenSourceForScope(cred, httpClient, cred.Cloud.ResourceManagerEndpoint()+".default")
}

// NewTokenSourceForScope returns a TokenSource that mints tokens for an
// explicit OAuth2 scope (e.g. Microsoft Graph). Use the resource-suffixed
// `.default` form (e.g. "https://graph.microsoft.com/.default").
func NewTokenSourceForScope(cred Credential, httpClient *http.Client, scope string) *TokenSource {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &TokenSource{
		cred:  cred,
		http:  httpClient,
		clock: time.Now,
		scope: scope,
	}
}

func (s *TokenSource) Token(ctx context.Context) (Token, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := s.cred.Validate(); err != nil {
		return Token{}, err
	}
	now := s.now()
	if token, ok := s.cached(now); ok {
		return token, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now = s.now()
	if token, ok := s.cachedLocked(now); ok {
		return token, nil
	}

	token, err := s.fetch(ctx, now)
	if err != nil {
		return Token{}, err
	}
	s.current = token
	return token, nil
}

func (s *TokenSource) cached(now time.Time) (Token, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cachedLocked(now)
}

func (s *TokenSource) cachedLocked(now time.Time) (Token, bool) {
	if strings.TrimSpace(s.current.AccessToken) == "" {
		return Token{}, false
	}
	if !s.current.ExpiresAt.After(now.Add(60 * time.Second)) {
		return Token{}, false
	}
	return s.current, true
}

func (s *TokenSource) fetch(ctx context.Context, now time.Time) (Token, error) {
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", s.cred.ClientID)
	form.Set("client_secret", s.cred.ClientSecret)
	scope := strings.TrimSpace(s.scope)
	if scope == "" {
		scope = s.cred.Cloud.ResourceManagerEndpoint() + ".default"
	}
	form.Set("scope", scope)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint(), strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.http.Do(req)
	if err != nil {
		return Token{}, err
	}
	defer httpclient.CloseResponse(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Token{}, fmt.Errorf("read azure oauth2 response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var tokenErr struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		if err := json.Unmarshal(body, &tokenErr); err == nil &&
			(strings.TrimSpace(tokenErr.Error) != "" || strings.TrimSpace(tokenErr.ErrorDescription) != "") {
			return Token{}, &OAuthError{
				StatusCode:  resp.StatusCode,
				Code:        strings.TrimSpace(tokenErr.Error),
				Description: strings.TrimSpace(tokenErr.ErrorDescription),
			}
		}
		return Token{}, &OAuthError{
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(body)),
		}
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		return Token{}, fmt.Errorf("decode azure oauth2 response: %w", err)
	}
	if strings.TrimSpace(tokenResp.AccessToken) == "" {
		return Token{}, fmt.Errorf("azure oauth2: empty access_token")
	}
	if tokenResp.ExpiresIn <= 0 {
		return Token{}, fmt.Errorf("azure oauth2: invalid expires_in")
	}
	return Token{
		AccessToken: tokenResp.AccessToken,
		ExpiresAt:   now.Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
	}, nil
}

func (s *TokenSource) endpoint() string {
	if strings.TrimSpace(s.tokenURL) != "" {
		return s.tokenURL
	}
	base := strings.TrimRight(s.cred.Cloud.ActiveDirectoryEndpoint(), "/")
	tenant := strings.Trim(strings.TrimSpace(s.cred.TenantID), "/")
	return base + "/" + tenant + "/oauth2/v2.0/token"
}

func (s *TokenSource) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// SetCachedToken seeds a TokenSource with a pre-baked Token. Tests use it to
// bypass the OAuth2 round trip when only the downstream API matters.
func SetCachedToken(s *TokenSource, token Token) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = token
}
