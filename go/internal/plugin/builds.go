package plugin

import (
	"bytes"
	"context"
	"dsh-lesson/internal/atomicwrite"
	"errors"
	"go.yaml.in/yaml/v3"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const undecided = "set this to true or false"
const policyName = "pnpm-workspace.yaml"

var ignored = regexp.MustCompile(`\bIgnored build scripts: ([^\r\n]+)`)
var gitPrepare = regexp.MustCompile(`(?ms)ERR_PNPM_GIT_DEP_PREPARE_NOT_ALLOWED.*?^allowBuilds:\r?\n[ \t]+([^\r\n]+?): true\r?$`)

func allowedBuildKey(name string) bool {
	if name == "" || strings.ContainsAny(name, "?*\n\r\x00") {
		return false
	}
	if _, location, ok := strings.Cut(name, "@git+"); ok {
		address, _, _ := strings.Cut(location, "#")
		u, e := url.Parse(address)
		if e != nil || u.Host == "" {
			return false
		}
		if u.User != nil {
			if _, pass := u.User.Password(); pass || u.Scheme == "https" || u.Scheme == "http" {
				return false
			}
		}
	}
	return !webLogin.MatchString(name)
}
func BlockedBuildNames(output string) []string {
	var keys []string
	if m := ignored.FindStringSubmatch(output); len(m) > 1 {
		keys = strings.Split(m[1], ",")
	}
	if m := gitPrepare.FindStringSubmatch(output); len(m) > 1 {
		keys = append(keys, m[1])
	}
	out := []string{}
	for _, key := range keys {
		name := strings.TrimSpace(key)
		if allowedBuildKey(name) {
			out = append(out, name)
		}
	}
	return out
}

type buildPolicy struct {
	doc     yaml.Node
	builds  *yaml.Node
	pending []string
	keys    map[string]*yaml.Node
}

func scalar(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }
func mapping() *yaml.Node        { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }
func safeTree(n *yaml.Node) bool {
	if n == nil || n.Kind == yaml.AliasNode || n.Anchor != "" {
		return false
	}
	for _, v := range n.Content {
		if !safeTree(v) {
			return false
		}
	}
	return true
}
func readPolicy(dir string) (*buildPolicy, error) {
	path := filepath.Join(dir, policyName)
	raw := []byte("{}\n")
	if info, e := os.Lstat(path); e == nil {
		if !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return nil, ErrPolicy
		}
		raw, e = os.ReadFile(path)
		if e != nil || len(raw) > 1<<20 {
			return nil, ErrPolicy
		}
	} else if !errors.Is(e, fs.ErrNotExist) {
		return nil, ErrPolicy
	}
	p := &buildPolicy{keys: map[string]*yaml.Node{}, pending: []string{}}
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}\n")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if decoder.Decode(&p.doc) != nil || len(p.doc.Content) != 1 || decoder.Decode(&yaml.Node{}) != io.EOF {
		return nil, ErrPolicy
	}
	root := p.doc.Content[0]
	var check Fields
	if root.Kind != yaml.MappingNode || root.Decode(&check) != nil {
		return nil, ErrPolicy
	}
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == "allowBuilds" {
			p.builds = root.Content[i+1]
		}
	}
	if p.builds == nil {
		p.builds = mapping()
		root.Content = append(root.Content, scalar("allowBuilds"), p.builds)
	}
	if p.builds.Kind != yaml.MappingNode || !safeTree(p.builds) {
		return nil, ErrPolicy
	}
	for i := 0; i < len(p.builds.Content); i += 2 {
		k, v := p.builds.Content[i], p.builds.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" {
			return nil, ErrPolicy
		}
		p.keys[k.Value] = v
		if v.Kind == yaml.ScalarNode && v.Value == undecided && allowedBuildKey(k.Value) {
			p.pending = append(p.pending, k.Value)
		}
	}
	return p, nil
}

func editPolicy(ctx context.Context, dir string, operation func(*buildPolicy) (bool, error)) error {
	path := filepath.Join(dir, policyName)
	release, e := atomicwrite.Acquire(ctx, path)
	if e != nil {
		return e
	}
	defer release()
	policy, e := readPolicy(dir)
	if e != nil {
		return e
	}
	write, e := operation(policy)
	if e != nil || !write {
		return e
	}
	policy.doc.Content[0].Style = 0
	policy.builds.Style = 0
	data, e := yaml.Marshal(&policy.doc)
	if e != nil {
		return ErrPolicy
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	return atomicwrite.Publish(path, data)
}
func RecordPendingBuilds(ctx context.Context, dir, output string) ([]string, error) {
	var pending []string
	e := editPolicy(ctx, dir, func(p *buildPolicy) (bool, error) {
		pending = append([]string{}, p.pending...)
		for _, key := range BlockedBuildNames(output) {
			if p.keys[key] != nil {
				continue
			}
			value := scalar(undecided)
			p.builds.Content = append(p.builds.Content, scalar(key), value)
			p.keys[key] = value
			pending = append(pending, key)
		}
		return len(pending) > len(p.pending), nil
	})
	if e != nil {
		return nil, e
	}
	return pending, nil
}
func ApproveBuilds(ctx context.Context, dir string, names []string) error {
	return editPolicy(ctx, dir, func(p *buildPolicy) (bool, error) {
		for _, name := range names {
			if !slices.Contains(p.pending, name) {
				return false, ErrStale
			}
		}
		for _, name := range names {
			v := p.keys[name]
			v.Tag = "!!bool"
			v.Style = 0
			v.Value = "true"
		}
		return len(names) > 0, nil
	})
}
