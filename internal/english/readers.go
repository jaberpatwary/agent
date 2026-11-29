package english

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// The e-paper's readers: the sign-in panel The Daily Star's e-paper opens
// with (its user portal, profile.thedailystar.net): an account by email and
// password (or Google, Facebook), the subscription plans, a forgotten
// password set again by a link sent by email. With EPAPER_PAYWALL=true the
// e-paper is shown only to a reader with a subscription.

// Reader is a reader's account.
type Reader struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Email     string    `gorm:"size:200;uniqueIndex"`
	Name      string    `gorm:"size:200"`
	Phone     string    `gorm:"size:40"`
	Password  string    `gorm:"size:100"` // bcrypt; "" for an account made through Google or Facebook
	Google    string    `gorm:"size:100;index"`
	Facebook  string    `gorm:"size:100;index"`
	CreatedAt time.Time
}

func (Reader) TableName() string { return "en_readers" }

// ReaderSession is a reader signed in on one browser; the browser keeps the
// token, this its hash.
type ReaderSession struct {
	Hash      string    `gorm:"size:64;primaryKey"`
	ReaderID  uuid.UUID `gorm:"type:uuid;index"`
	Expires   time.Time `gorm:"index"`
	CreatedAt time.Time
}

func (ReaderSession) TableName() string { return "en_reader_sessions" }

// Subscription is a plan a reader took, the days it runs.
type Subscription struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	ReaderID  uuid.UUID `gorm:"type:uuid;index"`
	Plan      int
	Amount    int // taka
	Starts    time.Time
	Ends      time.Time `gorm:"index"`
	PaidVia   string    `gorm:"size:40"` // "test": taken on this copy without a payment
	CreatedAt time.Time
}

func (Subscription) TableName() string { return "en_subscriptions" }

// ResetToken is a link to set a forgotten password again (its hash).
type ResetToken struct {
	Hash      string    `gorm:"size:64;primaryKey"`
	ReaderID  uuid.UUID `gorm:"type:uuid;index"`
	Expires   time.Time
	Used      bool
	CreatedAt time.Time
}

func (ResetToken) TableName() string { return "en_reset_tokens" }

// readerPlan is a subscription plan; its number is the Star's
// (profile.thedailystar.net/subscribe?plan=5).
type readerPlan struct {
	ID   int
	Name string
	Taka int
	Days int
}

var readerPlans = []readerPlan{
	{1, "1 Month Access", 150, 30},
	{5, "3 Months Access", 350, 90},
	{9, "6 Months Access", 600, 180},
	{13, "1 Year Access", 800, 365},
}

func planByID(id int) (readerPlan, bool) {
	for _, p := range readerPlans {
		if p.ID == id {
			return p, true
		}
	}
	return readerPlan{}, false
}

const (
	sessionCookie = "ep_session"
	csrfCookie    = "ep_csrf"
	oauthCookie   = "ep_oauth"
	rememberFor   = 30 * 24 * time.Hour // "Remember Me"
	sessionFor    = 24 * time.Hour      // else, while the browser is open, a day at most
	resetFor      = time.Hour
)

// accounts holds the readers' side of the e-paper.
type accounts struct {
	db       *gorm.DB
	paywall  bool   // the e-paper only for readers with a subscription
	payment  string // "test": a plan is taken without a payment (this copy has no payment gateway)
	google   oauthApp
	facebook oauthApp
	mail     mailer
	tries    *limiter
	dummy    []byte // a password hash compared against when there is no account, so both take as long
}

