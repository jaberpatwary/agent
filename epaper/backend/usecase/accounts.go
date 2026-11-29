package usecase

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"bangla-news-aggregator/epaper/backend/domain"
	"bangla-news-aggregator/epaper/backend/gateway"
	"bangla-news-aggregator/epaper/backend/repository"
)

// Problem is why a reader's request was refused; its text is the key of the
// message the panel shows (handler).
type Problem string

func (p Problem) Error() string { return string(p) }

// The problems a reader's request can meet.
const (
	ErrBadLogin   Problem = "bad-login"
	ErrTooMany    Problem = "too-many"
	ErrExists     Problem = "exists"
	ErrEmail      Problem = "email"
	ErrName       Problem = "name"
	ErrPhone      Problem = "phone"
	ErrBadLink    Problem = "bad-link"
	ErrOAuth      Problem = "oauth"
	ErrNoEmail    Problem = "no-email"
	ErrBadCurrent Problem = "bad-current"
	ErrNotSaved   Problem = "not-saved"
	ErrFull       Problem = "full"
)

const (
	rememberFor = 30 * 24 * time.Hour // "Remember Me"
	sessionFor  = 24 * time.Hour      // else, while the browser is open, a day at most
	resetFor    = time.Hour
)

// AccountsConfig is how the readers' panel is set up (the environment).
type AccountsConfig struct {
	Paywall          bool   // the e-paper only for readers with a subscription
	Payment          string // "test": a plan is taken without a payment (no payment gateway)
	Google, Facebook gateway.OAuthApp
	Mail             gateway.Mailer
}

// Accounts looks after the e-paper's readers: their accounts by email and
// password (or Google, Facebook), the browsers they are signed in on, their
// subscriptions, a forgotten password set again by a link sent by email,
// their profile and their favourite stories.
type Accounts struct {
	repo  repository.ReaderRepository
	cfg   AccountsConfig
	tries *limiter
	dummy []byte // a password hash compared against when there is no account, so both take as long
}

// NewAccounts is the readers kept in repo.
func NewAccounts(repo repository.ReaderRepository, cfg AccountsConfig) *Accounts {
	a := &Accounts{repo: repo, cfg: cfg, tries: newLimiter()}
	a.dummy, _ = bcrypt.GenerateFromPassword([]byte("no account has this password"), bcrypt.DefaultCost)
	return a
}

// Paywall tells the e-paper is only for readers with a subscription.
func (a *Accounts) Paywall() bool { return a.cfg.Paywall }

// Payment is how a plan is paid ("test": no money taken).
func (a *Accounts) Payment() string { return a.cfg.Payment }

