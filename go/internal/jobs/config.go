// Package jobs owns short-lived command handles. Only lifecycle events and
// inbox messages cross the process boundary. A recovered log is not a PID.
package jobs

import (
	"math"
	"slices"

	"dsh-lesson/internal/pwsh"
	"dsh-lesson/internal/toolinput"
)

type Config struct {
	Power                                                 bool
	Program                                               string
	Independent, DisabledPersistent, Controls, Local, Env bool
	NoBackground, NoPromotion, Quiet                      bool
	Timeout, MaxTimeout, Grace, MaxOutput, MaxSpill       int
	Limit, Retain, SettledRetain, Poll                    int
	Wait, MaxWait, MaxWakes, Inline                       int
}

func Default() Config {
	return Config{Timeout: 120000, MaxTimeout: 600000, Grace: 3000, MaxOutput: 64000, MaxSpill: 64 << 20, Limit: 10, Retain: 256 << 10, SettledRetain: 16 << 10, Poll: 150, Wait: 30000, MaxWait: 600000, Inline: 2048}
}

func (c *Config) Configure(id string, m map[string]any) bool {
	ints := map[string]*int{}
	flags := map[string]*bool{}
	switch id {
	case "tool-bash", "tool-pwsh":
		if c.Independent {
			return false
		}
		c.Power = id == "tool-pwsh"
		c.Independent = true
		flags = map[string]*bool{"enableRunInBackground": &c.NoBackground, "promoteOnTimeout": &c.NoPromotion}
	case "shell-env":
		c.Env = true
	case "jobs":
		ints = map[string]*int{"maxConcurrentJobsPerOwner": &c.Limit, "retainBytes": &c.Retain, "settledRetainBytes": &c.SettledRetain, "pumpPollMs": &c.Poll}
	case "bash-sandbox", "bash-local", "pwsh-local", "pwsh-sandbox":
		c.Local = true
		ints = map[string]*int{"timeoutMs": &c.Timeout, "maxTimeoutMs": &c.MaxTimeout, "maxOutputBytes": &c.MaxOutput, "maxSpillBytes": &c.MaxSpill, "graceMs": &c.Grace}
	case "tool-jobs":
		c.Controls = true
		ints = map[string]*int{"waitTimeoutMs": &c.Wait, "maxWaitTimeoutMs": &c.MaxWait, "maxConsecutiveWakes": &c.MaxWakes, "inlineOutputBytes": &c.Inline}
	default:
		return false
	}
	for key, raw := range m {
		if key == "pwshPath" && (id == "pwsh-local" || id == "pwsh-sandbox") {
			value, ok := raw.(string)
			if !ok {
				return false
			}
			c.Program = value
			continue
		}
		if flag := flags[key]; flag != nil {
			b, ok := raw.(bool)
			if !ok {
				return false
			}
			*flag = !b
			continue
		}
		if key == "completionDelivery" && id == "tool-jobs" {
			value, ok := raw.(string)
			if !ok || value != "quiet" && value != "wakeup" {
				return false
			}
			c.Quiet = value == "quiet"
			continue
		}
		ptr := ints[key]
		if ptr == nil {
			return false
		}
		v := 0
		switch n := raw.(type) {
		case int:
			v = n
		case float64:
			if n != math.Trunc(n) || n > math.MaxInt32 {
				return false
			}
			v = int(n)
		default:
			return false
		}
		if v < 0 || v > math.MaxInt32 || v == 0 && key != "inlineOutputBytes" {
			return false
		}
		*ptr = v
	}
	return true
}
func (c Config) AllowsBackground() bool { return !c.NoBackground }
func (c Config) Promotes() bool         { return c.AllowsBackground() && !c.NoPromotion }
func (c Config) Definitions() []toolinput.Spec {
	var defs []toolinput.Spec
	for _, spec := range Specs {
		if spec.Name == "bash" {
			if !c.Independent {
				continue
			}
			if c.Power {
				spec = pwsh.Specs[0]
			}
			spec.Fields = slices.Clone(spec.Fields)
			if !c.AllowsBackground() {
				spec.Fields = slices.DeleteFunc(spec.Fields, func(f toolinput.Field) bool { return f.Name == "run_in_background" })
			}
			if !c.Promotes() {
				for i, f := range spec.Fields {
					if f.Name == "timeoutMs" {
						spec.Fields[i].Description = "Timeout in milliseconds. The executor applies its configured default and cap, and kills the command on expiry."
					}
				}
			}
		} else if !c.Controls {
			continue
		}
		defs = append(defs, spec)
	}
	return defs
}