func newAccounts(db *gorm.DB) *accounts {
	a := &accounts{
		db:      db,
		paywall: strings.EqualFold(os.Getenv("EPAPER_PAYWALL"), "true"),
		payment: strings.ToLower(strings.TrimSpace(os.Getenv("EPAPER_PAYMENT"))),
		google: oauthApp{name: "google", label: "Google", id: os.Getenv("GOOGLE_CLIENT_ID"), secret: os.Getenv("GOOGLE_CLIENT_SECRET"),
			authURL: "https://accounts.google.com/o/oauth2/v2/auth", tokenURL: "https://oauth2.googleapis.com/token",
			userURL: "https://openidconnect.googleapis.com/v1/userinfo", scope: "openid email profile"},
		facebook: oauthApp{name: "facebook", label: "Facebook", id: os.Getenv("FACEBOOK_APP_ID"), secret: os.Getenv("FACEBOOK_APP_SECRET"),
			authURL: "https://www.facebook.com/v19.0/dialog/oauth", tokenURL: "https://graph.facebook.com/v19.0/oauth/access_token",
			userURL: "https://graph.facebook.com/me?fields=id,name,email", scope: "email"},
		mail: mailer{host: os.Getenv("SMTP_HOST"), port: os.Getenv("SMTP_PORT"), user: os.Getenv("SMTP_USER"),
			pass: os.Getenv("SMTP_PASS"), from: os.Getenv("SMTP_FROM")},
		tries: newLimiter(),
	}
	a.dummy, _ = bcrypt.GenerateFromPassword([]byte("no account has this password"), bcrypt.DefaultCost)
	return a
}

// --- the browser's tokens -------------------------------------------------------

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func secureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

func setCookie(c *gin.Context, name, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: secureRequest(c), SameSite: http.SameSiteLaxMode})
}

// csrf is the browser's form token (sent back with every form): set when
// the browser has none.
func (a *accounts) csrf(c *gin.Context) string {
	if t, ok := c.Get(csrfCookie); ok {
		return t.(string)
	}
	t, err := c.Cookie(csrfCookie)
	if err != nil || len(t) != 64 {
		t = randomToken()
		setCookie(c, csrfCookie, t, 0)
	}
	c.Set(csrfCookie, t)
	return t
}

// csrfOK tells a form came from this site's own page.
func (a *accounts) csrfOK(c *gin.Context) bool {
	t, err := c.Cookie(csrfCookie)
	return err == nil && len(t) == 64 && subtle.ConstantTimeCompare([]byte(t), []byte(c.PostForm("_token"))) == 1
}

// --- signing in -----------------------------------------------------------------

func (a *accounts) signIn(c *gin.Context, r Reader, remember bool) {
	tok := randomToken()
	life, maxAge := sessionFor, 0
	if remember {
		life, maxAge = rememberFor, int(rememberFor.Seconds())
	}
	a.db.Where("expires < ?", time.Now()).Delete(&ReaderSession{})
	a.db.Create(&ReaderSession{Hash: hashToken(tok), ReaderID: r.ID, Expires: time.Now().Add(life)})
	setCookie(c, sessionCookie, tok, maxAge)
	c.Set("reader", &r)
}

func (a *accounts) signOut(c *gin.Context) {
	if tok, err := c.Cookie(sessionCookie); err == nil && tok != "" {
		a.db.Where("hash = ?", hashToken(tok)).Delete(&ReaderSession{})
	}
	setCookie(c, sessionCookie, "", -1)
	c.Set("reader", (*Reader)(nil))
}

// reader is the reader signed in on this browser, if any.
func (a *accounts) reader(c *gin.Context) *Reader {
	if v, ok := c.Get("reader"); ok {
		return v.(*Reader)
	}
	var out *Reader
	if tok, err := c.Cookie(sessionCookie); err == nil && len(tok) == 64 {
		var ss ReaderSession
		if a.db.Where("hash = ? AND expires > ?", hashToken(tok), time.Now()).First(&ss).Error == nil {
			var r Reader
			if a.db.Where("id = ?", ss.ReaderID).First(&r).Error == nil {
				out = &r
			}
		}
	}
	c.Set("reader", out)
	return out
}