// RandomToken is 32 random bytes, in hex: a session, a form token, a link.
func RandomToken() string {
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

// --- signing in -----------------------------------------------------------------

// StartSession signs a reader in on a browser: the token it keeps, and the
// cookie's life in seconds (0: while the browser is open).
func (a *Accounts) StartSession(r domain.Reader, remember bool) (string, int) {
	tok := RandomToken()
	life, maxAge := sessionFor, 0
	if remember {
		life, maxAge = rememberFor, int(rememberFor.Seconds())
	}
	a.repo.CreateSession(domain.ReaderSession{Hash: hashToken(tok), ReaderID: r.ID, Expires: time.Now().Add(life)})
	return tok, maxAge
}

// EndSession signs a browser out.
func (a *Accounts) EndSession(tok string) {
	if tok != "" {
		a.repo.DeleteSession(hashToken(tok))
	}
}

// Reader is the reader a browser's token signs in, if any.
func (a *Accounts) Reader(tok string) *domain.Reader {
	if len(tok) != 64 {
		return nil
	}
	ss, ok := a.repo.Session(hashToken(tok), true)
	if !ok {
		return nil
	}
	r, ok := a.repo.ByID(ss.ReaderID)
	if !ok {
		return nil
	}
	return &r
}

// Remembered tells a browser signed in with "Remember Me" (its sign-in
// runs for longer than a day).
func (a *Accounts) Remembered(tok string) bool {
	if len(tok) != 64 {
		return false
	}
	ss, ok := a.repo.Session(hashToken(tok), false)
	return ok && time.Until(ss.Expires) > sessionFor+time.Hour
}

// SignIn checks an email (or username) and password. ip: the browser's
// address, for the count of wrong tries.
func (a *Accounts) SignIn(ip, email, password string) (domain.Reader, error) {
	ip = "ip:" + ip
	if !a.tries.allow(ip, 30, 15*time.Minute) || !a.tries.allow("em:"+email, 8, 15*time.Minute) {
		return domain.Reader{}, ErrTooMany
	}
	r, found := a.repo.ByEmail(email)
	found = found && r.Password != ""
	hash := a.dummy
	if found {
		hash = []byte(r.Password)
	}
	if err := bcrypt.CompareHashAndPassword(hash, []byte(password)); err != nil || !found {
		a.tries.hit(ip)
		a.tries.hit("em:" + email)
		return domain.Reader{}, ErrBadLogin
	}
	a.tries.reset("em:" + email)
	return r, nil
}

// SignUp is a new account's details.
type SignUp struct{ Name, Email, Phone, Password, Again string }

// Register makes an account. ip: the browser's address, for the count.
func (a *Accounts) Register(ip string, f SignUp) (domain.Reader, error) {
	if !a.tries.allow("signup:"+ip, 20, time.Hour) {
		return domain.Reader{}, ErrTooMany
	}
	switch {
	case f.Name == "" || utf8.RuneCountInString(f.Name) > 120:
		return domain.Reader{}, ErrName
	case !domain.ValidEmail(f.Email):
		return domain.Reader{}, ErrEmail
	case f.Phone != "" && !domain.PhoneRe.MatchString(f.Phone):
		return domain.Reader{}, ErrPhone
	}
	if p := domain.PasswordProblem(f.Password, f.Again); p != "" {
		return domain.Reader{}, Problem(p)
	}
	if a.repo.EmailTaken(f.Email) {
		return domain.Reader{}, ErrExists
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(f.Password), 12)
	if err != nil {
		return domain.Reader{}, ErrOAuth
	}
	r := domain.Reader{ID: uuid.New(), Email: f.Email, Name: f.Name, Phone: f.Phone, Password: string(hash)}
	if err := a.repo.Create(&r); err != nil {
		return domain.Reader{}, ErrExists
	}
	a.tries.hit("signup:" + ip)
	return r, nil
}

// --- subscriptions ----------------------------------------------------------------

// Active is the subscription a reader reads the e-paper by now, if any.
func (a *Accounts) Active(r *domain.Reader) *domain.Subscription {
	if r == nil {
		return nil
	}
	s, ok := a.repo.Active(r.ID, time.Now())
	if !ok {
		return nil
	}
	return &s
}

// PaidUntil is when a reader's last subscription ends (zero: none runs).
func (a *Accounts) PaidUntil(r *domain.Reader) time.Time {
	if r == nil {
		return time.Time{}
	}
	t, _ := a.repo.LastEnd(r.ID, time.Now())
	return t
}

// Allowed tells a reader (nil: none signed in) may read the e-paper.
func (a *Accounts) Allowed(r *domain.Reader) bool {
	return !a.cfg.Paywall || a.Active(r) != nil
}

// PlanDays is when a plan taken now would run: from the end of the
// reader's present subscription.
func (a *Accounts) PlanDays(r *domain.Reader, plan domain.ReaderPlan) (time.Time, time.Time) {
	from := time.Now()
	if u := a.PaidUntil(r); u.After(from) {
		from = u
	}
	return from, from.AddDate(0, 0, plan.Days)
}

// Subscribe takes a plan for a reader (test payment: no money taken); it
// runs on from the end of the present one.
func (a *Accounts) Subscribe(r *domain.Reader, plan domain.ReaderPlan) error {
	from, to := a.PlanDays(r, plan)
	return a.repo.AddSubscription(domain.Subscription{ID: uuid.New(), ReaderID: r.ID, Plan: plan.ID, Amount: plan.Taka,
		Starts: from, Ends: to, PaidVia: "test"})
}

// Subscriptions is a reader's subscriptions, the latest first.
func (a *Accounts) Subscriptions(r *domain.Reader) []domain.Subscription {
	return a.repo.Subscriptions(r.ID, 50)
}

// --- a forgotten password ---------------------------------------------------------

// SendReset sends the link to set a new password to an account's email
// (base: the site's address), when there is such an account; with no SMTP
// server the link is written in the log.
func (a *Accounts) SendReset(ip, email, base string) error {
	if !domain.ValidEmail(email) {
		return ErrEmail
	}
	key := "reset:" + ip
	if !a.tries.allow(key, 5, time.Hour) || !a.tries.allow("reset:"+email, 3, time.Hour) {
		return ErrTooMany
	}
	a.tries.hit(key)
	a.tries.hit("reset:" + email)
	r, ok := a.repo.ByEmail(email)
	if !ok {
		return nil
	}
	tok := RandomToken()
	a.repo.CreateResetToken(domain.ResetToken{Hash: hashToken(tok), ReaderID: r.ID, Expires: time.Now().Add(resetFor)})
	link := base + "/epaper/reset?token=" + tok
	body := "Hello " + r.Name + ",\r\n\r\nTo set a new password for your Daily Star ePaper account, open this link within an hour:\r\n\r\n" +
		link + "\r\n\r\nIf you did not ask for it, you need do nothing: your password stays as it is.\r\n\r\nThe Daily Star"
	if err := a.cfg.Mail.Send(r.Email, "Set a new password for The Daily Star ePaper", body); err != nil {
		log.Printf("[epaper] the email to set a new password could not be sent (%v); the link: %s", err, link)
	}
	return nil
}

// ResetLink tells a link to set a new password may still be used.
func (a *Accounts) ResetLink(tok string) bool {
	_, ok := a.resetToken(tok)
	return ok
}

func (a *Accounts) resetToken(tok string) (domain.ResetToken, bool) {
	if len(tok) != 64 {
		return domain.ResetToken{}, false
	}
	return a.repo.ResetToken(hashToken(tok), time.Now())
}

// Reset sets a new password by a link: the link is used up, and the reader
// signed out everywhere.
func (a *Accounts) Reset(tok, password, again string) (domain.Reader, error) {
	t, ok := a.resetToken(tok)
	if !ok {
		return domain.Reader{}, ErrBadLink
	}
	if p := domain.PasswordProblem(password, again); p != "" {
		return domain.Reader{}, Problem(p)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	r, found := a.repo.ByID(t.ReaderID)
	if err != nil || !found {
		return domain.Reader{}, ErrBadLink
	}
	a.repo.SetPassword(r.ID, string(hash))
	a.repo.UseResetToken(t.Hash)
	a.repo.DeleteSessionsOf(r.ID) // signed out everywhere else
	r.Password = string(hash)
	return r, nil
}

// --- Google and Facebook ----------------------------------------------------------

// OAuth is the sign-in through "google" or "facebook".
func (a *Accounts) OAuth(provider string) (gateway.OAuthApp, bool) {
	switch provider {
	case "google":
		return a.cfg.Google, true
	case "facebook":
		return a.cfg.Facebook, true
	}
	return gateway.OAuthApp{}, false
}

// OAuthReader is the reader of an account there: the one it signed in
// before, else the one with its email (now tied to it), else a new one.
func (a *Accounts) OAuthReader(provider, id, email, name string) (domain.Reader, error) {
	if r, ok := a.repo.ByProvider(provider, id); ok {
		return r, nil
	}
	if r, ok := a.repo.ByEmail(email); ok {
		a.repo.SetProvider(r.ID, provider, id)
		return r, nil
	}
	if email == "" {
		return domain.Reader{}, ErrNoEmail
	}
	r := domain.Reader{ID: uuid.New(), Email: email, Name: name}
	if provider == "google" {
		r.Google = id
	} else {
		r.Facebook = id
	}
	if err := a.repo.Create(&r); err != nil {
		return domain.Reader{}, ErrOAuth
	}
	return r, nil
}

// --- the reader's own pages ---------------------------------------------------------

// SetProfile changes a reader's name and mobile number.
func (a *Accounts) SetProfile(r *domain.Reader, name, phone string) error {
	switch {
	case name == "" || utf8.RuneCountInString(name) > 120:
		return ErrName
	case phone != "" && !domain.PhoneRe.MatchString(phone):
		return ErrPhone
	}
	if err := a.repo.SetProfile(r.ID, name, phone); err != nil {
		return ErrNotSaved
	}
	return nil
}

// ChangePassword sets a reader's new password, after their present one (an
// account made through Google or Facebook has none yet): every browser
// signed in to the account is signed out.
func (a *Accounts) ChangePassword(r *domain.Reader, current, password, again string) error {
	key := "pw:" + r.ID.String()
	if !a.tries.allow(key, 8, 15*time.Minute) {
		return ErrTooMany
	}
	if r.Password != "" && bcrypt.CompareHashAndPassword([]byte(r.Password), []byte(current)) != nil {
		a.tries.hit(key)
		return ErrBadCurrent
	}
	if p := domain.PasswordProblem(password, again); p != "" {
		return Problem(p)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return ErrNotSaved
	}
	if err := a.repo.SetPassword(r.ID, string(hash)); err != nil {
		return ErrNotSaved
	}
	a.tries.reset(key)
	a.repo.DeleteSessionsOf(r.ID)
	r.Password = string(hash)
	return nil
}

// FavouriteIDs is those of a reader's favourites among some stories (nil
// reader: none).
func (a *Accounts) FavouriteIDs(r *domain.Reader, ids []string) []string {
	if r == nil {
		return []string{}
	}
	return a.repo.FavouriteIDs(r.ID, ids)
}

// SaveFavourite keeps a story as a reader's favourite; a reader keeps
// domain.MaxFavourites at most.
func (a *Accounts) SaveFavourite(r *domain.Reader, f domain.Favourite) error {
	if a.repo.CountFavourites(r.ID, f.StoryID) >= domain.MaxFavourites {
		return ErrFull
	}
	f.ReaderID = r.ID
	f.PageName = domain.CutRunes(f.PageName, 120)
	f.Title = domain.CutRunes(f.Title, 400)
	if len(f.Image) > 1000 {
		f.Image = ""
	}
	if err := a.repo.SaveFavourite(f); err != nil {
		return ErrNotSaved
	}
	return nil
}

// RemoveFavourite takes a story off a reader's favourites.
func (a *Accounts) RemoveFavourite(r *domain.Reader, storyID string) {
	a.repo.DeleteFavourite(r.ID, storyID)
}

// Favourites is a reader's favourites, the last saved first.
func (a *Accounts) Favourites(r *domain.Reader) []domain.Favourite {
	return a.repo.Favourites(r.ID, domain.MaxFavourites)
}

// CountFavourites is how many favourites a reader keeps.
func (a *Accounts) CountFavourites(r *domain.Reader) int64 { return a.repo.CountFavourites(r.ID, "") }

// --- too many tries ---------------------------------------------------------------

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
