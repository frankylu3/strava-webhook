package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// StravaClient handles all Strava API and OAuth calls.
type StravaClient struct {
	ClientID     string
	ClientSecret string
	httpClient   *http.Client
}

func (sc *StravaClient) client() *http.Client {
	if sc.httpClient == nil {
		sc.httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return sc.httpClient
}

// Activity holds the fields we care about from GET /activities/{id}.
type Activity struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SportType string `json:"sport_type"`
}

// TokenResponse is returned by both the authorization code and refresh flows.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAt    int64  `json:"expires_at"`
	AthleteID    int64  `json:"athlete_id,omitempty"`
	Athlete      struct {
		ID int64 `json:"id"`
	} `json:"athlete"`
}

// ExchangeCode trades a one-time auth code for access + refresh tokens.
func (sc *StravaClient) ExchangeCode(code string) (*TokenResponse, error) {
	resp, err := sc.client().PostForm("https://www.strava.com/oauth/token", url.Values{
		"client_id":     {sc.ClientID},
		"client_secret": {sc.ClientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var tr TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, err
	}
	// Flatten athlete ID so it persists in the token file
	if tr.AthleteID == 0 {
		tr.AthleteID = tr.Athlete.ID
	}
	return &tr, nil
}

// refreshToken fetches a new access token using the stored refresh token.
func (sc *StravaClient) refreshToken(refreshToken string) (*TokenResponse, error) {
	resp, err := sc.client().PostForm("https://www.strava.com/oauth/token", url.Values{
		"client_id":     {sc.ClientID},
		"client_secret": {sc.ClientSecret},
		"refresh_token": {refreshToken},
		"grant_type":    {"refresh_token"},
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var tr TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, err
	}
	return &tr, nil
}

// EnsureFreshToken refreshes the access token if it expires within 60 seconds.
func (sc *StravaClient) EnsureFreshToken(t *TokenResponse) (*TokenResponse, error) {
	if time.Now().Unix() < t.ExpiresAt-60 {
		return t, nil
	}
	fresh, err := sc.refreshToken(t.RefreshToken)
	if err != nil {
		return nil, err
	}
	// Carry over the athlete ID which the refresh response doesn't include
	fresh.AthleteID = t.AthleteID
	return fresh, nil
}

// GetActivity fetches a single activity by ID.
func (sc *StravaClient) GetActivity(accessToken string, id int64) (*Activity, error) {
	req, _ := http.NewRequest("GET", fmt.Sprintf("https://www.strava.com/api/v3/activities/%d", id), nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := sc.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET activity %d: status %d", id, resp.StatusCode)
	}

	var a Activity
	return &a, json.NewDecoder(resp.Body).Decode(&a)
}

// UpdateActivity sends a partial update to PUT /activities/{id}.
// body should be a JSON-encoded map of fields to update.
func (sc *StravaClient) UpdateActivity(accessToken string, id int64, body []byte) error {
	req, _ := http.NewRequest("PUT",
		fmt.Sprintf("https://www.strava.com/api/v3/activities/%d", id),
		bytes.NewReader(body),
	)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := sc.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("PUT activity %d: status %d", id, resp.StatusCode)
	}
	return nil
}
