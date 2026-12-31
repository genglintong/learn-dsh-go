package sessionquery

import (
	"encoding/json"
	"sort"
	"strings"
)

type Scope int

const (
	sessionScope Scope = iota
	eventScope
	textScope
)

type Filters []Object

func filterSet(raw any, scope Scope) (Filters, error) {
	out := Filters{}
	if raw == nil {
		return out, nil
	}
	if array(raw) == nil {
		return nil, invalid
	}
	for _, r := range array(raw) {
		f := object(r)
		kind := str(f["kind"])
		entry := Object{"kind": kind}
		switch kind {
		case "created-at", "seq", "time":
			if (kind == "created-at") != (scope == sessionScope) {
				return nil, invalid
			}
			for _, k := range []string{"from", "to"} {
				if val, ok := f[k]; ok {
					v, ok := finite(val)
					if !ok {
						return nil, invalid
					}
					entry[k] = v
				}
			}
			lo, a := finite(entry["from"])
			hi, b := finite(entry["to"])
			if a && b && lo > hi {
				return nil, invalid
			}
		case "text":
			s := normalize(str(f["text"]))
			if scope != textScope || s == "" {
				return nil, invalid
			}
			entry["text"] = s
		case "id", "cwd", "parent", "availability", "type", "surface":
			if (kind == "type" || kind == "surface") != (scope != sessionScope) || array(f["values"]) == nil {
				return nil, invalid
			}
			list := append([]any{}, array(f["values"])...)
			for _, v := range list {
				if v == nil && (kind == "cwd" || kind == "parent") {
					continue
				}
				value, ok := v.(string)
				if !ok || kind == "availability" && value != "live" && value != "persisted" || kind == "surface" && value != "shadowed" && value != "current" && value != "log-only" {
					return nil, invalid
				}
			}
			sort.Slice(list, func(i, j int) bool {
				return list[i] == nil && list[j] != nil || list[i] != nil && list[j] != nil && str(list[i]) < str(list[j])
			})
			entry["values"] = list
		default:
			return nil, invalid
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := json.Marshal(out[i])
		b, _ := json.Marshal(out[j])
		return string(a) < string(b)
	})
	return out, nil
}
func normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

func (fs Filters) match(row Object) bool {
	for _, f := range fs {
		kind := str(f["kind"])
		field := kind
		values := row
		if header := object(row["header"]); header != nil {
			values = header
		}
		switch kind {
		case "seq", "created-at", "time":
			if kind == "created-at" {
				field = "createdAt"
			}
			actual, valid := finite(values[field])
			low, a := finite(f["from"])
			high, b := finite(f["to"])
			if !valid || a && actual < low || b && actual > high {
				return false
			}
		case "text":
			if !strings.Contains(strings.ToLower(normalize(str(row["text"]))), strings.ToLower(str(f["text"]))) {
				return false
			}
		default:
			yes := false
			if kind == "parent" {
				field = "parentSession"
			}
			for _, v := range array(f["values"]) {
				if kind == "availability" {
					yes = row[str(v)] == true
				} else {
					yes = values[field] == v
				}
				if yes {
					break
				}
			}
			if !yes {
				return false
			}
		}
	}
	return true
}

// The upstream SQLite engine has two budgets: outer SQL predicates and
// parameter bindings. Range endpoints count separately. A selection of both
// availability flags compiles to no restriction at all.
func Fits(within bool, groups ...Filters) bool {
	clauses, params := 0, 12 // ten document bindings, limit, offset
	if within {
		clauses++
		params++
	}
	for _, filters := range groups {
		for _, f := range filters {
			switch f["kind"] {
			case "seq", "time", "created-at":
				for _, end := range []string{"from", "to"} {
					if _, ok := f[end]; ok {
						clauses++
						params++
					}
				}
			case "availability":
				live, disk := false, false
				for _, v := range array(f["values"]) {
					live = live || v == "live"
					disk = disk || v == "persisted"
				}
				if !(live && disk) {
					clauses++
				}
			default:
				clauses++
				for _, v := range array(f["values"]) {
					if v != nil {
						params++
					}
				}
			}
		}
	}
	return clauses <= 14 && params <= 32766
}
