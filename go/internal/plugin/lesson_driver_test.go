package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// This is the child half of a Go-only exercise. It does not call a package
// registry. Only the command launched by packageLesson may edit its sandbox.
func TestPackageLessonDriver(t *testing.T) {
	at := slices.Index(os.Args, "--")
	if at < 0 || at+1 >= len(os.Args) {
		return
	}
	if _, e := os.Stat(".lesson-command"); e != nil {
		return
	}
	args := os.Args[at+1:]
	done := func(v any) {
		if v != nil {
			if json.NewEncoder(os.Stdout).Encode(v) != nil {
				os.Exit(2)
			}
		}
		os.Exit(0)
	}
	body, e := os.ReadFile("package.json")
	if e != nil {
		os.Exit(2)
	}
	var pkg Fields
	if json.Unmarshal(body, &pkg) != nil || pkg["name"] != "dsh-profile-test" {
		os.Exit(2)
	}
	if args[0] == "config" {
		fmt.Println(OfficialRegistry)
		done(nil)
	}
	if len(args) < 2 {
		os.Exit(2)
	}
	if args[0] == "install" {
		put(t, ".repair-mode", args[1])
		done(nil)
	}
	name, v, _ := strings.Cut(args[1], "@")
	if name != "extra" && name != "fruit" {
		os.Exit(2)
	}
	if v == "" {
		v = "1.0.0"
	}
	info := Fields{"name": name, "version": v, "dsh": Fields{"bundle": Fields{"patch": "rows.yml"}}}
	deps := object(pkg["dependencies"])
	write := func(file string, data Fields) {
		raw, err := json.Marshal(data)
		must(t, err)
		put(t, file, string(raw))
	}
	switch args[0] {
	case "view":
		if slices.Contains(args, "versions") {
			done(Fields{"versions": []string{"1.2.0", "3.0.0", "1.0.0", "2.0.0"}, "dist-tags": Fields{"latest": "2.0.0"}})
		}
		if v == "3.0.0" {
			info["engines"] = Fields{"dsh": "^9"}
		}
		done(info)
	case "remove":
		delete(deps, name)
	case "add":
		if name == "fruit" && !slices.Contains(args, "--registry="+mockMirror) {
			deps["unfinished"] = "1.0.0"
			write("package.json", pkg)
			put(t, "pnpm-lock.yaml", "partial")
			fmt.Fprintln(os.Stderr, "ECONNRESET")
			os.Exit(1)
		}
		if deps["unfinished"] != nil {
			os.Exit(2)
		}
		deps[name] = v
		dir := filepath.Join("node_modules", name)
		write(filepath.Join(dir, "package.json"), info)
		put(t, filepath.Join(dir, "rows.yml"), "- insert: [{ id: "+name+"-row, name: 'cordis:fruit' }]\n")
	default:
		os.Exit(2)
	}
	write("package.json", pkg)
	done(nil)
}

func packageLesson(t *testing.T, failReload bool) *packageDemo {
	t.Helper()
	exe, e := os.Executable()
	must(t, e)
	d := &packageDemo{}
	d.demoProfile = demoManager(t, func(o *ProfileOptions) {
		o.Packages = &PackageOptions{Command: exe, Args: []string{"-test.run=^TestPackageLessonDriver$", "--"},
			ListLimit: 2, Concurrency: 2, Fallbacks: []string{mockMirror}, Progress: func(p PackageProgress) { d.steps = append(d.steps, p) }}
		if failReload {
			o.Reconcile = func(_ context.Context, rows []Fields, ids []string) (Reload, error) {
				if failReload && slices.Contains(ids, "extra-row") {
					failReload = false
					return Reload{}, ErrUnavailable
				}
				return Reload{Live: ProjectEntries(rows)}, nil
			}
		}
	})
	put(t, d.manager.userFile(".lesson-command"), "fixture")
	return d
}
