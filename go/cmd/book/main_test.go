package main

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestReader(t *testing.T) {
	r, err := newReader(os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	request := func(url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1"+url, nil))
		return w
	}
	for _, url := range []string{
		"/", "/book/README.md", "/SECURITY.md", "/CONTRIBUTING.md",
		"/LICENSE?raw", "/licenses/CC-BY-4.0.txt?raw",
		"/docs/labs/calendar.md", "/go/internal/schedule/testdata/original.json?raw",
		"/go/internal/schedule/testdata/rules.json?raw", "/go/internal/schedule/testdata/tasks.json?raw",
		"/book/start.md", "/book/cart.md",
		"/start/cart/quote.go?raw", "/go/learn/cart/quote_test.go?raw",
		"/go/learn/cart/lookup.go?raw", "/book/prove.md",
		"/go/internal/exercise/testdata/solutions/proof07_test.go?raw", "/book/reading.md",
		"/notes.json", "/book/assets/dsh-excerpts.json",
		"/docs/lessons/README.md", "/docs/labs/sdk-parity.md", "/docs/labs/launcher.md", "/docs/labs/plugin-command.md",
		"/docs/labs/tool-activation.md", "/go/cmd/dsh/bundle_lab_test.go?raw",
		"/docs/labs/live-tools.md", "/go/internal/mcp/listing_lab_test.go?raw",
		"/tests/sdk-mcp.mjs?raw", "/tests/sdk-ptc.mjs?raw",
		"/go/profiles/catalog/base.yml?raw", "/go/profiles/catalog/sdk-minimal.yml?raw",
		"/go/learn/01_ask.go", "/start/01_ask.go?raw",
		"/book/assets/reader.png", "/book/assets/compare.png",
		"/docs/go-gaps.md", "/examples/control.patch.yml?raw", "/examples/instructions.patch.yml?raw", "/examples/read.patch.yml?raw", "/examples/files.patch.yml?raw", "/examples/project.patch.yml?raw", "/licenses/fs-patch.txt?raw",
		"/deep/26/window.go?raw", "/deep/27/mutation.go?raw", "/deep/28/mutation.go?raw", "/deep/29/mutation.go?raw",
		"/deep/30/patch_match.go?raw", "/deep/31/patch_plan.go?raw", "/deep/32/patch_commit.go?raw",
		"/deep/75/projection.go?raw", "/deep/76/action.go?raw", "/deep/77/board.go?raw", "/deep/78/board.go?raw", "/deep/79/execute.go?raw", "/deep/80/sdk_team.go?raw", "/deep/81/registry.go?raw", "/deep/82/registry.go?raw", "/deep/83/output.go?raw", "/deep/84/output.go?raw", "/deep/85/output.go?raw", "/deep/86/sdk_jobs.go?raw", "/deep/87/deadline.go?raw", "/deep/88/scope.go?raw", "/deep/89/schedule.go?raw", "/deep/90/wire.go?raw", "/deep/91/wire.go?raw", "/deep/92/host.go?raw", "/deep/93/loader.go?raw", "/deep/94/render.go?raw", "/deep/95/render.go?raw", "/deep/96/http.go?raw", "/deep/97/host.go?raw", "/deep/98/web.go?raw", "/deep/99/http.go?raw", "/deep/100/web.go?raw", "/deep/101/html.go?raw", "/deep/102/search.go?raw", "/deep/103/search.go?raw", "/deep/104/search.go?raw", "/deep/105/provider.go?raw", "/deep/106/title.go?raw", "/deep/107/title.go?raw", "/deep/108/provider.go?raw", "/deep/109/provider.go?raw", "/deep/110/config.go?raw", "/deep/111/log.go?raw", "/deep/112/log.go?raw", "/deep/113/config.go?raw", "/deep/114/tree.go?raw", "/deep/115/tree.go?raw", "/deep/116/sdk_tree.go?raw", "/deep/117/tree.go?raw", "/deep/118/tree.go?raw", "/deep/119/sdk_child_fork.go?raw", "/deep/120/read.go?raw", "/deep/121/read.go?raw", "/deep/122/service.go?raw", "/deep/123/projection.go?raw", "/deep/124/projection.go?raw", "/deep/125/projection.go?raw", "/deep/126/filters.go?raw", "/deep/127/index.go?raw", "/deep/128/search.go?raw", "/deep/129/search.go?raw", "/deep/130/page.go?raw", "/deep/131/command.go?raw", "/deep/132/command.go?raw", "/deep/133/sdk_terminal.go?raw", "/deep/134/command.go?raw", "/deep/135/command.go?raw", "/deep/136/sdk_terminal.go?raw", "/deep/137/registry.go?raw", "/deep/138/registry.go?raw", "/deep/139/registry.go?raw", "/deep/140/registry.go?raw", "/deep/141/builtin.go?raw", "/deep/142/sdk_commands.go?raw", "/deep/143/markdown.go?raw", "/deep/144/markdown.go?raw", "/deep/145/markdown.go?raw", "/deep/146/arguments.go?raw", "/deep/147/http.go?raw", "/deep/148/archive.go?raw", "/deep/149/archive.go?raw", "/deep/150/attachments.go?raw", "/deep/151/attachments.go?raw", "/deep/152/config.go?raw", "/deep/153/config.go?raw", "/deep/154/compile.go?raw", "/deep/155/realm.go?raw", "/deep/156/sdk_ptc.go?raw", "/deep/157/owner.go?raw", "/deep/158/tool_batch.go?raw", "/deep/159/sdk_ptc.go?raw", "/deep/160/output.go?raw", "/deep/161/output.go?raw", "/deep/162/owner.go?raw", "/deep/163/sdk_tools.go?raw", "/deep/164/config.go?raw", "/deep/165/config.go?raw", "/deep/166/engine.go?raw", "/deep/167/config.go?raw", "/deep/168/config.go?raw", "/deep/169/engine.go?raw", "/deep/170/engine.go?raw", "/deep/171/structured.go?raw", "/deep/172/structured.go?raw", "/deep/173/sdk_workflow.go?raw", "/deep/174/sdk_workflow.go?raw", "/deep/175/sdk_workflow.go?raw", "/deep/176/task.go?raw", "/deep/177/output.go?raw", "/deep/178/ring.go?raw", "/deep/179/ring.go?raw", "/deep/180/ring.go?raw", "/deep/181/events.go?raw", "/deep/182/events.go?raw", "/deep/183/observer.go?raw", "/deep/184/storage.go?raw", "/deep/185/facility.go?raw", "/deep/186/domain.go?raw", "/deep/187/json.go?raw", "/deep/188/records.go?raw", "/deep/189/facility.go?raw", "/deep/190/domain.go?raw", "/deep/191/publish.go?raw", "/deep/192/domain.go?raw", "/deep/193/cache.go?raw", "/deep/194/registry.go?raw", "/deep/195/registry.go?raw", "/deep/196/cache.go?raw", "/deep/197/registry.go?raw", "/deep/198/registry.go?raw", "/deep/199/cache.go?raw", "/deep/200/sdk_projection_cache.go?raw", "/deep/201/sdk_projection_cache.go?raw", "/deep/202/session_usage_checkpoint.go?raw", "/deep/203/sdk_projection_units.go?raw", "/deep/204/stream.go?raw", "/deep/205/credentials.go?raw", "/deep/206/credentials.go?raw", "/deep/207/router.go?raw", "/deep/208/router.go?raw", "/deep/209/router.go?raw", "/deep/210/store.go?raw", "/deep/211/authorization.go?raw", "/deep/212/authorization.go?raw", "/deep/213/authorization.go?raw", "/deep/214/credentials.go?raw", "/deep/215/platform.go?raw", "/deep/216/platform.go?raw", "/deep/217/platform.go?raw", "/deep/218/platform.go?raw", "/deep/219/login.go?raw", "/deep/220/login.go?raw", "/deep/221/platform.go?raw", "/deep/222/login.go?raw", "/deep/223/login.go?raw", "/deep/224/details.go?raw", "/deep/225/details.go?raw", "/deep/226/details.go?raw", "/deep/227/account.go?raw", "/deep/228/watch.go?raw", "/deep/229/account.go?raw", "/deep/230/identity.go?raw", "/deep/231/listing.go?raw", "/deep/232/listing.go?raw", "/deep/233/listing.go?raw", "/deep/234/listing.go?raw", "/deep/235/listing.go?raw", "/deep/236/resolve.go?raw", "/deep/237/resolve.go?raw", "/deep/238/resolve.go?raw", "/deep/239/cache.go?raw", "/deep/240/cache.go?raw", "/deep/241/cache.go?raw", "/deep/242/provider_config.go?raw", "/deep/243/provider.go?raw", "/deep/244/provider.go?raw", "/deep/245/messages_upload_index.go?raw", "/deep/246/tool_history.go?raw", "/deep/247/messages_account.go?raw", "/deep/248/watch.go?raw", "/deep/249/official.go?raw", "/deep/250/official.go?raw", "/deep/251/official.go?raw", "/deep/252/credentials.go?raw", "/deep/253/official.go?raw", "/deep/254/sdk_request_header.go?raw", "/deep/255/sdk_request_header.go?raw", "/deep/256/sdk_official.go?raw", "/deep/257/sdk_request_header.go?raw", "/deep/258/compose.go?raw", "/deep/259/compose.go?raw", "/deep/260/editor.go?raw", "/deep/261/document.go?raw", "/deep/262/document.go?raw", "/deep/263/document.go?raw", "/deep/264/lock.go?raw", "/deep/265/lock.go?raw", "/deep/266/editor.go?raw", "/deep/267/editor.go?raw", "/deep/268/default.go?raw", "/deep/269/default.go?raw", "/deep/270/sdk_model_host.go?raw", "/deep/271/sdk_model_host.go?raw", "/deep/272/sdk_model_host.go?raw", "/deep/273/sdk_model_host.go?raw", "/deep/274/sdk_model_host.go?raw", "/deep/275/sdk_compact.go?raw", "/deep/276/schema.go?raw", "/deep/277/schema.go?raw", "/deep/278/schema.go?raw", "/deep/279/schema.go?raw", "/deep/280/path.go?raw", "/deep/281/path.go?raw", "/deep/282/path.go?raw", "/deep/283/path.go?raw", "/deep/284/schema.go?raw", "/deep/285/forms.go?raw", "/deep/286/forms.go?raw", "/deep/287/forms.go?raw", "/deep/288/import.go?raw", "/deep/289/controller.go?raw", "/deep/290/definition.go?raw", "/deep/291/definition.go?raw", "/deep/292/definition.go?raw", "/deep/293/registry.go?raw", "/deep/294/registry.go?raw", "/deep/295/registry.go?raw", "/deep/296/registry.go?raw", "/deep/297/binding.go?raw", "/deep/298/registry.go?raw", "/deep/299/binding.go?raw", "/deep/300/definition.go?raw", "/deep/301/binding.go?raw", "/deep/302/registry.go?raw", "/deep/303/tools.go?raw", "/deep/304/sdk_presets.go?raw", "/deep/305/sdk_presets.go?raw", "/deep/306/reference.go?raw", "/deep/307/reference.go?raw", "/deep/308/reference.go?raw", "/deep/309/spec.go?raw", "/deep/310/spec.go?raw", "/deep/311/spec.go?raw", "/deep/312/source.go?raw", "/deep/313/source.go?raw", "/deep/314/source.go?raw", "/deep/315/source.go?raw", "/deep/316/versions.go?raw", "/deep/317/versions.go?raw", "/deep/318/versions.go?raw", "/deep/319/builds.go?raw", "/deep/320/builds.go?raw", "/deep/321/builds.go?raw", "/deep/322/listing.go?raw", "/deep/323/inventory.go?raw", "/deep/324/inventory.go?raw", "/deep/325/switch.go?raw", "/deep/326/compatibility.go?raw", "/deep/327/range.go?raw", "/deep/328/compatibility.go?raw", "/deep/329/compatibility.go?raw", "/deep/330/compatibility.go?raw", "/deep/331/compatibility.go?raw", "/deep/332/manager.go?raw", "/deep/333/manager.go?raw", "/deep/334/manager.go?raw", "/deep/335/manager.go?raw", "/deep/336/sdk_plugins.go?raw", "/deep/337/sdk_plugins.go?raw", "/deep/338/package_lookup.go?raw", "/deep/339/package_lookup.go?raw", "/deep/340/package_runner.go?raw", "/deep/341/package_runner.go?raw", "/deep/342/package_verify.go?raw", "/deep/343/package_verify.go?raw", "/deep/344/package_verify.go?raw", "/deep/345/package_verify.go?raw", "/deep/346/package_control.go?raw", "/deep/347/package_control.go?raw", "/deep/348/package_update.go?raw", "/deep/349/package_install.go?raw", "/deep/350/sdk_plugin_tool.go?raw", "/deep/351/tool.go?raw", "/deep/352/tool.go?raw", "/deep/353/sdk_plugin_tool.go?raw", "/deep/354/tool_result.go?raw", "/deep/355/sdk_plugin_tool.go?raw", "/deep/356/hot.go?raw", "/deep/357/files.go?raw", "/deep/358/files.go?raw", "/deep/359/watch.go?raw", "/deep/360/watch.go?raw", "/deep/361/queue.go?raw", "/deep/362/graph.go?raw", "/deep/363/graph.go?raw", "/deep/364/graph.go?raw", "/deep/365/graph.go?raw", "/deep/366/files.go?raw", "/deep/367/hot.go?raw", "/deep/368/hot.go?raw", "/deep/369/source_reload.go?raw", "/deep/370/source_reload.go?raw", "/deep/371/source_reload.go?raw", "/deep/372/args.go?raw", "/deep/373/args.go?raw", "/deep/374/args.go?raw", "/deep/375/args.go?raw", "/deep/376/policy.go?raw", "/deep/377/sdk_directory.go?raw", "/deep/378/tools.go?raw", "/deep/379/headless.go?raw", "/deep/380/projection.go?raw", "/deep/381/projection.go?raw", "/deep/382/bound.go?raw", "/deep/383/projection.go?raw", "/deep/384/projection.go?raw", "/deep/385/bound.go?raw", "/deep/386/bound.go?raw", "/deep/387/bound.go?raw", "/deep/388/projection.go?raw", "/deep/389/headless.go?raw", "/deep/33/sdk_directory.go?raw", "/deep/34/sdk_recover.go?raw", "/deep/35/sdk_recover.go?raw", "/deep/36/sdk_files.go?raw", "/deep/37/sdk_tools.go?raw", "/deep/38/sdk_native_timeline.go?raw", "/deep/39/sdk_approval.go?raw", "/deep/40/sdk_approval.go?raw", "/deep/41/sdk_approval.go?raw", "/deep/42/sdk_turn_hooks.go?raw", "/deep/43/sdk_turn_hooks.go?raw", "/deep/44/sdk_turn_hooks.go?raw", "/deep/45/files.go?raw", "/deep/46/files.go?raw", "/deep/47/render.go?raw", "/deep/48/sdk_instructions.go?raw", "/deep/49/compose.go?raw", "/deep/50/sdk_instructions.go?raw", "/deep/51/definition.go?raw", "/deep/52/registry.go?raw", "/deep/53/definition.go?raw", "/deep/54/registry.go?raw", "/deep/55/content.go?raw", "/deep/56/sdk_skills.go?raw", "/deep/57/args.go?raw", "/deep/58/process.go?raw", "/deep/59/render.go?raw", "/deep/60/glob.go?raw", "/deep/61/render.go?raw", "/deep/62/sdk_session.go?raw", "/deep/63/store.go?raw", "/deep/64/cleanup.go?raw", "/deep/65/retain.go?raw", "/deep/66/retain.go?raw", "/deep/67/retain.go?raw", "/deep/68/sdk_spill.go?raw", "/deep/69/list.go?raw", "/deep/70/schedule.go?raw", "/deep/71/schedule.go?raw", "/deep/72/repeat.go?raw", "/deep/73/repeat.go?raw", "/deep/74/sdk_progress.go?raw", "/book/22-roster.md",
		"/deep/390/args.go?raw",
		"/deep/391/args.go?raw",
		"/deep/392/profile.go?raw",
		"/deep/393/profile.go?raw",
		"/deep/394/profile.go?raw",
		"/deep/395/layers.go?raw",
		"/deep/396/layers.go?raw",
		"/deep/397/layers.go?raw",
		"/deep/398/dump.go?raw",
		"/deep/399/dump.go?raw",
		"/deep/400/schema.go?raw",
		"/deep/401/include.go?raw",
		"/deep/402/schema.go?raw",
		"/deep/403/schema.go?raw",
		"/deep/404/schema.go?raw",
		"/deep/405/launch.go?raw",
		"/deep/406/plugin.go?raw",
		"/deep/407/plugin.go?raw",
		"/deep/408/plugin.go?raw",
		"/deep/409/plugin.go?raw",
		"/deep/410/package_cli.go?raw",
		"/deep/411/package_cli.go?raw",
		"/deep/412/package_cli.go?raw",
		"/deep/413/package_runner.go?raw",
		"/deep/414/installation.go?raw",
		"/deep/415/package_cli.go?raw",
		"/deep/416/package_cli.go?raw",
		"/deep/417/package_cli.go?raw",
		"/deep/418/runtime.go?raw",
		"/deep/419/layers.go?raw",
		"/deep/420/runtime.go?raw",
		"/deep/421/runtime.go?raw",
		"/deep/422/runtime.go?raw",
		"/deep/423/sdk_files.go?raw",
		"/deep/424/sdk_files.go?raw",
		"/deep/425/tools.go?raw",
		"/deep/426/host.go?raw",
		"/deep/427/host.go?raw",
		"/deep/428/tools.go?raw",
		"/deep/429/tools.go?raw",
		"/deep/430/host.go?raw",
		"/deep/431/tools.go?raw",
		"/deep/432/tools.go?raw",
		"/deep/433/session.go?raw",
		"/deep/434/session.go?raw",
		"/deep/435/session.go?raw",
		"/deep/436/session.go?raw",
		"/deep/437/session.go?raw",
		"/deep/438/model.go?raw",
		"/deep/439/mcp.go?raw",
		"/deep/440/server.go?raw",
		"/deep/441/sdk_acp.go?raw",
		"/deep/442/server.go?raw",
		"/deep/443/rows.go?raw",
		"/deep/444/rows.go?raw",
		"/deep/445/sdk_clock.go?raw",
		"/deep/446/sdk_clock.go?raw",
		"/deep/447/configs.go?raw",
		"/deep/448/inspect.go?raw",
		"/deep/449/inspect.go?raw",
		"/deep/450/sdk_present.go?raw",
		"/deep/22/sdk_control.go?raw", "/deep/23/sdk_control.go?raw", "/deep/24/sdk_message.go?raw", "/deep/25/sdk_control.go?raw",
		"/deep/12/tool_batch.go?raw", "/deep/21/sdk_session.go?raw",
		"/go/cmd/dsh/deep21_test.go?raw", "/examples/spawn.patch.yml?raw",
		"/tests/fixtures/turn.json?raw", "/go/harness/deep04_test.go?raw",
		"/index.json",
	} {
		w := request(url)
		if w.Code != 200 && !(url == "/" && w.Code == 302) {
			t.Fatalf("%s: %d", url, w.Code)
		}
	}
	for _, url := range []string{"/../.env", "/.git/config", "/go/_work/01_ask.go?raw", "/go/_demo/01_ask.go?raw", "/go/_cart/quote.go?raw", "/go/_solo04/01_ask.go", "/go/_prove04/proof_test.go?raw", "/go/go.sum", "/go/_deep12/tool_batch.go", "/deep/07/tool_batch.go", "/tests/fixtures/other.json", "/go/internal/schedule/testdata/other.json", "/licenses/private.txt", "/draft.md"} {
		if request(url).Code != 404 {
			t.Fatalf("not an allowed file: %s", url)
		}
	}
	if !strings.Contains(request("/start/01_ask.go?raw").Body.String(), "// TODO ") || strings.Contains(request("/go/learn/01_ask.go?raw").Body.String(), "// TODO ") {
		t.Fatal("differentiate starter and solution")
	}
	for _, p := range r.Pages {
		w := request(p.URL)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "</html>") {
			t.Fatalf("render %s", p.URL)
		}
		if p.Number != "" && (!strings.Contains(w.Body.String(), "841f76d3c51966375ebed9b25512ebce4ac02079") || len(p.Headings) < 3) {
			t.Fatal(p.URL)
		}
	}
	var parts []fragment
	if json.Unmarshal(r.Index, &parts) != nil || len(parts) < 200 {
		t.Fatalf("search index %d", len(parts))
	}
	for _, part := range parts {
		path, anchor, _ := strings.Cut(part.URL, "#")
		if p := r.Pages[path]; p == nil || (anchor != "" && !strings.Contains(string(p.Body), `id="`+anchor+`"`)) {
			t.Fatalf("search anchor %s", part.URL)
		}
	}
	t.Logf("pages %d, source files %d, searchable sections %d", len(r.Pages), len(r.Sources), len(parts))
	for _, tc := range []struct {
		query, end string
		count      int
	}{
		{"report", "catalog:ok | total:21", 8}, {"report&qty=8", "catalog:ok | total:56", 8},
		{"denied", "catalog:ok | tool_denied", 8}, {"invalid", "catalog:ok | invalid_arguments", 8}, {"hello", "echo: hello", 3},
		{"batch", "ABC", 10}, {"repair", "verified: return q * 7", 12}, {"gate", "repair incomplete", 9}, {"loop", "round_limit", 6},
		{"fork&cut=4", "forked", 11}, {"fork&cut=5", "forked", 11},
		{"tree", "父回合 2 · 待交付 0", 8}, {"tree&result=missing", "ErrTreeIncomplete", 6},
		{"tree&result=partial", "ErrTreeFailed", 8}, {"tree&result=mismatch", "ErrTreeMismatch", 8},
	} {
		w := request("/api/trace?case=" + tc.query)
		var data replay
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Events) != tc.count {
			t.Errorf("%s returned %d events", tc.query, len(data.Events))
			continue
		}
		last := data.Events[tc.count-1]
		if last.Text != tc.end && string(last.Code) != tc.end {
			t.Errorf("unexpected %s ending", tc.query)
		}
		if tc.query == "report" && len(data.Events[6].Roles) != 4 {
			t.Error("missing second request roles")
		}
	}
	for _, query := range []string{"custom", "report&qty=-1", "publish&mode=../../other", "preview&mode=arbitrary", "report&qty=99999999", "fork&cut=8", "fork&cut=x", "tree&result=bad", "roster&mode=sibling", "wake&mode=bad", "followup&mode=bad", "interrupt&mode=bad"} {
		if request("/api/trace?case="+query).Code != http.StatusBadRequest {
			t.Error("unsafe sample accepted")
		}
	}
}

