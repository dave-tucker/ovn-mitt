package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type githubApp struct {
	client                       *http.Client
	base, publicURL, slug, token string
	id                           int64
	key                          *rsa.PrivateKey
	expires                      time.Time
	comments                     bool
}

func loadApp() (*githubApp, error) {
	g := &githubApp{client: &http.Client{Timeout: 25 * time.Second}, base: "https://api.github.com", comments: os.Getenv("POST_PR_COMMENTS") == "true"}
	var err error
	if g.id, err = positiveID(os.Getenv("GITHUB_APP_ID")); err != nil {
		return nil, fmt.Errorf("GITHUB_APP_ID: %w", err)
	}
	data, err := os.ReadFile(os.Getenv("GITHUB_PRIVATE_KEY_FILE"))
	if err != nil {
		return nil, err
	}
	b, _ := pem.Decode(data)
	if b == nil {
		return nil, errors.New("invalid App private key PEM")
	}
	if g.key, err = x509.ParsePKCS1PrivateKey(b.Bytes); err != nil {
		k, e := x509.ParsePKCS8PrivateKey(b.Bytes)
		var ok bool
		g.key, ok = k.(*rsa.PrivateKey)
		if e != nil || !ok {
			return nil, errors.New("expected RSA App private key")
		}
	}
	if g.comments {
		u, err := url.Parse(os.Getenv("DASHBOARD_URL"))
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("comments require public HTTPS DASHBOARD_URL")
		}
		g.publicURL = strings.TrimRight(u.String(), "/")
		g.slug = os.Getenv("GITHUB_APP_SLUG")
		if g.slug == "" {
			return nil, errors.New("comments require GITHUB_APP_SLUG")
		}
	}
	return g, nil
}
func (g *githubApp) request(ctx context.Context, method, path, token string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+path, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		if resp.StatusCode == 401 {
			g.token = ""
		}
		return fmt.Errorf("GitHub %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
func (g *githubApp) access(ctx context.Context) (string, error) {
	now := time.Now()
	if g.token != "" && g.expires.After(now.Add(time.Minute)) {
		return g.token, nil
	}
	enc := base64.RawURLEncoding.EncodeToString
	claims, _ := json.Marshal(map[string]int64{"iat": now.Add(-time.Minute).Unix(), "exp": now.Add(8 * time.Minute).Unix(), "iss": g.id})
	jwt := enc([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc(claims)
	digest := sha256.Sum256([]byte(jwt))
	sig, err := rsa.SignPKCS1v15(rand.Reader, g.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	perms := map[string]string{"actions": "read"}
	if g.comments {
		perms["issues"] = "write"
	}
	var result struct {
		Token   string
		Expires time.Time `json:"expires_at"`
	}
	appToken := jwt + "." + enc(sig)
	var installation struct{ ID int64 }
	if err = g.request(ctx, "GET", "/repos/"+repository()+"/installation", appToken, nil, &installation); err != nil {
		return "", err
	}
	if installation.ID <= 0 {
		return "", errors.New("GitHub returned an invalid repository installation ID")
	}
	err = g.request(ctx, "POST", fmt.Sprintf("/app/installations/%d/access_tokens", installation.ID), appToken, map[string]any{"repositories": []string{"ovn-kubernetes"}, "permissions": perms}, &result)
	if err != nil {
		return "", err
	}
	if result.Token == "" {
		return "", errors.New("empty installation token")
	}
	g.token, g.expires = result.Token, result.Expires
	return g.token, nil
}
func (g *githubApp) comment(ctx context.Context, token string, t task, pr int64) error {
	path := fmt.Sprintf("/repos/%s/issues/%d/comments", repository(), pr)
	marker := fmt.Sprintf("<!-- ovn-ci-health:%d:%d -->", t.Run, t.Attempt)
	body := fmt.Sprintf("%s\nCI run %d, attempt %d completed. [View E2E lane results](%s/runs/%d/%d).", marker, t.Run, t.Attempt, g.publicURL, t.Run, t.Attempt)
	for page := 1; ; page++ {
		var items []struct {
			ID   int64
			Body string
			User struct{ Login string }
		}
		if err := g.request(ctx, "GET", fmt.Sprintf("%s?per_page=100&page=%d", path, page), token, nil, &items); err != nil {
			return err
		}
		for _, c := range items {
			if c.User.Login == g.slug+"[bot]" && strings.HasPrefix(c.Body, marker) {
				if body == c.Body {
					return nil
				}
				return g.request(ctx, "PATCH", fmt.Sprintf("/repos/%s/issues/comments/%d", repository(), c.ID), token, map[string]string{"body": body}, nil)
			}
		}
		if len(items) < 100 {
			break
		}
	}
	return g.request(ctx, "POST", path, token, map[string]string{"body": body}, nil)
}
