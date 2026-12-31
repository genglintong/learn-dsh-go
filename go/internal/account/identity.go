package account

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"

	"dsh-lesson/internal/credentials"
)

// Device and account information is for the host only.
type DeviceIdentity struct {
	DeviceID  string `json:"-"`
	UserID    string `json:"-"`
	OSVersion string `json:"-"`
}

func (DeviceIdentity) String() string   { return "[device]" }
func (DeviceIdentity) GoString() string { return "[device]" }

type PlatformSession struct {
	origin           string
	UserID           string `json:"-"`
	EmbeddedPageDist string `json:"-"`
	epoch            context.Context
	token            string
	headers          http.Header
}

func (p *PlatformSession) Origin() string { return p.origin }
func (PlatformSession) String() string    { return "[platform session]" }
func (PlatformSession) GoString() string  { return "[platform session]" }
func (p *PlatformSession) Apply(r *http.Request) error {
	if p == nil || p.epoch == nil || p.epoch.Err() != nil || r == nil || r.URL == nil || r.Host != "" && r.Host != r.URL.Host {
		return ErrProtocol
	}
	u, e := originURL(r.URL.String())
	if e != nil || u.Scheme+"://"+u.Host != p.origin {
		return ErrProtocol
	}
	if r.Header == nil {
		r.Header = make(http.Header)
	}
	for k, v := range p.headers {
		r.Header.Set(k, v[0])
	}
	r.Header.Set(Header, p.token)
	return nil
}
func (s *Service) GetPlatformSession() (*PlatformSession, error) {
	g, e := s.capture()
	if e != nil || g.epoch == nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if g.epoch.Err() != nil || s.details != g.epoch || s.closed {
		return nil, nil
	}
	p := &PlatformSession{origin: s.platform.config.PlatformOrigin, EmbeddedPageDist: s.platform.config.EmbeddedPageDist, epoch: g.epoch, token: g.token, headers: s.platform.details.Clone()}
	if s.cache != nil && s.cache.token == g.token && s.cache.value.ID != nil {
		p.UserID = *s.cache.value.ID
	}
	return p, nil
}
func (s *Service) GetDeviceIdentity() (DeviceIdentity, error) {
	p, e := s.GetPlatformSession()
	if e != nil {
		return DeviceIdentity{}, e
	}
	d := DeviceIdentity{OSVersion: runtime.GOOS}
	if p != nil {
		d.UserID = p.UserID
	}
	if r, ok := s.store.Read(deviceKey); ok && r.Kind == credentials.Grant {
		var v struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(r.Payload, &v) == nil && validDevice(v.ID) {
			d.DeviceID = v.ID
		}
	}
	return d, nil
}
