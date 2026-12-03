package lti

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Media types of the services.
const (
	mtLineItem      = "application/vnd.ims.lis.v2.lineitem+json"
	mtLineItems     = "application/vnd.ims.lis.v2.lineitemcontainer+json"
	mtScore         = "application/vnd.ims.lis.v1.score+json"
	mtMemberships   = "application/vnd.ims.lti-nrps.v2.membershipcontainer+json"
	maxServiceBytes = 1 << 20
	maxNRPSPages    = 20
)

// Score progress values (AGS).
const (
	ActivityInitialized = "Initialized"
	ActivityStarted     = "Started"
	ActivitySubmitted   = "Submitted"
	ActivityCompleted   = "Completed"
	GradingFullyGraded  = "FullyGraded"
	GradingPending      = "Pending"
	GradingPendingMan   = "PendingManual"
	GradingNotReady     = "NotReady"
)

// ServiceError is an HTTP error from a platform service. Retry tells
// whether a later attempt may succeed.
type ServiceError struct {
	Op     string
	Status int
	Body   string
}

func (e *ServiceError) Error() string {
	return fmt.Sprintf("lti: %s: HTTP %d %s", e.Op, e.Status, e.Body)
}

// Retry reports whether the error is transient.
func (e *ServiceError) Retry() bool {
	return e.Status == http.StatusTooManyRequests || e.Status >= 500 || e.Status == http.StatusUnauthorized
}

// Retryable reports whether err from a service call may succeed later
// (network errors, 5xx, 429 and an expired token).
func Retryable(err error) bool {
	var se *ServiceError
	if errors.As(err, &se) {
		return se.Retry()
	}
	return err != nil
}

// ServicePlatform is what the service client needs of a registration.
type ServicePlatform struct {
	ID       string // cache key
	ClientID string
	TokenURL string
	// Audience of the client assertion: the token URL unless the
	// platform names a different authorization server.
	Audience string
}

// Services calls AGS and NRPS on behalf of the tool. Access tokens are
// cached per platform and scope set until shortly before they expire.
type Services struct {
	HTTP *http.Client
	Key  func(ctx context.Context) (*ToolKey, error)
	Now  func() time.Time

	mu     sync.Mutex
	tokens map[string]cachedToken
}

type cachedToken struct {
	token string
	exp   time.Time
}

