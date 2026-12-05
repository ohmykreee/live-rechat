package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

const tokenRefreshWindow = 10 * time.Minute

type authState struct {
	mu sync.Mutex

	clientID     string
	clientSecret string
	accessToken  string
	refreshToken string

	login     string
	userID    string
	scopes    []string
	expiresAt time.Time

	rt     source.Runtime
	logger *slog.Logger
}

func newAuth(cfg Config, rt source.Runtime, logger *slog.Logger) *authState {
	return &authState{
		clientID:     strings.TrimSpace(cfg.ClientID),
		clientSecret: strings.TrimSpace(cfg.ClientSecret),
		accessToken:  strings.TrimSpace(cfg.AccessToken),
		refreshToken: strings.TrimSpace(cfg.RefreshToken),
		rt:           rt,
		logger:       logger,
	}
}

func (a *authState) current() (clientID, accessToken, userID, login string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.clientID, a.accessToken, a.userID, a.login
}

// ensure validates the token at startup and refreshes it when it is close to
// expiring.
func (a *authState) ensure(ctx context.Context, client *http.Client) error {
	a.mu.Lock()
	token := a.accessToken
	expiresAt := a.expiresAt
	refreshToken := a.refreshToken
	a.mu.Unlock()
	if token == "" {
		return errors.New("enter a Twitch access token before enabling Twitch")
	}
	needsCheck := expiresAt.IsZero() || time.Until(expiresAt) < tokenRefreshWindow
	if needsCheck {
		err := a.validate(ctx, client)
		if err != nil {
			if !errors.Is(err, errAccessTokenRejected) {
				return err
			}
			if refreshToken == "" {
				return errors.New("the Twitch access token is invalid or expired; refresh it in the Twitch settings or add a refresh token")
			}
		}
		a.mu.Lock()
		expiresAt = a.expiresAt
		a.mu.Unlock()
		if err == nil && time.Until(expiresAt) >= tokenRefreshWindow {
			return a.requireUserToken()
		}
	}
	if err := a.refresh(ctx, client); err != nil {
		return err
	}
	return a.requireUserToken()
}

func (a *authState) hasScope(scope string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, candidate := range a.scopes {
		if candidate == scope {
			return true
		}
	}
	return false
}

func (a *authState) requireUserToken() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.userID == "" {
		return errors.New("the Twitch token is an app access token; use a user access token with chat and channel scopes")
	}
	return nil
}

func (a *authState) validate(ctx context.Context, client *http.Client) error {
	a.mu.Lock()
	token := a.accessToken
	a.mu.Unlock()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, oauthBase+"/validate", nil)
	if err != nil {
		return errors.New("cannot prepare the Twitch token check")
	}
	request.Header.Set("Authorization", "OAuth "+token)
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot reach Twitch, check the network and try again")
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode == http.StatusUnauthorized {
		return errAccessTokenRejected
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Twitch token check returned status %d", response.StatusCode)
	}
	var payload struct {
		ClientID  string   `json:"client_id"`
		Login     string   `json:"login"`
		UserID    string   `json:"user_id"`
		Scopes    []string `json:"scopes"`
		ExpiresIn int      `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return errors.New("Twitch returned an unreadable token check, try again later")
	}
	a.mu.Lock()
	if a.clientID == "" {
		a.clientID = payload.ClientID
	}
	a.login = payload.Login
	a.userID = payload.UserID
	a.scopes = payload.Scopes
	if payload.ExpiresIn > 0 {
		a.expiresAt = time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	}
	a.mu.Unlock()
	return nil
}

func (a *authState) refresh(ctx context.Context, client *http.Client) error {
	a.mu.Lock()
	refreshToken := a.refreshToken
	clientID := a.clientID
	clientSecret := a.clientSecret
	a.mu.Unlock()
	if refreshToken == "" || clientID == "" {
		return errors.New("the Twitch access token expired and no refresh token is configured; enter a new access token")
	}
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
	}
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, oauthBase+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("cannot prepare the Twitch token refresh")
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cannot reach Twitch to refresh the token, check the network and try again")
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode != http.StatusOK {
		return errors.New("the Twitch refresh token is no longer valid; enter a new access token in the Twitch settings")
	}
	var payload struct {
		AccessToken  string   `json:"access_token"`
		RefreshToken string   `json:"refresh_token"`
		ExpiresIn    int      `json:"expires_in"`
		Scope        []string `json:"scope"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.AccessToken == "" {
		return errors.New("Twitch returned an unreadable token refresh, try again later")
	}
	a.mu.Lock()
	a.accessToken = payload.AccessToken
	if payload.RefreshToken != "" {
		a.refreshToken = payload.RefreshToken
	}
	if payload.ExpiresIn > 0 {
		a.expiresAt = time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	} else {
		a.expiresAt = time.Now().Add(3 * time.Hour)
	}
	if payload.Scope != nil {
		a.scopes = payload.Scope
	}
	rotatedRefresh := a.refreshToken
	a.mu.Unlock()
	if writer, ok := a.rt.(source.CredentialWriter); ok {
		writer.SaveCredentials(domain.PlatformTwitch, map[string]string{
			"access_token":  payload.AccessToken,
			"refresh_token": rotatedRefresh,
		})
	}
	if a.logger != nil {
		a.logger.Info("twitch token refreshed")
	}
	return nil
}

// doHelix performs an authenticated Helix request and retries once after a
// rejected token.
func (a *authState) doHelix(ctx context.Context, client *http.Client, method, path string, query url.Values, body any) ([]byte, error) {
	endpoint := helixBase + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var payload []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New("cannot prepare the Twitch request")
		}
		payload = encoded
	}
	for attempt := 0; attempt < 2; attempt++ {
		clientID, accessToken, _, _ := a.current()
		if clientID == "" {
			return nil, errors.New("enter the Twitch application client ID before enabling EventSub")
		}
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			return nil, errors.New("cannot prepare the Twitch request")
		}
		request.Header.Set("Client-Id", clientID)
		request.Header.Set("Authorization", "Bearer "+accessToken)
		if payload != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		response, err := client.Do(request)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("cannot reach Twitch, check the network and try again")
		}
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, 4<<20))
		response.Body.Close()
		if readErr != nil {
			return nil, errors.New("cannot read the Twitch response, try again later")
		}
		if response.StatusCode == http.StatusUnauthorized && attempt == 0 {
			if refreshErr := a.refresh(ctx, client); refreshErr == nil {
				continue
			}
			return nil, errors.New("Twitch rejected the access token; update it in the Twitch settings")
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, decodeError(response.StatusCode, raw)
		}
		return raw, nil
	}
	return nil, errors.New("Twitch rejected the access token; update it in the Twitch settings")
}
