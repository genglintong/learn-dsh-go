package settings

import (
	"context"
	"errors"
)

type Document struct {
	Writable    bool         `json:"writable"`
	HasDocument bool         `json:"hasDocument"`
	Namespaces  []Descriptor `json:"namespaces"`
}
type Request struct {
	NS               string `json:"ns"`
	Patch            Fields `json:"patch,omitempty"`
	Section          Fields `json:"section,omitempty"`
	Ops              []Op   `json:"ops,omitempty"`
	ExpectedRevision *int   `json:"expectedRevision,omitempty"`
}
type RemoteError struct {
	Code    string
	Details Fields
}

func (e *RemoteError) Error() string { return e.Code }

type Controller struct {
	Forms        *Forms
	OpenTextFile func(context.Context, string) error
}

func (c Controller) Describe() Document {
	if c.Forms == nil {
		return Document{Namespaces: []Descriptor{}}
	}
	return Document{true, true, c.Forms.Describe()}
}
func (c Controller) Write(ctx context.Context, mode string, req Request) (Descriptor, error) {
	if req.NS == "" {
		return Descriptor{}, &RemoteError{"gateway/bad-request", Fields{}}
	}
	if c.Forms == nil {
		return Descriptor{}, &RemoteError{"gateway/internal", Fields{}}
	}
	var e error
	switch mode {
	case "update":
		e = c.Forms.Update(ctx, req.NS, req.Patch, req.ExpectedRevision)
	case "replace":
		e = c.Forms.Replace(ctx, req.NS, req.Section, req.ExpectedRevision)
	case "mutate":
		e = c.Forms.Mutate(ctx, req.NS, req.Ops, req.ExpectedRevision)
	default:
		return Descriptor{}, &RemoteError{"gateway/bad-request", Fields{}}
	}
	if e != nil {
		var clash *Conflict
		if errors.As(e, &clash) {
			return Descriptor{}, &RemoteError{"settings/conflict", Fields{"ns": req.NS, "expected": clash.Expected, "actual": clash.Actual}}
		}
		return Descriptor{}, &RemoteError{"settings/rejected", Fields{"ns": req.NS}}
	}
	for _, v := range c.Forms.Describe() {
		if v.NS == req.NS {
			return v, nil
		}
	}
	return Descriptor{}, &RemoteError{"gateway/internal", Fields{}}
}

// The host supplies its own opener. The SDK never runs a desktop program
// in response to a model or an arbitrary path supplied by a client.
func (c Controller) OpenSettingsDocument(ctx context.Context) error {
	if ctx.Err() != nil {
		return &RemoteError{"gateway/cancelled", Fields{}}
	}
	if c.Forms == nil || c.OpenTextFile == nil {
		return &RemoteError{"gateway/internal", Fields{}}
	}
	if e := c.OpenTextFile(ctx, c.Forms.editor.Path()); e != nil {
		if ctx.Err() != nil {
			return &RemoteError{"gateway/cancelled", Fields{}}
		}
		return &RemoteError{"gateway/internal", Fields{}}
	}
	return nil
}
