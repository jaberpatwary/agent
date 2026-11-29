package handler

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	endomain "bangla-news-aggregator/english/backend/domain"
	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/usecase"
)

// The e-paper's readers' panel, as The Daily Star's e-paper opens (its user
// portal, profile.thedailystar.net): an account by email and password (or
// Google, Facebook), the subscription plans, a forgotten password set again
// by a link sent by email. With EPAPER_PAYWALL=true the e-paper is shown
// only to a reader with a subscription.

const (
	sessionCookie = "ep_session"
	csrfCookie    = "ep_csrf"
	oauthCookie   = "ep_oauth"
)

func secureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

func setCookie(c *gin.Context, name, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: secureRequest(c), SameSite: http.SameSiteLaxMode})
}

// csrf is the browser's form token (sent back with every form): set when
// the browser has none.
func (s *site) csrf(c *gin.Context) string {
	if t, ok := c.Get(csrfCookie); ok {
		return t.(string)
	}
	t, err := c.Cookie(csrfCookie)
	if err != nil || len(t) != 64 {
		t = usecase.RandomToken()
		setCookie(c, csrfCookie, t, 0)
	}
	c.Set(csrfCookie, t)
	return t
}

// csrfOK tells a form came from this site's own page.
func csrfOK(c *gin.Context) bool {
	t, err := c.Cookie(csrfCookie)
	return err == nil && len(t) == 64 && subtle.ConstantTimeCompare([]byte(t), []byte(c.PostForm("_token"))) == 1
}

// reader is the reader signed in on this browser, if any.
func (s *site) reader(c *gin.Context) *domain.Reader {
	if v, ok := c.Get("reader"); ok {
		return v.(*domain.Reader)
	}
	tok, _ := c.Cookie(sessionCookie)
	r := s.accounts.Reader(tok)
	c.Set("reader", r)
	return r
}

// signIn signs a reader in on this browser.
func (s *site) signIn(c *gin.Context, r domain.Reader, remember bool) {
	tok, maxAge := s.accounts.StartSession(r, remember)
	setCookie(c, sessionCookie, tok, maxAge)
	c.Set("reader", &r)
}

func (s *site) signOut(c *gin.Context) {
	tok, _ := c.Cookie(sessionCookie)
	s.accounts.EndSession(tok)
	setCookie(c, sessionCookie, "", -1)
	c.Set("reader", (*domain.Reader)(nil))
}

// allowed tells the e-paper may be shown: always without the paywall, else
// to a reader with a subscription. Any other is sent to the sign-in panel
// (a page), or told to sign in (the e-paper's data).
func (s *site) allowed(c *gin.Context, page bool) bool {
	if s.accounts.Allowed(s.reader(c)) {
		return true
	}
	if page {
		c.Redirect(http.StatusFound, "/epaper/login?next="+url.QueryEscape(c.Request.URL.RequestURI()))
	} else {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sign in to read the e-paper"})
	}
	return false
}

// safeNext is where to go after signing in: a page of the e-paper on this
// site only.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/epaper") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n") {
		return ""
	}
	return next
}