// active is the subscription a reader reads the e-paper by now, if any.
func (a *accounts) active(r *Reader) *Subscription {
	if r == nil {
		return nil
	}
	now := time.Now()
	var s Subscription
	if a.db.Where("reader_id = ? AND starts <= ? AND ends > ?", r.ID, now, now).Order("ends desc").First(&s).Error != nil {
		return nil
	}
	return &s
}

// paidUntil is when a reader's last subscription ends (zero: none runs).
func (a *accounts) paidUntil(r *Reader) time.Time {
	var s Subscription
	if r == nil || a.db.Where("reader_id = ? AND ends > ?", r.ID, time.Now()).Order("ends desc").First(&s).Error != nil {
		return time.Time{}
	}
	return s.Ends
}

// allowed tells the e-paper may be shown: always without the paywall, else
// to a reader with a subscription. Any other is sent to the sign-in panel
// (a page), or told to sign in (the e-paper's data).
func (s *site) allowed(c *gin.Context, page bool) bool {
	a := s.acc
	if a == nil || !a.paywall || a.active(a.reader(c)) != nil {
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

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func validEmail(e string) bool {
	if len(e) < 6 || len(e) > 200 || strings.ContainsAny(e, " <>,;\"") {
		return false
	}
	at, err := mail.ParseAddress(e)
	return err == nil && at.Address == e && strings.Contains(e[strings.LastIndex(e, "@"):], ".")
}

var phoneRe = regexp.MustCompile(`^\+?[0-9][0-9 -]{5,18}[0-9]$`)

// passwordProblem says what is wrong with a new password ("" if nothing).
func passwordProblem(p, again string) string {
	switch {
	case utf8.RuneCountInString(p) < 8:
		return "short"
	case len(p) > 72:
		return "long"
	case p != again:
		return "mismatch"
	}
	return ""
}

// --- too many tries -------------------------------------------------------------

// limiter counts failed tries (sign-ins, reset requests) by key, so a
// password cannot be guessed by trying many.
type limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newLimiter() *limiter { return &limiter{hits: map[string][]time.Time{}} }

func (l *limiter) recent(key string, per time.Duration) []time.Time {
	cut := time.Now().Add(-per)
	var keep []time.Time
	for _, t := range l.hits[key] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(l.hits, key)
	} else {
		l.hits[key] = keep
	}
	return keep
}

// allow tells a key has had fewer than n tries in the last per.
func (l *limiter) allow(key string, n int, per time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(key, per)) < n
}