func (s *Services) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Forget drops cached tokens of a platform (after its registration
// changed).
func (s *Services) Forget(platformID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.tokens {
		if strings.HasPrefix(k, platformID+" ") {
			delete(s.tokens, k)
		}
	}
}

// Token obtains an access token with the client credentials grant and a
// signed JWT client assertion (RFC 7523), as the LTI security framework
// requires.
func (s *Services) Token(ctx context.Context, p ServicePlatform, scopes []string) (string, error) {
	sc := append([]string{}, scopes...)
	sort.Strings(sc)
	cacheKey := p.ID + " " + strings.Join(sc, " ")
	s.mu.Lock()
	if t, ok := s.tokens[cacheKey]; ok && s.now().Before(t.exp) {
		s.mu.Unlock()
		return t.token, nil
	}
	s.mu.Unlock()
	k, err := s.Key(ctx)
	if err != nil {
		return "", err
	}
	aud := p.Audience
	if aud == "" {
		aud = p.TokenURL
	}
	now := s.now()
	assertion, err := k.Sign(map[string]any{"iss": p.ClientID, "sub": p.ClientID, "aud": aud,
		"iat": unix(now), "exp": unix(now.Add(5 * time.Minute)), "jti": jti()})
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"client_credentials"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {assertion}, "scope": {strings.Join(sc, " ")}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := s.do(req, "token", &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", errors.New("lti: token: no access_token")
	}
	life := time.Duration(out.ExpiresIn) * time.Second
	if life <= 0 || life > 24*time.Hour {
		life = time.Hour
	}
	s.mu.Lock()
	if s.tokens == nil {
		s.tokens = map[string]cachedToken{}
	}
	s.tokens[cacheKey] = cachedToken{token: out.AccessToken, exp: now.Add(life - life/10)}
	s.mu.Unlock()
	return out.AccessToken, nil
}

func (s *Services) do(req *http.Request, op string, out any) error {
	resp, err := client(s.HTTP).Do(req)
	if err != nil {
		return fmt.Errorf("lti: %s: %w", op, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxServiceBytes+1))
	if err != nil {
		return fmt.Errorf("lti: %s: %w", op, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return &ServiceError{Op: op, Status: resp.StatusCode, Body: snippet}
	}
	if len(body) > maxServiceBytes {
		return fmt.Errorf("lti: %s: response too large", op)
	}
	if out == nil || len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("lti: %s: %w", op, err)
	}
	if h, ok := out.(interface{ setLink(string) }); ok {
		h.setLink(resp.Header.Get("Link"))
	}
	return nil
}

// LineItem is an AGS line item (gradebook column).
type LineItem struct {
	ID             string  `json:"id,omitempty"`
	ScoreMaximum   float64 `json:"scoreMaximum"`
	Label          string  `json:"label"`
	ResourceID     string  `json:"resourceId,omitempty"`
	ResourceLinkID string  `json:"resourceLinkId,omitempty"`
	Tag            string  `json:"tag,omitempty"`
}

// FindOrCreateLineItem returns the line item of a resource link with the
// given tag from the line items container, creating it when missing.
func (s *Services) FindOrCreateLineItem(ctx context.Context, p ServicePlatform, lineItemsURL string, want LineItem) (*LineItem, error) {
	tok, err := s.Token(ctx, p, []string{ScopeLineItem})
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(lineItemsURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	if want.ResourceLinkID != "" {
		q.Set("resource_link_id", want.ResourceLinkID)
	}
	if want.Tag != "" {
		q.Set("tag", want.Tag)
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", mtLineItems)
	var items []LineItem
	if err := s.do(req, "lineitems", &items); err != nil {
		return nil, err
	}
	for i := range items {
		if (want.ResourceLinkID == "" || items[i].ResourceLinkID == want.ResourceLinkID) && (want.Tag == "" || items[i].Tag == want.Tag) && items[i].ID != "" {
			return &items[i], nil
		}
	}
	body, _ := json.Marshal(want)
	req, err = http.NewRequestWithContext(ctx, http.MethodPost, lineItemsURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mtLineItem)
	req.Header.Set("Accept", mtLineItem)
	var created LineItem
	if err := s.do(req, "lineitem create", &created); err != nil {
		return nil, err
	}
	if created.ID == "" {
		return nil, errors.New("lti: lineitem create: no id")
	}
	return &created, nil
}

// Score is an AGS score publication.
type Score struct {
	UserID           string   `json:"userId"`
	ScoreGiven       *float64 `json:"scoreGiven,omitempty"`
	ScoreMaximum     *float64 `json:"scoreMaximum,omitempty"`
	Comment          string   `json:"comment,omitempty"`
	Timestamp        string   `json:"timestamp"`
	ActivityProgress string   `json:"activityProgress"`
	GradingProgress  string   `json:"gradingProgress"`
}

// ScoresURL returns the scores endpoint of a line item: its path plus
// "/scores", keeping any query string.
func ScoresURL(lineItem string) (string, error) {
	u, err := url.Parse(lineItem)
	if err != nil || u.Host == "" {
		return "", errors.New("lti: bad line item URL")
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + "/scores"
	u.RawPath = ""
	return u.String(), nil
}

// PostScore publishes one learner's score to a line item.
func (s *Services) PostScore(ctx context.Context, p ServicePlatform, lineItem string, sc Score) error {
	tok, err := s.Token(ctx, p, []string{ScopeScore})
	if err != nil {
		return err
	}
	target, err := ScoresURL(lineItem)
	if err != nil {
		return err
	}
	if sc.Timestamp == "" {
		sc.Timestamp = s.now().UTC().Format(time.RFC3339Nano)
	}
	body, _ := json.Marshal(sc)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mtScore)
	return s.do(req, "score", nil)
}

// Member is one entry of an NRPS membership container.
type Member struct {
	UserID string   `json:"user_id"`
	Status string   `json:"status,omitempty"`
	Name   string   `json:"name,omitempty"`
	Email  string   `json:"email,omitempty"`
	Roles  []string `json:"roles"`
}

// IsLearner reports whether a member has a learner role.
func (m Member) IsLearner() bool { return (&Launch{Roles: m.Roles}).IsLearner() }

type membershipPage struct {
	Members []Member `json:"members"`
	next    string
}

var nextLinkRe = regexp.MustCompile(`<([^>]+)>\s*;\s*rel="?next"?`)

func (m *membershipPage) setLink(h string) {
	if mm := nextLinkRe.FindStringSubmatch(h); mm != nil {
		m.next = mm[1]
	}
}

// Members reads a course roster with NRPS, following "next" links (at
// most a bounded number of pages).
func (s *Services) Members(ctx context.Context, p ServicePlatform, membershipsURL string) ([]Member, error) {
	tok, err := s.Token(ctx, p, []string{ScopeNRPS})
	if err != nil {
		return nil, err
	}
	var out []Member
	next := membershipsURL
	origin := Origin(membershipsURL)
	for page := 0; next != "" && page < maxNRPSPages; page++ {
		if Origin(next) != origin {
			return nil, errors.New("lti: memberships: next page on another origin")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Accept", mtMemberships)
		var pg membershipPage
		if err := s.do(req, "memberships", &pg); err != nil {
			return nil, err
		}
		out = append(out, pg.Members...)
		next = pg.next
	}
	return out, nil
}
