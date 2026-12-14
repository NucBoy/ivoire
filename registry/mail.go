package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"time"
)

var emailClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

var accountID = regexp.MustCompile("^[0-9a-f]{32}$")

func readEmailToken() []byte {
	path := os.Getenv("IVOIRE_EMAIL_TOKEN_FILE")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return bytes.TrimSpace(key)
}

func sendCode(ctx context.Context, address, code string) error {
	account := os.Getenv("CLOUDFLARE_ACCOUNT_ID")
	key := readEmailToken()
	if len(key) == 0 || !accountID.MatchString(account) {
		return errors.New("email sending is not configured")
	}
	body, err := json.Marshal(map[string]string{
		"from":    "license@mail.froment.software",
		"to":      address,
		"subject": "Ivoire — Songbook",
		"text":    "Your Ivoire code / Votre code Ivoire : " + code + "\n\nDo not share this code. If you did not request it, ignore this message.\nNe partagez pas ce code. Si vous ne l’avez pas demandé, ignorez ce message.",
	})
	if err != nil {
		return err
	}
	url := "https://api.cloudflare.com/client/v4/accounts/" + account + "/email/sending/send"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+string(key))
	req.Header.Set("Content-Type", "application/json")
	res, err := emailClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return checkDelivery(res, address)
}

func checkDelivery(res *http.Response, address string) error {
	var response struct {
		Success bool
		Result  struct{ Delivered, Queued []string }
	}
	if res.StatusCode != http.StatusOK ||
		json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&response) != nil ||
		!response.Success ||
		!(slices.Contains(response.Result.Delivered, address) || slices.Contains(response.Result.Queued, address)) {
		return errors.New("email delivery not confirmed")
	}
	return nil
}