func (l *limiter) hit(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hits[key] = append(l.hits[key], time.Now())
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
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

// --- the pages ------------------------------------------------------------------

func (s *site) accountPage(c *gin.Context, code int, name string, data map[string]any) {
	a := s.acc
	r := a.reader(c)
	data["Token"] = a.csrf(c)
	data["Today"] = time.Now().In(dhaka)
	data["Reader"] = r
	data["Sub"] = a.active(r)
	if r != nil {
		if u := a.paidUntil(r); !u.IsZero() {
			data["Until"] = u.In(dhaka)
		}
	}
	data["Plans"] = readerPlans
	data["Paywall"] = a.paywall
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
	a := s.acc
	next := safeNext(c.Query("next"))
	if r := a.reader(c); r != nil && next != "" && a.active(r) != nil {
		c.Redirect(http.StatusFound, next)
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_login.html", map[string]any{"Next": next})
}

func (s *site) signInPost(c *gin.Context) {
	a := s.acc
	email, next := normEmail(c.PostForm("email")), safeNext(c.PostForm("next"))
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_login.html", map[string]any{"Next": next, "Email": email, "Err": accountErrors[e]})
	}
	if !a.csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	ip := "ip:" + c.ClientIP()
	if !a.tries.allow(ip, 30, 15*time.Minute) || !a.tries.allow("em:"+email, 8, 15*time.Minute) {
		again(http.StatusTooManyRequests, "too-many")
		return
	}
	var r Reader
	found := email != "" && a.db.Where("email = ?", email).First(&r).Error == nil && r.Password != ""
	hash := a.dummy
	if found {
		hash = []byte(r.Password)
	}
	if err := bcrypt.CompareHashAndPassword(hash, []byte(c.PostForm("password"))); err != nil || !found {
		a.tries.hit(ip)
		a.tries.hit("em:" + email)
		again(http.StatusUnauthorized, "bad-login")
		return
	}
	a.tries.reset("em:" + email)
	a.signIn(c, r, c.PostForm("remember") != "")
	s.afterSignIn(c, &r, next, "signed-in")
}

// afterSignIn goes on where the reader was going; to the e-paper with a
// subscription; else to the plans.
func (s *site) afterSignIn(c *gin.Context, r *Reader, next, msg string) {
	switch {
	case next != "" && (strings.HasPrefix(next, "/epaper/subscribe") || s.acc.active(r) != nil || !s.acc.paywall):
		c.Redirect(http.StatusFound, next)
	case s.acc.active(r) != nil || !s.acc.paywall:
		c.Redirect(http.StatusFound, "/epaper")
	default:
		c.Redirect(http.StatusFound, "/epaper/login?m="+msg)
	}
}

func (s *site) signOutPost(c *gin.Context) {
	if s.acc.csrfOK(c) {
		s.acc.signOut(c)
	}
	c.Redirect(http.StatusFound, "/epaper/login?m=signed-out")
}

// signUpPage is "Create account" (and "Sign up", and a plan chosen before
// signing in): the account, then the plan.
func (s *site) signUpPage(c *gin.Context) {
	plan := c.Query("plan")
	if r := s.acc.reader(c); r != nil {
		if _, ok := planByID(atoi(plan)); ok {
			c.Redirect(http.StatusFound, "/epaper/subscribe?plan="+plan)
		} else {
			c.Redirect(http.StatusFound, "/epaper/login")
		}
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_register.html", map[string]any{"Plan": planOf(plan), "Form": map[string]string{}})
}

func (s *site) signUpPost(c *gin.Context) {
	a := s.acc
	f := map[string]string{"Name": strings.TrimSpace(c.PostForm("name")), "Email": normEmail(c.PostForm("email")),
		"Phone": strings.TrimSpace(c.PostForm("phone"))}
	plan := planOf(c.PostForm("plan"))
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_register.html", map[string]any{"Form": f, "Plan": plan, "Err": accountErrors[e]})
	}
	if !a.csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	if !a.tries.allow("signup:"+c.ClientIP(), 20, time.Hour) {
		again(http.StatusTooManyRequests, "too-many")
		return
	}
	switch {
	case f["Name"] == "" || utf8.RuneCountInString(f["Name"]) > 120:
		again(http.StatusBadRequest, "name")
		return
	case !validEmail(f["Email"]):
		again(http.StatusBadRequest, "email")
		return
	case f["Phone"] != "" && !phoneRe.MatchString(f["Phone"]):
		again(http.StatusBadRequest, "phone")
		return
	}
	if p := passwordProblem(c.PostForm("password"), c.PostForm("password2")); p != "" {
		again(http.StatusBadRequest, p)
		return
	}
	var n int64
	a.db.Model(&Reader{}).Where("email = ?", f["Email"]).Count(&n)
	if n > 0 {
		again(http.StatusConflict, "exists")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.PostForm("password")), 12)
	if err != nil {
		again(http.StatusInternalServerError, "oauth")
		return
	}
	r := Reader{ID: uuid.New(), Email: f["Email"], Name: f["Name"], Phone: f["Phone"], Password: string(hash)}
	if err := a.db.Create(&r).Error; err != nil {
		again(http.StatusConflict, "exists")
		return
	}
	a.tries.hit("signup:" + c.ClientIP())
	a.signIn(c, r, c.PostForm("remember") != "")
	if plan != nil {
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/subscribe?plan=%d", plan.ID))
		return
	}
	c.Redirect(http.StatusFound, "/epaper/login?m=welcome")
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' || n > 1e6 {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func planOf(s string) *readerPlan {
	if p, ok := planByID(atoi(s)); ok {
		return &p
	}
	return nil
}

