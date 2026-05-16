package main

import (
	"encoding/json"
	"os"
)

// TokenStore persists OAuth tokens to a local JSON file.
type TokenStore struct {
	path string
}

func (ts *TokenStore) Load() (*TokenResponse, error) {
	f, err := os.Open(ts.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var t TokenResponse
	return &t, json.NewDecoder(f).Decode(&t)
}

func (ts *TokenStore) Save(t *TokenResponse) error {
	f, err := os.Create(ts.path)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(t)
}
