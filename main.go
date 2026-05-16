package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	clientID := mustEnv("STRAVA_CLIENT_ID")
	clientSecret := mustEnv("STRAVA_CLIENT_SECRET")
	verifyToken := mustEnv("STRAVA_VERIFY_TOKEN")
	baseURL := mustEnv("BASE_URL") // e.g. https://your-app.railway.app
	port := envOr("PORT", "8080")
	tokenFile := envOr("TOKEN_FILE", "tokens.json")

	ts := &TokenStore{path: tokenFile}
	sc := &StravaClient{ClientID: clientID, ClientSecret: clientSecret}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Step 1: visit /auth to kick off the OAuth flow
	r.Get("/auth", func(w http.ResponseWriter, r *http.Request) {
		redirectURL := fmt.Sprintf(
			"https://www.strava.com/oauth/authorize?client_id=%s&redirect_uri=%s/auth/callback&response_type=code&scope=activity:read_all,activity:write",
			clientID, baseURL,
		)
		http.Redirect(w, r, redirectURL, http.StatusTemporaryRedirect)
	})

	// Step 2: Strava redirects back here with an auth code
	r.Get("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "missing code", http.StatusBadRequest)
			return
		}
		tokens, err := sc.ExchangeCode(code)
		if err != nil {
			http.Error(w, "token exchange failed: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if err := ts.Save(tokens); err != nil {
			http.Error(w, "failed to save tokens: "+err.Error(), http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, "Authenticated as athlete %d. You can close this tab.", tokens.AthleteID)
	})

	// Strava sends a GET to verify the webhook endpoint during subscription setup
	r.Get("/webhook", func(w http.ResponseWriter, r *http.Request) {
		mode := r.URL.Query().Get("hub.mode")
		challenge := r.URL.Query().Get("hub.challenge")
		token := r.URL.Query().Get("hub.verify_token")

		if mode != "subscribe" || token != verifyToken {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"hub.challenge": challenge})
	})

	// Strava sends a POST here for every activity event
	r.Post("/webhook", func(w http.ResponseWriter, r *http.Request) {
		var event WebhookEvent
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		// Strava requires a 200 response within 2 seconds — acknowledge immediately
		w.WriteHeader(http.StatusOK)

		// Only act on new activity creations
		if event.ObjectType != "activity" || event.AspectType != "create" {
			return
		}

		go processActivity(sc, ts, event.ObjectID)
	})

	log.Printf("listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

func processActivity(sc *StravaClient, ts *TokenStore, activityID int64) {
	tokens, err := ts.Load()
	if err != nil {
		log.Printf("error loading tokens: %v", err)
		return
	}

	tokens, err = sc.EnsureFreshToken(tokens)
	if err != nil {
		log.Printf("error refreshing token: %v", err)
		return
	}
	if err := ts.Save(tokens); err != nil {
		log.Printf("error saving refreshed token: %v", err)
	}

	activity, err := sc.GetActivity(tokens.AccessToken, activityID)
	if err != nil {
		log.Printf("error fetching activity %d: %v", activityID, err)
		return
	}

	log.Printf("new activity: id=%d sport=%s name=%q", activity.ID, activity.SportType, activity.Name)

	if activity.SportType != "Run" {
		log.Printf("hiding activity %d from home feed (sport_type=%s)", activity.ID, activity.SportType)
		body, _ := json.Marshal(map[string]any{"hide_from_home": true})
		if err := sc.UpdateActivity(tokens.AccessToken, activity.ID, body); err != nil {
			log.Printf("error updating activity %d: %v", activity.ID, err)
			return
		}
		log.Printf("activity %d updated", activity.ID)
	}
}

// WebhookEvent is the payload Strava POSTs on every activity event.
type WebhookEvent struct {
	ObjectType string `json:"object_type"`
	ObjectID   int64  `json:"object_id"`
	AspectType string `json:"aspect_type"`
	OwnerID    int64  `json:"owner_id"`
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("required env var %q is not set", key)
	}
	return v
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// keep bytes imported (used in strava.go via this package)
var _ = bytes.NewReader