// --- a forgotten password -------------------------------------------------------

func (s *site) forgotPage(c *gin.Context) {
	s.accountPage(c, http.StatusOK, "en_ep_forgot.html", map[string]any{})
}

func (s *site) forgotPost(c *gin.Context) {
	a := s.acc
	email := normEmail(c.PostForm("email"))
	again := func(code int, e string) {
		s.accountPage(c, code, "en_ep_forgot.html", map[string]any{"Email": email, "Err": accountErrors[e]})
	}
	if !a.csrfOK(c) {
		again(http.StatusForbidden, "expired")
		return
	}
	if !validEmail(email) {
		again(http.StatusBadRequest, "email")
		return
	}
	ip := "reset:" + c.ClientIP()
	if !a.tries.allow(ip, 5, time.Hour) || !a.tries.allow("reset:"+email, 3, time.Hour) {
		again(http.StatusTooManyRequests, "too-many")
		return
	}
	a.tries.hit(ip)
	a.tries.hit("reset:" + email)
	var r Reader
	if a.db.Where("email = ?", email).First(&r).Error == nil {
		tok := randomToken()
		a.db.Where("expires < ?", time.Now()).Delete(&ResetToken{})
		a.db.Create(&ResetToken{Hash: hashToken(tok), ReaderID: r.ID, Expires: time.Now().Add(resetFor)})
		link := baseURL(c) + "/epaper/reset?token=" + tok
		body := "Hello " + r.Name + ",\r\n\r\nTo set a new password for your Daily Star ePaper account, open this link within an hour:\r\n\r\n" +
			link + "\r\n\r\nIf you did not ask for it, you need do nothing: your password stays as it is.\r\n\r\nThe Daily Star"
		if err := a.mail.send(r.Email, "Set a new password for The Daily Star ePaper", body); err != nil {
			log.Printf("[epaper] the email to set a new password could not be sent (%v); the link: %s", err, link)
		}
	}
	c.Redirect(http.StatusFound, "/epaper/login?m=reset-sent")
}

// resetToken is the reset link's token, if it may still be used.
func (a *accounts) resetToken(tok string) (*ResetToken, bool) {
	if len(tok) != 64 {
		return nil, false
	}
	var t ResetToken
	if a.db.Where("hash = ? AND used = ? AND expires > ?", hashToken(tok), false, time.Now()).First(&t).Error != nil {
		return nil, false
	}
	return &t, true
}

func (s *site) resetPage(c *gin.Context) {
	tok := c.Query("token")
	if _, ok := s.acc.resetToken(tok); !ok {
		s.accountPage(c, http.StatusGone, "en_ep_forgot.html", map[string]any{"Err": accountErrors["bad-link"]})
		return
	}
	s.accountPage(c, http.StatusOK, "en_ep_reset.html", map[string]any{"Reset": tok})
}

func (s *site) resetPost(c *gin.Context) {
	a := s.acc
	tok := c.PostForm("token")
	if !a.csrfOK(c) {
		s.accountPage(c, http.StatusForbidden, "en_ep_reset.html", map[string]any{"Reset": tok, "Err": accountErrors["expired"]})
		return
	}
	t, ok := a.resetToken(tok)
	if !ok {
		s.accountPage(c, http.StatusGone, "en_ep_forgot.html", map[string]any{"Err": accountErrors["bad-link"]})
		return
	}
	if p := passwordProblem(c.PostForm("password"), c.PostForm("password2")); p != "" {
		s.accountPage(c, http.StatusBadRequest, "en_ep_reset.html", map[string]any{"Reset": tok, "Err": accountErrors[p]})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.PostForm("password")), 12)
	var r Reader
	if err != nil || a.db.Where("id = ?", t.ReaderID).First(&r).Error != nil {
		s.accountPage(c, http.StatusGone, "en_ep_forgot.html", map[string]any{"Err": accountErrors["bad-link"]})
		return
	}
	a.db.Model(&r).Update("password", string(hash))
	a.db.Model(&ResetToken{}).Where("hash = ?", t.Hash).Update("used", true)
	a.db.Where("reader_id = ?", r.ID).Delete(&ReaderSession{}) // signed out everywhere else
	a.signIn(c, r, false)
	s.afterSignIn(c, &r, "", "password-changed")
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

