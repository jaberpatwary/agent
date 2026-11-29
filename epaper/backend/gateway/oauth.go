package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bangla-news-aggregator/epaper/backend/domain"
)

// OAuthApp is a sign-in through Google or Facebook (their OAuth app, by
// GOOGLE_CLIENT_ID/SECRET, FACEBOOK_APP_ID/SECRET; the address they send
// the reader back to is /epaper/auth/google/callback on this site).
type OAuthApp struct {
	Name, Label, ID, Secret    string
	AuthURL, TokenURL, UserURL string
	Scope                      string
	Client                     *http.Client
}

// Google is the Google sign-in, with its app's id and secret.
func Google(id, secret string) OAuthApp {
	return OAuthApp{Name: "google", Label: "Google", ID: id, Secret: secret,
		AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token",
		UserURL: "https://openidconnect.googleapis.com/v1/userinfo", Scope: "openid email profile"}
}

// Facebook is the Facebook sign-in, with its app's id and secret.
func Facebook(id, secret string) OAuthApp {
	return OAuthApp{Name: "facebook", Label: "Facebook", ID: id, Secret: secret,
		AuthURL: "https://www.facebook.com/v19.0/dialog/oauth", TokenURL: "https://graph.facebook.com/v19.0/oauth/access_token",
		UserURL: "https://graph.facebook.com/me?fields=id,name,email", Scope: "email"}
}

// Ready tells the app's id and secret are set.
func (o OAuthApp) Ready() bool { return o.ID != "" && o.Secret != "" }

// CallbackURL is where the reader is sent back to on this site (base: the
// site's address as the browser reached it).
func (o OAuthApp) CallbackURL(base string) string {
	return base + "/epaper/auth/" + o.Name + "/callback"
}

// StartURL is where the reader is sent to sign in there.
func (o OAuthApp) StartURL(redirect, state string) string {
	q := url.Values{"client_id": {o.ID}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {o.Scope}, "state": {state}}
	if o.Name == "google" {
		q.Set("prompt", "select_account")
	}
	return o.AuthURL + "?" + q.Encode()
}

// Who is the account there of an answer's code: its id, email and name.
func (o OAuthApp) Who(code, redirect string) (id, email, name string, err error) {
	cl := o.Client
	if cl == nil {
		cl = &http.Client{Timeout: 20 * time.Second}
	}
	form := url.Values{"code": {code}, "client_id": {o.ID}, "client_secret": {o.Secret}, "redirect_uri": {redirect},
		"grant_type": {"authorization_code"}}
	var res *http.Response
	if o.Name == "facebook" { // Facebook's token is asked for by GET
		form.Del("grant_type")
		res, err = cl.Get(o.TokenURL + "?" + form.Encode())
	} else {
		res, err = cl.PostForm(o.TokenURL, form)
	}
	if err != nil {
		return "", "", "", err
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	err = decodeJSON(res, &tok)
	if err != nil || tok.AccessToken == "" {
		return "", "", "", fmt.Errorf("%s token: %v", o.Name, err)
	}
	userURL := o.UserURL
	if o.Name == "facebook" {
		userURL += "&access_token=" + url.QueryEscape(tok.AccessToken)
	}
	req, _ := http.NewRequest(http.MethodGet, userURL, nil)
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	if res, err = cl.Do(req); err != nil {
		return "", "", "", err
	}
	var u struct {
		Sub      string `json:"sub"` // Google
		ID       string `json:"id"`  // Facebook
		Email    string `json:"email"`
		Verified *bool  `json:"email_verified"`
		Name     string `json:"name"`
	}
	if err = decodeJSON(res, &u); err != nil {
		return "", "", "", fmt.Errorf("%s account: %v", o.Name, err)
	}
	id = u.Sub
	if id == "" {
		id = u.ID
	}
	if u.Verified != nil && !*u.Verified {
		u.Email = "" // an email Google has not checked is not taken
	}
	if id == "" {
		return "", "", "", fmt.Errorf("%s gave no account", o.Name)
	}
	return id, domain.NormEmail(u.Email), strings.TrimSpace(u.Name), nil
}

func decodeJSON(res *http.Response, v any) error {
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", res.Status)
	}
	return json.Unmarshal(body, v)
}