// baseURL is this site's address as the browser reached it (the link sent
// by email, the address Google and Facebook send the reader back to);
// EPAPER_BASE_URL when set.
func baseURL(c *gin.Context) string {
	if b := strings.TrimRight(os.Getenv("EPAPER_BASE_URL"), "/"); b != "" {
		return b
	}
	scheme := "http"
	if secureRequest(c) {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

// --- the panel's messages -------------------------------------------------------

var accountMessages = map[string]string{
	"signed-in":        "You are signed in. Choose a plan to read the ePaper.",
	"welcome":          "Your account is ready. Choose a plan to read the ePaper.",
	"signed-out":       "You have signed out.",
	"reset-sent":       "If an account has that email, a link to set a new password has been sent to it. The link works for one hour.",
	"password-changed": "Your password has been changed. You are signed in.",
	"password-saved":   "Your password has been changed. Any other browser signed in to your account has been signed out.",
	"profile-saved":    "Your profile has been saved.",
	"fav-removed":      "The article has been taken off your favourites.",
}

var accountErrors = map[string]string{
	"bad-login":    "The email or the password is not right.",
	"too-many":     "Too many tries. Please wait 15 minutes and try again.",
	"expired":      "The page had been open too long. Please try again.",
	"exists":       "An account with this email already exists. Sign in, or set a new password with Forgot Password.",
	"email":        "Please give a valid email address.",
	"name":         "Please give your name.",
	"phone":        "Please give a valid mobile number, or leave it empty.",
	"short":        "The password needs at least 8 characters.",
	"long":         "The password can have at most 72 characters.",
	"mismatch":     "The two passwords are not the same.",
	"bad-link":     "This link to set a new password has expired or was used already. Please ask for a new one.",
	"google-off":   "Signing in with Google is not set up on this copy yet. Please sign in with your email.",
	"facebook-off": "Signing in with Facebook is not set up on this copy yet. Please sign in with your email.",
	"oauth":        "Signing in did not work. Please try again.",
	"no-email":     "Your account there gave no email address. Please sign up with your email.",
	"plan":         "Please choose a plan.",
	"payment-off":  "Online payment is not set up on this copy yet. For a subscription, please contact helpme@thedailystar.net.",
	"bad-current":  "Your present password is not right.",
	"not-saved":    "It could not be saved. Please try again.",
}

// problem is the message key of a usecase's refusal.
func problem(err error) string {
	var p usecase.Problem
	if errors.As(err, &p) {
		return string(p)
	}
	return "not-saved"
}

// --- the pages ------------------------------------------------------------------

func (s *site) accountPage(c *gin.Context, code int, name string, data map[string]any) {
	r := s.reader(c)
	data["Token"] = s.csrf(c)
	data["Today"] = time.Now().In(endomain.Dhaka)
	data["Reader"] = r
	data["Sub"] = s.accounts.Active(r)
	if r != nil {
		if u := s.accounts.PaidUntil(r); !u.IsZero() {
			data["Until"] = u.In(endomain.Dhaka)
		}
	}
	data["Plans"] = domain.ReaderPlans
	data["Paywall"] = s.accounts.Paywall()
	if m := accountMessages[c.Query("m")]; m != "" && data["Msg"] == nil {
		data["Msg"] = m
	}
	if e := accountErrors[c.Query("e")]; e != "" && data["Err"] == nil {
		data["Err"] = e
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Frame-Options", "DENY")
	c.Status(code)
	if err := s.tpl.ExecuteTemplate(c.Writer, name, data); err != nil {
		log.Printf("[epaper] %s: %v", name, err)
	}
}

// signInPage is the panel the e-paper opens with: the notice, the plans and
// the sign-in form; for a reader signed in, their subscription.
func (s *site) signInPage(c *gin.Context) {
	next := safeNext(c.Query("next"))
	if r := s.reader(c); r != nil && next != "" && s.accounts.Active(r) != nil {
		c.Redirect(http.StatusFound, next)
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_login.html", map[string]any{"Next": next})
}

func (s *site) signInPost(c *gin.Context) {
	email, next := domain.NormEmail(c.PostForm("email")), safeNext(c.PostForm("next"))
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_login.html", map[string]any{"Next": next, "Email": email, "Err": accountErrors[e]})
	}
	if !csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	r, err := s.accounts.SignIn(c.ClientIP(), email, c.PostForm("password"))
	if err != nil {
		code := http.StatusUnauthorized
		if errors.Is(err, usecase.ErrTooMany) {
			code = http.StatusTooManyRequests
		}
		again(code, problem(err))
		return
	}
	s.signIn(c, r, c.PostForm("remember") != "")
	s.afterSignIn(c, &r, next, "signed-in")
}

// afterSignIn goes on where the reader was going; to the e-paper with a
// subscription; else to the plans.
func (s *site) afterSignIn(c *gin.Context, r *domain.Reader, next, msg string) {
	open := s.accounts.Active(r) != nil || !s.accounts.Paywall()
	switch {
	case next != "" && (strings.HasPrefix(next, "/epaper/subscribe") || open):
		c.Redirect(http.StatusFound, next)
	case open:
		c.Redirect(http.StatusFound, "/epaper")
	default:
		c.Redirect(http.StatusFound, "/epaper/login?m="+msg)
	}
}

func (s *site) signOutPost(c *gin.Context) {
	if csrfOK(c) {
		s.signOut(c)
	}
	c.Redirect(http.StatusFound, "/epaper/login?m=signed-out")
}

// signUpPage is "Create account" (and "Sign up", and a plan chosen before
// signing in): the account, then the plan.
func (s *site) signUpPage(c *gin.Context) {
	plan := c.Query("plan")
	if r := s.reader(c); r != nil {
		if _, ok := domain.PlanByID(domain.Atoi(plan)); ok {
			c.Redirect(http.StatusFound, "/epaper/subscribe?plan="+plan)
		} else {
			c.Redirect(http.StatusFound, "/epaper/login")
		}
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_register.html", map[string]any{"Plan": domain.PlanOf(plan), "Form": map[string]string{}})
}

func (s *site) signUpPost(c *gin.Context) {
	f := map[string]string{"Name": strings.TrimSpace(c.PostForm("name")), "Email": domain.NormEmail(c.PostForm("email")),
		"Phone": strings.TrimSpace(c.PostForm("phone"))}
	plan := domain.PlanOf(c.PostForm("plan"))
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_register.html", map[string]any{"Form": f, "Plan": plan, "Err": accountErrors[e]})
	}
	if !csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	r, err := s.accounts.Register(c.ClientIP(), usecase.SignUp{Name: f["Name"], Email: f["Email"], Phone: f["Phone"],
		Password: c.PostForm("password"), Again: c.PostForm("password2")})
	if err != nil {
		code := http.StatusBadRequest
		switch {
		case errors.Is(err, usecase.ErrTooMany):
			code = http.StatusTooManyRequests
		case errors.Is(err, usecase.ErrExists):
			code = http.StatusConflict
		}
		again(code, problem(err))
		return
	}
	s.signIn(c, r, c.PostForm("remember") != "")
	if plan != nil {
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/subscribe?plan=%d", plan.ID))
		return
	}
	c.Redirect(http.StatusFound, "/epaper/login?m=welcome")
}

// --- a forgotten password -------------------------------------------------------

func (s *site) forgotPage(c *gin.Context) {
	s.accountPage(c, http.StatusOK, "en_ep_forgot.html", map[string]any{})
}

func (s *site) forgotPost(c *gin.Context) {
	email := domain.NormEmail(c.PostForm("email"))
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_forgot.html", map[string]any{"Email": email, "Err": accountErrors[e]})
	}
	if !csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	if err := s.accounts.SendReset(c.ClientIP(), email, baseURL(c)); err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, usecase.ErrTooMany) {
			code = http.StatusTooManyRequests
		}
		again(code, problem(err))
		return
	}
	c.Redirect(http.StatusFound, "/epaper/login?m=reset-sent")
}