// mailer sends email through an SMTP server (SMTP_HOST, SMTP_PORT,
// SMTP_USER, SMTP_PASS, SMTP_FROM).
type mailer struct{ host, port, user, pass, from string }

var errNoMail = errors.New("no SMTP server is set up (SMTP_HOST, SMTP_FROM)")

func (m mailer) send(to, subject, body string) error {
	if m.host == "" || m.from == "" {
		return errNoMail
	}
	port := m.port
	if port == "" {
		port = "587"
	}
	var auth smtp.Auth
	if m.user != "" {
		auth = smtp.PlainAuth("", m.user, m.pass, m.host)
	}
	msg := "From: The Daily Star ePaper <" + m.from + ">\r\nTo: " + to + "\r\nSubject: " + subject +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + body + "\r\n"
	return smtp.SendMail(m.host+":"+port, auth, m.from, []string{to}, []byte(msg))
}

// --- a subscription -------------------------------------------------------------

// subscribePage is a plan's page: what it costs, the days it runs from when
// the reader's present subscription ends, and the payment.
func (s *site) subscribePage(c *gin.Context) {
	a := s.acc
	plan := planOf(c.Query("plan"))
	if plan == nil {
		c.Redirect(http.StatusFound, "/epaper/login?e=plan")
		return
	}
	r := a.reader(c)
	if r == nil {
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/register?plan=%d", plan.ID))
		return
	}
	data := map[string]any{"Plan": plan, "Payment": a.payment}
	from := time.Now()
	if u := a.paidUntil(r); u.After(from) {
		from = u
	}
	data["From"], data["To"] = from.In(dhaka), from.AddDate(0, 0, plan.Days).In(dhaka)
	if a.payment != "test" {
		data["Err"] = accountErrors["payment-off"]
	}
	s.accountPage(c, http.StatusOK, "en_ep_subscribe.html", data)
}

func (s *site) subscribePost(c *gin.Context) {
	a := s.acc
	plan := planOf(c.PostForm("plan"))
	r := a.reader(c)
	switch {
	case r == nil:
		c.Redirect(http.StatusFound, "/epaper/login")
		return
	case plan == nil:
		c.Redirect(http.StatusFound, "/epaper/login?e=plan")
		return
	case !a.csrfOK(c):
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/subscribe?plan=%d&e=expired", plan.ID))
		return
	case a.payment != "test":
		c.Redirect(http.StatusFound, fmt.Sprintf("/epaper/subscribe?plan=%d", plan.ID))
		return
	}
	from := time.Now()
	if u := a.paidUntil(r); u.After(from) {
		from = u // a new plan runs on from the end of the present one
	}
	a.db.Create(&Subscription{ID: uuid.New(), ReaderID: r.ID, Plan: plan.ID, Amount: plan.Taka, Starts: from,
		Ends: from.AddDate(0, 0, plan.Days), PaidVia: "test"})
	c.Redirect(http.StatusFound, "/epaper")
}

// --- Google and Facebook --------------------------------------------------------

// oauthApp is a sign-in through Google or Facebook (their OAuth app, by
// GOOGLE_CLIENT_ID/SECRET, FACEBOOK_APP_ID/SECRET; the address they send
// the reader back to is /epaper/auth/google/callback on this site).
type oauthApp struct {
	name, label, id, secret    string
	authURL, tokenURL, userURL string
	scope                      string
	client                     *http.Client
}

func (o oauthApp) ready() bool { return o.id != "" && o.secret != "" }

