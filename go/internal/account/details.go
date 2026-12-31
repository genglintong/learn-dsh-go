package account

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"time"
)

type Profile struct{ ID, Name, Contact, AvatarURL *string }

func (Profile) String() string   { return "[profile]" }
func (Profile) GoString() string { return "[profile]" }

type ProfileResult struct {
	Status string
	Value  Profile
}
type profileSnapshot struct {
	token string
	value Profile
}
type Wallet struct {
	Currency string `json:"currency"`
	Balance  string `json:"balance"`
}
type BalanceResult struct {
	Status              string
	Value, BonusWallets []Wallet
}

var decimal = regexp.MustCompile(`(?i)^-?(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:e[+-]?[0-9]+)?$`)

func first(values ...string) *string {
	for _, v := range values {
		if v != "" {
			return &v
		}
	}
	return nil
}
func parseProfile(raw json.RawMessage) (Profile, bool) {
	var u struct {
		ID       *string `json:"id"`
		Email    *string `json:"email"`
		Mobile   string  `json:"mobile"`
		Fallback string  `json:"mobile_number"`
		Identity *struct {
			Name    json.RawMessage `json:"name"`
			Picture *string         `json:"picture"`
		} `json:"id_profile"`
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &u) != nil || u.Email == nil || json.Unmarshal(raw, &fields) != nil ||
		string(fields["mobile"]) == "null" || string(fields["mobile_number"]) == "null" {
		return Profile{}, false
	}
	p := Profile{ID: u.ID, Contact: first(u.Mobile, u.Fallback, *u.Email)}
	if i := u.Identity; i != nil {
		var name string
		if json.Unmarshal(i.Name, &name) != nil {
			return Profile{}, false
		}
		p.Name = first(name)
		if i.Picture != nil {
			p.AvatarURL = first(*i.Picture)
		}
	}
	return p, true
}
func cloneProfile(p Profile) Profile {
	copyString := func(x *string) *string {
		if x == nil {
			return nil
		}
		s := *x
		return &s
	}
	return Profile{copyString(p.ID), copyString(p.Name), copyString(p.Contact), copyString(p.AvatarURL)}
}
func parseBalance(raw []byte) *BalanceResult {
	var b struct {
		Normal []Wallet `json:"normal_wallets"`
		Bonus  []Wallet `json:"bonus_wallets"`
	}
	if json.Unmarshal(raw, &b) == nil && b.Normal != nil && b.Bonus != nil {
		for _, category := range [][]Wallet{b.Normal, b.Bonus} {
			for _, w := range category {
				if w.Currency != "USD" && w.Currency != "CNY" || !decimal.MatchString(w.Balance) {
					return &BalanceResult{Status: "failed"}
				}
			}
		}
		return &BalanceResult{"ready", b.Normal, b.Bonus}
	}
	return &BalanceResult{Status: "failed"}
}

type snapshot struct {
	epoch context.Context
	token string
}

func (s *Service) capture() (snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.removing {
		return snapshot{}, nil
	}
	g, e := readGrant(s.store)
	if e != nil || g.Token == "" {
		return snapshot{}, e
	}
	if g.Issuer != s.platform.config.PlatformOrigin {
		return snapshot{}, ErrProtocol
	}
	return snapshot{s.details, g.Token}, nil
}
func (s *Service) read(ctx context.Context, b snapshot, c Client, method, path string, body any) (json.RawMessage, bool, error) {
	if b.epoch == nil || b.epoch.Err() != nil {
		return nil, false, nil
	}
	req, stop := context.WithCancel(ctx)
	defer stop()
	detach := context.AfterFunc(b.epoch, stop)
	defer detach()
	data, e := s.platform.request(req, c, method, path, b.token, body)
	if b.epoch.Err() != nil {
		return nil, false, nil
	}
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if e == errRejected {
		_, e = s.remove(Client{}, b.epoch, b.token)
		return nil, false, e
	}
	return data, true, e
}
func (s *Service) GetProfile(ctx context.Context, c Client) (*ProfileResult, error) {
	b, e := s.capture()
	if e != nil || b.epoch == nil {
		return nil, e
	}
	s.mu.Lock()
	var p Profile
	ready := false
	if a := s.attempt; a != nil && a.initial != nil && a.initial.token == b.token {
		p = a.initial.value
		ready = true
		a.initial = nil
	}
	s.mu.Unlock()
	if !ready {
		data, ok, e := s.read(ctx, b, c, "GET", "/auth-api/v0/users/current", nil)
		if !ok {
			return nil, e
		}
		p, ready = parseProfile(data)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if b.epoch != s.details || s.closed {
		return nil, nil
	}
	if ready {
		before, after := "", ""
		if s.cache != nil && s.cache.value.ID != nil {
			before = *s.cache.value.ID
		}
		if p.ID != nil {
			after = *p.ID
		}
		s.cache = &profileSnapshot{b.token, p}
		if before != after {
			s.changed("identity")
		}
	} else if s.cache != nil && s.cache.token == b.token {
		p = s.cache.value
	} else {
		return &ProfileResult{Status: "failed"}, nil
	}
	return &ProfileResult{"ready", cloneProfile(p)}, nil
}
func (s *Service) GetBalance(ctx context.Context, c Client) (*BalanceResult, error) {
	b, e := s.capture()
	if e != nil {
		return nil, e
	}
	data, ok, e := s.read(ctx, b, c, "GET", "/api/v0/users/get_user_summary", nil)
	if !ok {
		return nil, e
	}
	return parseBalance(data), nil
}

type Target struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}
type Action struct {
	Label  string `json:"label"`
	Style  string `json:"style"`
	Target Target `json:"target"`
}
type Notification struct {
	ID           string          `json:"id"`
	CreatedAt    string          `json:"createdAt"`
	DisplayUntil *string         `json:"displayUntil"`
	Title        string          `json:"title"`
	Body         string          `json:"body"`
	Actions      []Action        `json:"actions"`
	Data         json.RawMessage `json:"data,omitempty"`
}
type Batch struct {
	NextPollAfterSeconds float64        `json:"nextPollAfterSeconds"`
	Notifications        []Notification `json:"notifications"`
}