func (s *site) resetPage(c *gin.Context) {
	tok := c.Query("token")
	if !s.accounts.ResetLink(tok) {
		s.accountPage(c, http.StatusGone, "en_ep_forgot.html", map[string]any{"Err": accountErrors["bad-link"]})
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_reset.html", map[string]any{"Reset": tok})
}

func (s *site) resetPost(c *gin.Context) {
	tok := c.PostForm("token")
	if !csrfOK(c) {
		s.accountPage(c, http.StatusForbidden, "en_ep_reset.html", map[string]any{"Reset": tok, "Err": accountErrors["expired"]})
		return
	}
	r, err := s.accounts.Reset(tok, c.PostForm("password"), c.PostForm("password2"))
	if errors.Is(err, usecase.ErrBadLink) {
		s.accountPage(c, http.StatusGone, "en_ep_forgot.html", map[string]any{"Err": accountErrors["bad-link"]})
		return
	}
	if err != nil {
		s.accountPage(c, http.StatusBadRequest, "en_ep_reset.html", map[string]any{"Reset": tok, "Err": accountErrors[problem(err)]})
		return
	}
	s.signIn(c, r, false)
	s.afterSignIn(c, &r, "", "password-changed")
}

// --- a subscription -------------------------------------------------------------

// subscribePage is a plan's page: what it costs, the days it runs from when
// the reader's present subscription ends, and the payment.
func (s *site) subscribePage(c *gin.Context) {
	plan := domain.PlanOf(c.Query("plan"))
	if plan == nil {
		c.Redirect(http.StatusFound, "/epaper/login?e=plan")
		return
	}
	r := s.reader(c)
	if r == nil {
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/register?plan=%d", plan.ID))
		return
	}
	data := map[string]any{"Plan": plan, "Payment": s.accounts.Payment()}
	from, to := s.accounts.PlanDays(r, *plan)
	data["From"], data["To"] = from.In(endomain.Dhaka), to.In(endomain.Dhaka)
	if s.accounts.Payment() != "test" {
		data["Err"] = accountErrors["payment-off"]
	}
	s.accountPage(c, http.StatusOK, "en_ep_subscribe.html", data)
}

func (s *site) subscribePost(c *gin.Context) {
	plan := domain.PlanOf(c.PostForm("plan"))
	r := s.reader(c)
	switch {
	case r == nil:
		c.Redirect(http.StatusFound, "/epaper/login")
		return
	case plan == nil:
		c.Redirect(http.StatusFound, "/epaper/login?e=plan")
		return
	case !csrfOK(c):
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/subscribe?plan=%d&e=expired", plan.ID))
		return
	case s.accounts.Payment() != "test":
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/subscribe?plan=%d", plan.ID))
		return
	}
	if err := s.accounts.Subscribe(r, *plan); err != nil {
		log.Printf("[epaper] subscribe: %v", err)
	}
	c.Redirect(http.StatusFound, "/epaper")
}

// --- Google and Facebook --------------------------------------------------------

func (s *site) oauthStart(c *gin.Context) {
	o, ok := s.accounts.OAuth(c.Param("provider"))
	if !ok {
		s.notFound(c)
		return
	}
	if !o.Ready() {
		c.Redirect(http.StatusFound, "/epaper/login?e="+o.Name+"-off")
		return
	}
	state := usecase.RandomToken()
	setCookie(c, oauthCookie, state+"|"+safeNext(c.Query("next")), 600)
	c.Redirect(http.StatusFound, o.StartURL(o.CallbackURL(baseURL(c)), state))
}

func (s *site) oauthCallback(c *gin.Context) {
	o, ok := s.accounts.OAuth(c.Param("provider"))
	if !ok || !o.Ready() {
		s.notFound(c)
		return
	}
	saved, _ := c.Cookie(oauthCookie)
	setCookie(c, oauthCookie, "", -1)
	state, next, _ := strings.Cut(saved, "|")
	if len(state) != 64 || subtle.ConstantTimeCompare([]byte(state), []byte(c.Query("state"))) != 1 || c.Query("code") == "" {
		c.Redirect(http.StatusFound, "/epaper/login?e=oauth")
		return
	}
	id, email, name, err := o.Who(c.Query("code"), o.CallbackURL(baseURL(c)))
	if err != nil {
		log.Printf("[epaper] signing in through %s: %v", o.Label, err)
		c.Redirect(http.StatusFound, "/epaper/login?e=oauth")
		return
	}
	r, err := s.accounts.OAuthReader(o.Name, id, email, name)
	if err != nil {
		c.Redirect(http.StatusFound, "/epaper/login?e="+problem(err))
		return
	}
	s.signIn(c, r, true)
	s.afterSignIn(c, &r, safeNext(next), "signed-in")
}