func (o oauthApp) redirect(c *gin.Context) string {
	return baseURL(c) + "/epaper/auth/" + o.name + "/callback"
}

// startURL is where the reader is sent to sign in there.
func (o oauthApp) startURL(redirect, state string) string {
	q := url.Values{"client_id": {o.id}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {o.scope}, "state": {state}}
	if o.name == "google" {
		q.Set("prompt", "select_account")
	}
	return o.authURL + "?" + q.Encode()
}

// who is the account there of an answer's code: its id, email and name.
func (o oauthApp) who(code, redirect string) (id, email, name string, err error) {
	cl := o.client
	if cl == nil {
		cl = &http.Client{Timeout: 20 * time.Second}
	}
	form := url.Values{"code": {code}, "client_id": {o.id}, "client_secret": {o.secret}, "redirect_uri": {redirect},
		"grant_type": {"authorization_code"}}
	var res *http.Response
	if o.name == "facebook" { // Facebook's token is asked for by GET
		form.Del("grant_type")
		res, err = cl.Get(o.tokenURL + "?" + form.Encode())
	} else {
		res, err = cl.PostForm(o.tokenURL, form)
	}
	if err != nil {
		return "", "", "", err
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	err = decodeJSON(res, &tok)
	if err != nil || tok.AccessToken == "" {
		return "", "", "", fmt.Errorf("%s token: %v", o.name, err)
	}
	userURL := o.userURL
	if o.name == "facebook" {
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
		return "", "", "", fmt.Errorf("%s account: %v", o.name, err)
	}
	id = u.Sub
	if id == "" {
		id = u.ID
	}
	if u.Verified != nil && !*u.Verified {
		u.Email = "" // an email Google has not checked is not taken
	}
	if id == "" {
		return "", "", "", fmt.Errorf("%s gave no account", o.name)
	}
	return id, normEmail(u.Email), strings.TrimSpace(u.Name), nil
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

func (s *site) oauthApp(name string) (oauthApp, bool) {
	switch name {
	case "google":
		return s.acc.google, true
	case "facebook":
		return s.acc.facebook, true
	}
	return oauthApp{}, false
}

func (s *site) oauthStart(c *gin.Context) {
	o, ok := s.oauthApp(c.Param("provider"))
	if !ok {
		s.notFound(c)
		return
	}
	if !o.ready() {
		c.Redirect(http.StatusFound, "/epaper/login?e="+o.name+"-off")
		return
	}
	state := randomToken()
	setCookie(c, oauthCookie, state+"|"+safeNext(c.Query("next")), 600)
	c.Redirect(http.StatusFound, o.startURL(o.redirect(c), state))
}

func (s *site) oauthCallback(c *gin.Context) {
	a := s.acc
	o, ok := s.oauthApp(c.Param("provider"))
	if !ok || !o.ready() {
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
	id, email, name, err := o.who(c.Query("code"), o.redirect(c))
	if err != nil {
		log.Printf("[epaper] signing in through %s: %v", o.label, err)
		c.Redirect(http.StatusFound, "/epaper/login?e=oauth")
		return
	}
	var r Reader
	col := o.name // the reader's column of that account: google, facebook
	switch {
	case a.db.Where(col+" = ?", id).First(&r).Error == nil:
	case email != "" && a.db.Where("email = ?", email).First(&r).Error == nil:
		a.db.Model(&r).Update(col, id)
	case email == "":
		c.Redirect(http.StatusFound, "/epaper/login?e=no-email")
		return
	default:
		r = Reader{ID: uuid.New(), Email: email, Name: name}
		if col == "google" {
			r.Google = id
		} else {
			r.Facebook = id
		}
		if err := a.db.Create(&r).Error; err != nil {
			c.Redirect(http.StatusFound, "/epaper/login?e=oauth")
			return
		}
	}
	a.signIn(c, r, true)
	s.afterSignIn(c, &r, safeNext(next), "signed-in")
}