func parseNotice(data []byte) (Notification, bool) {
	var n struct {
		ID           *string         `json:"id"`
		CreatedAt    string          `json:"created_at"`
		DisplayUntil json.RawMessage `json:"display_until"`
		Title        *string         `json:"title"`
		Body         *string         `json:"body"`
		Actions      []struct {
			Label  *string `json:"label"`
			Style  string  `json:"style"`
			Target Target  `json:"target"`
		} `json:"actions"`
		Data json.RawMessage `json:"data"`
	}
	var until *string
	if json.Unmarshal(data, &n) != nil || n.ID == nil || n.Title == nil || n.Body == nil || n.Actions == nil || json.Unmarshal(n.DisplayUntil, &until) != nil {
		return Notification{}, false
	}
	if _, e := time.Parse(time.RFC3339Nano, n.CreatedAt); e != nil {
		return Notification{}, false
	}
	if until != nil {
		if _, e := time.Parse(time.RFC3339Nano, *until); e != nil {
			return Notification{}, false
		}
	}
	out := Notification{*n.ID, n.CreatedAt, until, *n.Title, *n.Body, []Action{}, n.Data}
	for _, a := range n.Actions {
		if a.Label == nil || a.Style != "primary" && a.Style != "secondary" {
			return Notification{}, false
		}
		switch a.Target.Type {
		case "dismiss":
			a.Target.Name = ""
		case "app_route":
			if a.Target.Name != "account" {
				return Notification{}, false
			}
		default:
			return Notification{}, false
		}
		out.Actions = append(out.Actions, Action{*a.Label, a.Style, a.Target})
	}
	return out, true
}
func (s *Service) GetNotifications(ctx context.Context, c Client) (*Batch, error) {
	b, e := s.capture()
	if e != nil {
		return nil, e
	}
	data, ok, e := s.read(ctx, b, c, "GET", "/api/v0/users/notifications/list", nil)
	if !ok || e != nil {
		return nil, e
	}
	var list struct {
		Delay   float64           `json:"next_poll_after"`
		Notices []json.RawMessage `json:"notifications"`
	}
	if json.Unmarshal(data, &list) != nil || list.Delay <= 0 || list.Delay > 2147483.647 || list.Notices == nil {
		return nil, ErrProtocol
	}
	batch := &Batch{list.Delay, []Notification{}}
	for _, entry := range list.Notices {
		if notice, ok := parseNotice(entry); ok {
			batch.Notifications = append(batch.Notifications, notice)
		}
	}
	return batch, nil
}
func (s *Service) GetNotificationContent(ctx context.Context, id string, c Client) (*Notification, error) {
	b, e := s.capture()
	if e != nil {
		return nil, e
	}
	data, ok, e := s.read(ctx, b, c, "GET", "/api/v0/users/notifications/content?id="+url.QueryEscape(id), nil)
	if !ok || e != nil {
		return nil, e
	}
	n, valid := parseNotice(data)
	if !valid || n.ID != id {
		return nil, ErrProtocol
	}
	return &n, nil
}
func (s *Service) ReportNotificationEvent(ctx context.Context, id, event string, c Client) (bool, error) {
	switch event {
	case "displayed", "cta_clicked", "dismissed":
	default:
		return false, ErrProtocol
	}
	b, e := s.capture()
	if e != nil {
		return false, e
	}
	data, ok, e := s.read(ctx, b, c, "POST", "/api/v0/users/notifications/events", map[string]string{"notification_id": id, "type": event})
	if !ok || e != nil {
		return false, e
	}
	var ack struct {
		Acked *bool `json:"acked"`
	}
	if json.Unmarshal(data, &ack) != nil || ack.Acked == nil {
		return false, ErrProtocol
	}
	return true, nil
}