// Markdown link validation on disk cannot tell whether the reader actually
// offers the linked page, code file, pinned fixture, or image.
func TestPublishedLinks(t *testing.T) {
	r, err := newReader(os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	inlineStyle := regexp.MustCompile(`<[[:alpha:]][^>]*\sstyle=`)
	links := regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	for _, page := range r.Pages {
		if inlineStyle.MatchString(string(page.Body)) {
			t.Errorf("%s emits inline styles that the reader blocks", page.URL)
		}
		from := &url.URL{Path: page.URL}
		for _, m := range links.FindAllStringSubmatch(string(page.Body), -1) {
			dest, err := from.Parse(html.UnescapeString(m[1]))
			if err != nil {
				t.Fatal(err)
			}
			if dest.Host != "" || dest.IsAbs() {
				continue
			}
			linked := r.Pages[dest.Path]
			_, file := r.Sources[dest.Path]
			_, static := r.static[dest.Path]
			if linked == nil && !file && !static {
				t.Errorf("%s has no reader target for %s", page.URL, dest.Path)
			}
			if linked != nil && dest.Fragment != "" && !strings.Contains(string(linked.Body), `id="`+dest.Fragment+`"`) {
				t.Errorf("%s missing heading %s", dest.Path, dest.Fragment)
			}
		}
	}
}

func TestReadingGuideKeepsChapterContext(t *testing.T) {
	r, err := newReader(os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	// The exact same upstream symbol can teach a different lesson on a
	// different page. Verify what the browser receives, including the cart.
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/notes.json", nil))
	var notes map[string]map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &notes); err != nil {
		t.Fatal(err)
	}
	for _, doc := range r.Pages {
		if doc.Example == "" {
			continue
		}
		for symbol, original := range doc.Original {
			if notes[doc.URL][original+"@"+symbol] == "" {
				t.Errorf("missing guide for %s in %s", symbol, doc.URL)
			}
		}
	}
	for _, tc := range []struct {
		first, second int
		symbol        string
	}{
		{5, 17, "projectToolSchema"}, {6, 21, "tool_use_id"}, {8, 9, "deriveMessages"},
		{16, 21, "runtime-context"}, {20, 21, "senderSessionId"},
	} {
		a, b := r.Chapters[tc.first], r.Chapters[tc.second]
		key := a.Original[tc.symbol] + "@" + tc.symbol
		if a.Original[tc.symbol] != b.Original[tc.symbol] ||
			notes[a.URL][key] == "" || notes[b.URL][key] == "" || notes[a.URL][key] == notes[b.URL][key] {
			t.Errorf("shared symbol %s lost one chapter's explanation", tc.symbol)
		}
	}
}

func TestEveryStepHasSources(t *testing.T) {
	r, err := newReader(os.DirFS("../../.."))
	if err != nil {
		t.Fatal(err)
	}
	queries := []string{"roster&mode=draining", "wake&mode=timeout", "wake&mode=cancel", "followup&mode=changed", "followup&mode=active", "interrupt&mode=sibling",
		"page&mode=small", "page&mode=none", "literal&mode=ambiguous", "literal&mode=all", "publish&mode=broken", "publish&mode=conflict", "observe&mode=fresh", "observe&mode=unseen", "match&mode=tail", "match&mode=trim", "preview&mode=bad", "commit&mode=first", "commit&mode=ok",
		"relay&mode=fail",
		"reclaim&mode=one", "reclaim&mode=again",
		"prefix&mode=claim", "prefix&mode=start", "prefix&mode=done", "prefix&mode=bad",
		"teamflag&mode=resume", "teamflag&mode=off", "teamflag&mode=seed", "teamflag&mode=legacy", "claim&mode=reread", "claim&mode=blocked", "claim&mode=single", "blockers&mode=diamond", "blockers&mode=self", "blockers&mode=clear", "scopes&mode=prefix", "scopes&mode=reverse", "scopes&mode=done", "taskpage&mode=second", "taskpage&mode=exact", "taskpage&mode=past", "shared&mode=lost", "shared&mode=down", "jobslot&mode=direct", "jobslot&mode=peer", "jobslot&mode=track", "jobslot&mode=offline", "handoff&mode=stop", "handoff&mode=cancel", "handoff&mode=exited", "jobtail&mode=once", "jobtail&mode=rune", "jobtail&mode=fit", "jobcursor&mode=first", "jobcursor&mode=done", "jobcursor&mode=steer", "jobnotice&mode=wake", "jobnotice&mode=over", "jobnotice&mode=short", "jobnotice&mode=quiet", "jobreopen&mode=start", "jobreopen&mode=finish", "jobreopen&mode=pending", "toolclock&mode=caller", "toolclock&mode=off", "toolclock&mode=cleaning", "toolclock&mode=quick", "ticks&mode=end", "ticks&mode=early", "ticks&mode=none", "burst&mode=both", "burst&mode=first", "burst&mode=end", "rpcpair&mode=notice", "rpcpair&mode=duplicate", "rpcpair&mode=late", "mcpcursor&mode=repeat", "mcpcursor&mode=broken", "mcpcursor&mode=cap", "mcpcursor&mode=changed", "toolname&mode=under", "toolname&mode=plain", "toolname&mode=long", "mcpload&mode=mixed", "mcpload&mode=twice", "mcpload&mode=old", "mcpload&mode=empty", "blobview&mode=nested", "blobview&mode=plain", "blobview&mode=other", "mcpschema&mode=valid", "mcpschema&mode=missing", "mcpschema&mode=business", "mcpschema&mode=rpc", "mcpschema&mode=free", "mcpstream&mode=notice", "mcpstream&mode=other", "mcpstream&mode=eof", "reconnect&mode=lost", "reconnect&mode=resource", "reconnect&mode=gone", "reconnect&mode=again", "reconnect&mode=cancel", "webroute&mode=preferred", "webroute&mode=missing", "webroute&mode=none", "webroute&mode=many", "webhop&mode=scheme", "webhop&mode=port", "webhop&mode=foreign", "webhop&mode=exhausted", "textcap&mode=whole", "textcap&mode=exact", "textcap&mode=one", "webvisible&mode=open", "webvisible&mode=root", "webvisible&mode=script", "queries&mode=limit", "queries&mode=empty", "queries&mode=distinct", "rankmix&mode=first", "rankmix&mode=repeat", "rankmix&mode=solo", "rankmix&mode=small", "webquote&mode=half", "webquote&mode=empty", "webquote&mode=full", "webslot&mode=border", "webslot&mode=send", "webslot&mode=abort", "webslot&mode=late", "firstprompt&mode=pinned", "firstprompt&mode=notice", "firstprompt&mode=zero", "shorttitle&mode=space", "shorttitle&mode=tiny", "shorttitle&mode=words", "titleframe&mode=over", "titleframe&mode=raw", "titleframe&mode=quoted", "titleanswer&mode=inside", "titleanswer&mode=tool", "titleanswer&mode=partial", "titleanswer&mode=blank", "logscope&mode=grant", "logscope&mode=port", "logscope&mode=path", "logscope&mode=star", "logbatch&mode=edge", "logbatch&mode=none", "logbatch&mode=full", "logack&mode=other", "logack&mode=before", "logack&mode=empty", "packages&mode=versions", "packages&mode=off", "packages&mode=only", "depth&mode=two", "depth&mode=zero", "depth&mode=managed", "agentpath&mode=right", "agentpath&mode=direct", "agentpath&mode=more", "treeslot&mode=busy", "treeslot&mode=cold", "treeslot&mode=released", "preorder&mode=missing", "preorder&mode=cycle", "preorder&mode=orphan", "stopbranch&mode=prefix", "stopbranch&mode=lead", "stopbranch&mode=self", "forkowner&mode=first", "forkowner&mode=resume", "forkowner&mode=twice", "forkowner&mode=nested", "twosources&mode=clash", "twosources&mode=disk", "readtail&mode=declared", "readtail&mode=active", "familytrace&mode=absent", "familytrace&mode=loop", "surfaceorder&mode=reverse", "surfaceorder&mode=skip", "causechain&mode=summary", "causechain&mode=untouched", "extracttext&mode=call", "extracttext&mode=none", "querycost&mode=within", "querycost&mode=large", "querycost&mode=edge", "mirrorindex&mode=change", "mirrorindex&mode=same", "mirrorindex&mode=gone", "hitwindow&mode=tail", "hitwindow&mode=two", "bestmatch&mode=now", "bestmatch&mode=tie", "pagebound&mode=edit", "pagebound&mode=wrong", "shellscope&mode=fresh", "shellenv&mode=empty", "readyproof&mode=send", "readyproof&mode=echo", "readyproof&mode=child", "readyproof&mode=ready", "shellquote&mode=multi", "shellquote&mode=literal", "shellquote&mode=double", "shellfooter&mode=split", "shellfooter&mode=pass", "shellfooter&mode=fail", "shellresult&mode=fail", "shellresult&mode=time", "slashline&mode=wide", "slashline&mode=prefix", "cmdscope&mode=other", "cmdscope&mode=rename", "cmdscope&mode=exact", "queryroute&mode=extra", "queryroute&mode=permission", "queryroute&mode=feedback", "cmdpair&mode=early", "cmdpair&mode=open", "feedback&mode=form", "feedback&mode=category", "feedback&mode=body", "cmdreceipt&mode=wait", "cmdreceipt&mode=done", "cmdreceipt&mode=fail", "viewblocks&mode=call", "viewblocks&mode=text", "toolpairs&mode=partial", "toolpairs&mode=next", "mdfence&mode=inside", "mdfence&mode=split", "argorder&mode=leading", "argorder&mode=plain", "exporthead&mode=head", "exporthead&mode=bad", "exporthead&mode=absent", "exporthead&mode=error", "rawprefix&mode=full", "rawprefix&mode=bad", "exporttree&mode=subs", "exporttree&mode=side", "assetkey&mode=file", "assetkey&mode=invalid", "zipfinish&mode=missing", "zipfinish&mode=damaged", "zipfinish&mode=cancel", "ptcroot&mode=native", "ptcroot&mode=double", "ptcroot&mode=missing", "ptctype&mode=line", "ptctype&mode=custom", "ptccopy&mode=copy", "ptccopy&mode=both", "ptcretain&mode=after", "ptcretain&mode=zero", "ptcfreeze&mode=original", "ptcfreeze&mode=bad", "ptclimit&mode=short", "ptclimit&mode=spent", "ptclimit&mode=cap", "ptcready&mode=ready", "ptcready&mode=one", "ptcvalue&mode=failed", "ptcvalue&mode=text", "ptcbytes&mode=more", "ptcbytes&mode=breakline", "ptcbytes&mode=none", "ptcimage&mode=merge", "ptcimage&mode=two", "ptcstop&mode=timeout", "ptcstop&mode=fresh", "ptcstop&mode=errorcase", "ptcreplay&mode=pending", "ptcreplay&mode=wrong", "ptcreplay&mode=repeat", "flowinput&mode=empty", "flowinput&mode=wrong", "flowinput&mode=omitted", "flowmeta&mode=gap", "flowmeta&mode=plan", "flowmeta&mode=single", "flowreturn&mode=none", "flowreturn&mode=fault", "flowreturn&mode=stop", "flowclip&mode=head", "flowclip&mode=short", "flowclip&mode=half", "flowslots&mode=one", "flowslots&mode=many", "flowslots&mode=manual", "flowquota&mode=full", "flowquota&mode=two", "flowlane&mode=slow", "flowlane&mode=both", "flowshape&mode=typo", "flowshape&mode=wrong", "flowunion&mode=whole", "flowunion&mode=none", "flowroute&mode=inherit", "flowroute&mode=empty", "flowcommit&mode=first", "flowcommit&mode=reject", "flowguard&mode=invalid", "flowguard&mode=empty", "flowjob&mode=other", "flowjob&mode=returned", "flowonce&mode=poll", "flowonce&mode=missed", "watchoffset&mode=boundary", "watchoffset&mode=end", "watchtail&mode=edge", "watchtail&mode=smaller", "watchbudget&mode=partial", "watchbudget&mode=done", "watchscope&mode=other", "watchscope&mode=public", "watchscope&mode=all", "watchevent&mode=repeat", "watchevent&mode=missing", "watchremove&mode=stopping", "watchremove&mode=foreign", "watchremove&mode=killed", "storename&mode=digit", "storename&mode=path", "storeowner&mode=busy", "storeowner&mode=fail", "storecommit&mode=full", "storecommit&mode=retry", "storestamp&mode=compatible", "storestamp&mode=gap", "storestamp&mode=future", "storeseed&mode=empty", "storeseed&mode=slot", "storeseed&mode=bad", "storebad&mode=cut", "storebad&mode=type", "storebad&mode=strict", "storebatch&mode=missing", "storebatch&mode=single", "storeundo&mode=undo", "storeundo&mode=unknown", "storeclose&mode=retry", "storeclose&mode=failed", "storeclose&mode=empty", "rowstamp&mode=missing", "rowstamp&mode=negative", "sameborn&mode=reset", "sameborn&mode=side", "sameborn&mode=move", "publiccut&mode=price", "publiccut&mode=none", "oldcaption&mode=current", "oldcaption&mode=future", "oldcaption&mode=foreign", "overlap&mode=changed", "overlap&mode=empty", "rowresume&mode=gap", "rowresume&mode=future", "poisonrow&mode=title", "poisonrow&mode=price", "lastseed&mode=resume", "lastseed&mode=one", "resumemark&mode=again", "resumemark&mode=repair", "retrybill&mode=retry", "retrybill&mode=later", "sectionstate&mode=retire", "sectionstate&mode=reset", "cacheclock&mode=limit", "cacheclock&mode=end", "cacheclock&mode=late", "slotname&mode=ref", "slotname&mode=extra", "wirevalue&mode=inner", "wirevalue&mode=nothing", "wirevalue&mode=wide", "payorder&mode=account", "payorder&mode=key", "payorder&mode=filter", "targetsite&mode=alternate", "targetsite&mode=named", "authpick&mode=broken", "authpick&mode=ready", "authpick&mode=none", "recordcopy&mode=add", "recordcopy&mode=remove", "flowowner&mode=unknown", "flowowner&mode=busy", "flowowner&mode=missing", "authcommit&mode=stop", "authcommit&mode=old", "authcommit&mode=inflight", "authproof&mode=previous", "authproof&mode=deleted", "authproof&mode=cancel", "shellnames&mode=named", "shellnames&mode=lower", "serviceorigin&mode=closed", "serviceorigin&mode=local", "serviceorigin&mode=path", "returnport&mode=omitted", "returnport&mode=ipv6", "fieldscope&mode=extra", "fieldscope&mode=extraeq", "replylayers&mode=broken", "replylayers&mode=expire", "replylayers&mode=early", "onebrowser&mode=writing", "onebrowser&mode=failed", "smallerclock&mode=remote", "smallerclock&mode=spent", "browserpath&mode=other", "browserpath&mode=rewrite", "browserpath&mode=wrong", "callbackgate&mode=again", "callbackgate&mode=duplicate", "callbackgate&mode=wrong", "devicecycle&mode=present", "devicecycle&mode=broken", "profileonce&mode=alternate", "profileonce&mode=email", "profileonce&mode=empty", "exactwallet&mode=tiny", "exactwallet&mode=invalid", "exactwallet&mode=unsupported", "noticeroute&mode=dismiss", "noticeroute&mode=external", "grantturn&mode=newer", "grantturn&mode=changed", "watchpriority&mode=quiet", "watchpriority&mode=identity", "revokebackoff&mode=retry", "revokebackoff&mode=stop", "hostsession&mode=overridden", "hostsession&mode=old", "hostsession&mode=target", "listingpath&mode=port", "listingpath&mode=invalid", "firstrow&mode=repeat", "firstrow&mode=empty", "modelinputs&mode=text", "modelinputs&mode=speech", "modelinputs&mode=unknown", "clientgate&mode=upgrade", "clientgate&mode=unknown", "clientgate&mode=builtin", "modellabel&mode=long", "modellabel&mode=hidden", "modellayer&mode=plain", "modellayer&mode=small", "modeloverride&mode=conflict", "modeloverride&mode=fixed", "offered&mode=omit", "offered&mode=blocked", "offered&mode=passthrough", "listscope&mode=changed", "listscope&mode=host", "listscope&mode=out", "listwait&mode=hit", "listwait&mode=stale", "listwait&mode=logout", "latecatalog&mode=offline", "latecatalog&mode=newer", "accountoptions&mode=noage", "accountoptions&mode=zerowait", "accountoptions&mode=fraction", "accountsend&mode=upgrade", "accountsend&mode=loggedout", "accountsend&mode=foreign", "modelpicker&mode=defaults", "modelpicker&mode=none", "fileowner&mode=key", "fileowner&mode=epoch", "fileowner&mode=variant", "toolroute&mode=push", "toolroute&mode=base", "accountfailure&mode=rejected", "accountfailure&mode=gone", "accountfailure&mode=busy", "signouttask&mode=other", "signouttask&mode=idle", "catalogentry&mode=blank", "catalogentry&mode=mixed", "catalogentry&mode=double", "replacecatalog&mode=empty", "replacecatalog&mode=replace", "followlisting&mode=other", "followlisting&mode=order", "followlisting&mode=suffix", "absentkey&mode=spaces", "absentkey&mode=split", "absentkey&mode=valid", "catalogoffer&mode=offline", "catalogoffer&mode=clear", "catalogoffer&mode=available", "modellimit&mode=model", "modellimit&mode=same", "modellimit&mode=higher", "disabledroute&mode=on", "disabledroute&mode=retry", "disabledroute&mode=normal", "catalogwindow&mode=window", "catalogwindow&mode=unknown", "defaultmarker&mode=picked", "defaultmarker&mode=switched", "patchorder&mode=empty", "patchorder&mode=omit", "editaddress&mode=one", "editaddress&mode=three", "editaddress&mode=blank", "inherited&mode=base", "inherited&mode=other", "literalpatch&mode=plain", "literalpatch&mode=reject", "resetpatch&mode=disabled", "resetpatch&mode=insert", "ownentry&mode=inherited", "ownentry&mode=missing", "lockowner&mode=alive", "lockowner&mode=partial", "lockowner&mode=self", "lockrelease&mode=once", "lockrelease&mode=both", "patchguard&mode=overlay", "patchguard&mode=conflict", "reactivate&mode=recover", "reactivate&mode=changed", "reactivate&mode=broken", "savedefault&mode=off", "savedefault&mode=empty", "saveticket&mode=last", "saveticket&mode=all", "saveticket&mode=ok", "picker&mode=empty", "picker&mode=both", "loginmodel&mode=api", "loginmodel&mode=saved", "loginmodel&mode=none", "choiceroute&mode=other", "choiceroute&mode=retired", "choiceroute&mode=implicit", "nextadapter&mode=next", "nextadapter&mode=last", "choicereplay&mode=recorded", "choicereplay&mode=fresh", "choicereplay&mode=empty", "answerroute&mode=attempt", "answerroute&mode=fallback", "answerroute&mode=partial", "livefields&mode=all", "livefields&mode=none", "formlayers&mode=empty", "formlayers&mode=fallback", "formdefaults&mode=field", "formdefaults&mode=plain", "secretslots&mode=missing", "secretslots&mode=different", "formmerge&mode=replace", "formmerge&mode=empty", "slotindex&mode=alias", "slotindex&mode=nested", "slotindex&mode=first", "resetfield&mode=array", "resetfield&mode=absent", "coldfields&mode=remove", "coldfields&mode=other", "formcheck&mode=valid", "formcheck&mode=missing", "autopage&mode=release", "autopage&mode=duplicate", "formversion&mode=page", "formversion&mode=returning", "formversion&mode=same", "staleform&mode=refresh", "staleform&mode=another", "legacyform&mode=windows", "legacyform&mode=ui", "legacyform&mode=again", "formremote&mode=invalid", "formremote&mode=disposed", "formremote&mode=save", "presetshape&mode=outer", "presetshape&mode=valid", "presetstate&mode=condition", "presetstate&mode=child", "presetstate&mode=open", "presetlabel&mode=custom", "presetlabel&mode=unknown", "presetorder&mode=tie", "presetorder&mode=missing", "presetorder&mode=both", "presetchoice&mode=personal", "presetchoice&mode=gone", "presetchoice&mode=none", "presetservice&mode=shared", "presetservice&mode=duplicate", "presetready&mode=cycle", "presetready&mode=missing", "presetlease&mode=missing", "presetlease&mode=broken", "presetretire&mode=active", "presetretire&mode=busy", "presetretire&mode=again", "presetchild&mode=root", "presetchild&mode=lost", "presetevent&mode=noise", "presetevent&mode=one", "presetswitch&mode=same", "presetswitch&mode=started", "presetswitch&mode=unsaved", "presetview&mode=leaf", "presetview&mode=unknown", "presettools&mode=none", "presettools&mode=extra", "presettools&mode=duplicate", "presetprompt&mode=fork", "presetprompt&mode=all", "presetprompt&mode=provider", "presetresume&mode=header", "presetresume&mode=old", "presetresume&mode=bad", "pluginmention&mode=plain", "pluginmention&mode=inside", "pluginrefs&mode=echo", "pluginrefs&mode=rename", "pluginrecall&mode=exact", "pluginrecall&mode=small", "pluginaddress&mode=bare", "pluginaddress&mode=empty", "pluginorigin&mode=path", "pluginorigin&mode=short", "plugindep&mode=alias", "plugindep&mode=version", "registryurl&mode=full", "registryurl&mode=file", "registryplan&mode=mirror", "registryplan&mode=primary", "installfault&mode=missing", "installfault&mode=mixed", "installfault&mode=dns", "registryblame&mode=origin", "registryblame&mode=hash", "nextrelease&mode=pre", "nextrelease&mode=same", "updateorigin&mode=alias", "updateorigin&mode=protected", "officialtarget&mode=source", "officialtarget&mode=missing", "officialtarget&mode=two", "blockedbuild&mode=wild", "blockedbuild&mode=plain", "pendingbuild&mode=repeat", "pendingbuild&mode=known", "builddecision&mode=fresh", "builddecision&mode=one", "bundlecatalog&mode=stale", "bundlecatalog&mode=shipped", "bundlerows&mode=repeat", "bundlerows&mode=owned", "patchaddress&mode=dup", "patchaddress&mode=protect", "patchaddress&mode=other", "togglepatch&mode=keep", "togglepatch&mode=new", "togglepatch&mode=same", "hostplatform&mode=linux", "hostplatform&mode=direct", "releasewindow&mode=stable", "releasewindow&mode=old", "pluginengine&mode=peers", "pluginengine&mode=other", "exactpair&mode=floating", "exactpair&mode=short", "policyhealth&mode=valid", "policyhealth&mode=broken", "grantversion&mode=wrong", "grantversion&mode=remove", "grantversion&mode=risk", "selectbundle&mode=on", "selectbundle&mode=core", "selectbundle&mode=new", "applychange&mode=before", "applychange&mode=cold", "applychange&mode=hot", "stopprofile&mode=used", "stopprofile&mode=free", "operationname&mode=local", "operationname&mode=bad", "pluginrequest&mode=missing", "pluginrequest&mode=closed", "pluginrequest&mode=on", "pluginround&mode=history", "pluginround&mode=fresh", "lookupanswer&mode=array", "lookupanswer&mode=empty", "versionqueue&mode=one", "versionqueue&mode=all", "outputtail&mode=trim", "outputtail&mode=tiny", "runrecord&mode=invalid", "runrecord&mode=clear", "runrecord&mode=none", "lockbackup&mode=empty", "lockbackup&mode=same", "installedid&mode=retry", "installedid&mode=ambiguous", "confirmrelease&mode=mismatch", "confirmrelease&mode=missing", "treefix&mode=new", "treefix&mode=empty", "commitpoint&mode=ready", "commitpoint&mode=bad", "cancelreceipt&mode=done", "cancelreceipt&mode=late", "cancelreceipt&mode=gone", "restoreversion&mode=early", "restoreversion&mode=cold", "packagecounter&mode=disabled", "packagecounter&mode=failed", "checkaccess&mode=next", "checkaccess&mode=cancel", "checkaccess&mode=full", "pluginpage&mode=tail", "pluginpage&mode=far", "pluginpage&mode=bad", "toolview&mode=bundle", "toolview&mode=nested", "twoerrors&mode=unknown", "twoerrors&mode=valid", "nextaction&mode=override", "nextaction&mode=space", "nextaction&mode=unknown", "storedesk&mode=bundle", "storedesk&mode=new", "storedesk&mode=reopen", "stocklive&mode=same", "stocklive&mode=upgrade", "stocklive&mode=start", "filemark&mode=replace", "filemark&mode=missing", "filemark&mode=edge", "filemark&mode=old", "keepsample&mode=pending", "keepsample&mode=late", "keepsample&mode=early", "watchroot&mode=alias", "watchroot&mode=blocked", "onechange&mode=apart", "onechange&mode=close", "reloadqueue&mode=nested", "reloadqueue&mode=cancel", "reloadqueue&mode=close", "importwalk&mode=loop", "importwalk&mode=diamond", "fiberowner&mode=missing", "fiberowner&mode=cycle", "fiberowner&mode=own", "holdmodule&mode=foreign", "holdmodule&mode=safe", "updatecycle&mode=blocked", "updatecycle&mode=sibling", "manifestwalk&mode=limit", "manifestwalk&mode=side", "mappedmove&mode=inplace", "mappedmove&mode=drop", "profilestamp&mode=failed", "profilestamp&mode=manual", "profilestamp&mode=change", "preparesource&mode=fail", "preparesource&mode=late", "swapattempt&mode=first", "swapattempt&mode=third", "swapattempt&mode=ok", "recoverbatch&mode=failed", "recoverbatch&mode=first", "oneshot&mode=profile", "oneshot&mode=other", "jsonflag&mode=literal", "jsonflag&mode=value", "taskwords&mode=mixed", "taskwords&mode=none", "taskpipe&mode=direct", "taskpipe&mode=blank", "policytext&mode=read", "policytext&mode=ask", "freshcontext&mode=ask", "freshcontext&mode=child", "grantroot&mode=prefix", "grantroot&mode=jump", "adopt&mode=foreign", "adopt&mode=preset", "adopt&mode=child", "runwindow&mode=old", "runwindow&mode=none", "livedelta&mode=closed", "livedelta&mode=lf", "callinput&mode=none", "callinput&mode=overflow", "callinput&mode=bad", "answertext&mode=empty", "answertext&mode=tool", "retrytotal&mode=missing", "retrytotal&mode=zero", "utf8budget&mode=full", "utf8budget&mode=tiny", "boundtree&mode=deep", "boundtree&mode=ok", "linebudget&mode=scalar", "linebudget&mode=kind", "runexit&mode=partial", "runexit&mode=missing", "startupfail&mode=missing", "startupfail&mode=other", "worker&mode=blind", "worker&mode=limited", "worker&mode=fresh",
		"argprefix&mode=value", "argprefix&mode=empty",
		"dumpchoice&mode=mix", "dumpchoice&mode=overlay", "dumpchoice&mode=app",
		"profileleaf&mode=escape", "profileleaf&mode=reserved",
		"bundleorder&mode=order", "bundleorder&mode=copy", "bundleorder&mode=retire",
		"swapback&mode=winner", "swapback&mode=both", "swapback&mode=done",
		"layerread&mode=required", "layerread&mode=empty", "layerread&mode=invalid",
		"layerstack&mode=zero", "layerstack&mode=base", "layerstack&mode=repeat",
		"pluginurl&mode=assert", "pluginurl&mode=package",
		"changeset&mode=undo", "changeset&mode=back",
		"originruns&mode=last", "originruns&mode=empty",
		"pathdefault&mode=office", "pathdefault&mode=data",
		"filestack&mode=cycle", "filestack&mode=absent",
		"configref&mode=absent", "configref&mode=unknown",
		"dormant&mode=off", "dormant&mode=force", "dormant&mode=expr",
		"patchscope&mode=old", "patchscope&mode=insert",
		"schemaexit&mode=warn", "schemaexit&mode=partial",
		"plugintail&mode=again", "plugintail&mode=late",
		"versionargs&mode=twice", "versionargs&mode=revoke", "versionargs&mode=missing",
		"manageinit&mode=shipped", "manageinit&mode=broken",
		"versionreply&mode=old", "versionreply&mode=revoke", "versionreply&mode=broken",
		"localarg&mode=link", "localarg&mode=flag",
		"installspecs&mode=why", "installspecs&mode=empty", "installspecs&mode=filter",
		"precheck&mode=unknown", "precheck&mode=exempt",
		"livetail&mode=long", "livetail&mode=quiet",
		"hostlookup&mode=absent", "hostlookup&mode=bundle",
		"layerselect&mode=order", "layerselect&mode=remove",
		"activateall&mode=unsupported", "activateall&mode=same", "activateall&mode=disk",
		"installend&mode=badrepair", "installend&mode=platform", "installend&mode=child", "installend&mode=ok",
		"appshape&mode=sdk", "appshape&mode=reverse", "appshape&mode=mixed",
		"wholelayer&mode=fixed", "wholelayer&mode=missing",
		"bootdata&mode=expression", "bootdata&mode=insert", "bootdata&mode=bool",
		"slotdelta&mode=late", "slotdelta&mode=mismatch", "slotdelta&mode=reset",
		"fixedhome&mode=packed", "fixedhome&mode=other", "fixedhome&mode=codec",
		"flagrow&mode=replace", "flagrow&mode=open",
		"mountedfiles&mode=empty", "mountedfiles&mode=closed", "mountedfiles&mode=read",
		"missingwrite&mode=removed", "missingwrite&mode=replaced", "missingwrite&mode=active",
		"listingid&mode=same", "listingid&mode=lost", "listingid&mode=late",
		"loadmemory&mode=offline", "loadmemory&mode=empty", "loadmemory&mode=returning",
		"liveclass&mode=safe", "liveclass&mode=unsafe", "liveclass&mode=panic",
		"secondlook&mode=late", "secondlook&mode=deny", "secondlook&mode=allow",
		"inflight&mode=before", "inflight&mode=fresh", "inflight&mode=failed",
		"rootpath&mode=missing", "rootpath&mode=direct", "rootpath&mode=both",
		"errorticket&mode=program", "errorticket&mode=many",
		"acphello&mode=both", "acphello&mode=absent", "acphello&mode=unknown",
		"acpdir&mode=other", "acpdir&mode=moved", "acpdir&mode=missing",
		"acpkey&mode=spaces", "acpkey&mode=large", "acpkey&mode=empty",
		"acppage&mode=next", "acppage&mode=busy", "acppage&mode=tail",
		"acpblocks&mode=inline", "acpblocks&mode=unsupported", "acpblocks&mode=disabled",
		"acpchoice&mode=invalid", "acpchoice&mode=custom", "acpchoice&mode=orphan",
		"acpmount&mode=relative", "acpmount&mode=repeat", "acpmount&mode=legacy",
		"acpreply&mode=unknown", "acpreply&mode=late", "acpreply&mode=cancel",
		"acpfeed&mode=failed", "acpfeed&mode=thought", "acpfeed&mode=other",
		"acpdrain&mode=idle", "acpdrain&mode=error",
		"appsection&mode=nojob", "appsection&mode=backend", "appsection&mode=card",
		"appskills&mode=quiet", "appskills&mode=plugins", "appskills&mode=office",
		"apptime&mode=turn", "apptime&mode=restart", "apptime&mode=again",
		"appzone&mode=mixed", "appzone&mode=early", "appzone&mode=back",
		"appschema&mode=inactive", "appschema&mode=other", "appschema&mode=beyond",
		"apptypes&mode=direct", "apptypes&mode=similar", "apptypes&mode=again",
		"appinspect&mode=method", "appinspect&mode=input", "appinspect&mode=target", "appinspect&mode=ok",
		"apppresent&mode=missing", "apppresent&mode=link", "apppresent&mode=cancel",
		"outcome&mode=proposed", "outcome&mode=finished",
		"lease&mode=dead", "lease&mode=broken",
		"cart", "cart&verdict=extra", "cart&verdict=wrong", "cart&verdict=guess", "loop", "hello", "report&qty=101", "denied&qty=4", "window&budget=0", "window&budget=7", "fork&cut=0", "fork&cut=2", "fork&cut=5", "fork&cut=7"}
	for _, name := range chapterCases {
		queries = append(queries, name)
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			q, err := url.ParseQuery("case=" + query)
			if err != nil {
				t.Fatal(err)
			}
			demo, err := r.run(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			if len(demo.Events) == 0 {
				t.Fatal("no steps")
			}
			for _, ev := range demo.Events {
				raw, _ := json.Marshal(ev)
				var p struct {
					Chapter, Original, Symbol, File string
					Line                            int
				}
				if err = json.Unmarshal(raw, &p); err != nil {
					t.Fatal(err)
				}
				if p.Symbol == "" || !pinnedSource(p.Original) {
					t.Fatalf("%s needs a reference from a chapter", ev.Type)
				}
				if note := r.Pages["/book/reading.md"].Notes[p.Chapter][p.Original+"@"+p.Symbol]; len([]rune(note)) < 20 {
					t.Fatalf("missing reading guide for %s", p.Symbol)
				}
				contents := strings.Split(string(r.Sources[p.File]), "\n")
				if len(contents) < p.Line || p.Line < 1 || strings.TrimSpace(contents[p.Line-1]) == "" {
					t.Fatalf("%s needs an executable line of Go", ev.Type)
				}
			}
		})
	}
}
