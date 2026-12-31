package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode"

	"dsh-lesson/harness"
	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/jobs"
	"dsh-lesson/internal/mcp"
	"dsh-lesson/internal/project"
	"dsh-lesson/internal/ptc"
	"dsh-lesson/internal/pwsh"
	"dsh-lesson/internal/search"
	"dsh-lesson/internal/team"
	"dsh-lesson/internal/workflow"
)

const sdkHarnessIdentity = "harness:identity"
const sdkPersonaSection = "deployment:persona-prefix"
const sdkGoalSection = "tool:goal"
const sdkChildSection = "tool:subagent"
const sdkDefaultPersona = "You are a helpful software engineer assistant."
const sdkPersonaRemove = "The earlier instructions from " + sdkPersonaSection + " no longer apply."

var sdkSystemSectionNames = []string{sdkHarnessIdentity, sdkPersonaSection, sdkPlanPolicy, sdkPlanStatus, "team:policy", "tools:ptc-only", "context:file-reference", "tool:bash", "tool:pwsh", "tool:read", "tool:write", "tool:edit", "tool:apply_patch", "tool:glob", "tool:grep", "tool:jobs", "tool:web_search", "tool:web_fetch", sdkGoalSection, "tool:schedule", "tool:workflow", sdkChildSection, "ui:deliverable-file-references"}
var sdkSystemSectionOrder = map[string]int{sdkHarnessIdentity: -1000, sdkPersonaSection: 0, sdkPlanPolicy: 500, sdkPlanStatus: 501, "team:policy": 600, "tools:ptc-only": 800, "context:file-reference": 900, "tool:schedule": 2500, "ui:deliverable-file-references": 9000, "tools:sdk": 5000, "tool:bash": 1000, "tool:pwsh": 1010, "tool:read": 1100, "tool:write": 1200, "tool:edit": 1300, "tool:apply_patch": 1350, "tool:glob": 1400, "tool:grep": 1500, "tool:jobs": 1600, "tool:web_search": 2000, "tool:web_fetch": 2100, sdkGoalSection: 2400, sdkChildSection: 2800, "tool:workflow": 2600, "tool:structured_output": 9900}

func sdkSystemReplacement(name string) string {
	return "The following replaces the earlier instructions from " + name + "."
}

type sdkSystemSection struct {
	Name         string `json:"name"`
	Order        int    `json:"order"`
	State        string `json:"state"`
	ContentIndex int    `json:"contentIndex"`
	NoticeIndex  []int  `json:"noticeIndex,omitempty"`
}

type sdkSystemSource struct {
	Kind     string             `json:"kind"`
	Sections []sdkSystemSection `json:"sections"`
	Reset    bool               `json:"reset,omitempty"`
}

type sdkSystemMessage struct {
	ID      string          `json:"id"`
	Role    string          `json:"role"`
	Content []sdkBlock      `json:"content"`
	Source  sdkSystemSource `json:"source"`
}

type sdkSystemData struct {
	sdkStepBoundary
	Message sdkSystemMessage `json:"message"`
}

type sdkSystemState struct {
	recorded             bool
	sections             map[string]string
	rebuild              bool
	protectedHeadMissing bool
}

type sdkSystemIntent struct {
	message sdkSystemMessage
	target  int
}

func (intent sdkSystemIntent) withReplacement(event sdkEvent) sdkEvent {
	if intent.target != 0 {
		event.SurfaceOp = sdkReplace{Op: "replace", Start: intent.target, End: intent.target}
		event.SourceEventSeqs = []int{intent.target}
	}
	return event
}

func sdkSystemSections(goals sdkGoalConfig) map[string]string {
	persona, configured := os.LookupEnv("DSH_SYSTEM_PROMPT")
	if !configured {
		persona = sdkDefaultPersona
	}
	sections := map[string]string{sdkPersonaSection: trimSystemText(persona)}
	if goals.tools {
		sections[sdkGoalSection] = sdkGoalGuidance(goals.blockedAfter)
	}
	return sections
}

func trimSystemText(text string) string {
	// The original SDK uses JavaScript String.trim for prompt contributions.
	return strings.TrimFunc(text, func(r rune) bool {
		return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r))
	})
}

func hasSystemEvents(rows []sdkEventRow) bool {
	for _, row := range rows {
		for _, event := range row.events() {
			if event.Type == "system/message" {
				return true
			}
		}
	}
	return false
}

func nativeSystemHeadMissing(rows []sdkEventRow) bool {
	for _, row := range rows {
		for _, event := range row.events() {
			if event.SurfaceOp == "append" {
				return event.Type != "system/message"
			}
		}
	}
	return false
}

func sectionPriority(name string) int {
	if mcp.Section(name) {
		return 3100
	}
	if order, known := sdkSystemSectionOrder[name]; known {
		return order
	}
	return 2600
}
func newSystemMessage(texts, notices map[string]string, reset bool) (sdkSystemMessage, error) {
	id, err := newSDKMessageID()
	message := sdkSystemMessage{ID: id, Role: "system", Content: []sdkBlock{},
		Source: sdkSystemSource{Kind: "system-prompt", Sections: []sdkSystemSection{}, Reset: reset}}
	var extra []string
	for key := range texts {
		if _, known := sdkSystemSectionOrder[key]; mcp.Section(key) || !known && strings.HasPrefix(key, "tool:") {
			extra = append(extra, key)
		}
	}
	slices.Sort(extra)
	names := slices.Concat(sdkSystemSectionNames, extra, []string{"tools:sdk", "tool:structured_output"})
	slices.SortStableFunc(names, func(a, b string) int { return sectionPriority(a) - sectionPriority(b) })
	for _, name := range names {
		text, ok := texts[name]
		if !ok {
			continue
		}
		order := sectionPriority(name)
		section := sdkSystemSection{Name: name, Order: order, State: "active"}
		if notice := notices[name]; notice != "" {
			section.NoticeIndex = []int{len(message.Content)}
			message.Content = append(message.Content, sdkBlock{Type: "text", Text: &notice})
		}
		section.ContentIndex = len(message.Content)
		message.Content = append(message.Content, sdkBlock{Type: "text", Text: &text})
		message.Source.Sections = append(message.Source.Sections, section)
	}
	return message, err
}

func (state *sdkSystemState) commit(message sdkSystemMessage) {
	state.recorded = true
	if message.Source.Sections == nil {
		state.sections = nil
		state.rebuild = true
		return
	}
	if message.Source.Reset {
		state.sections = nil
		state.rebuild = false
	}
	for _, section := range message.Source.Sections {
		if state.sections == nil {
			state.sections = make(map[string]string)
		}
		state.sections[section.Name] = *message.Content[section.ContentIndex].Text
	}
}

func (s *sdkSession) systemIntentsLocked(plan sdkPlanView) ([]sdkSystemIntent, error) {
	state := s.system
	if state.protectedHeadMissing {
		return nil, nil
	}
	active := maps.Clone(s.runtime.systemSections)
	if s.runtime.application == "acp" || s.runtime.application == "sdk" {
		active[sdkHarnessIdentity] = "You are an AI agent powered by DeepSeek Harness."
		active[sdkPersonaSection] = "You are a coding agent powered by the " + s.activeContext().Model + " model."
	}
	if s.runtime.application == "sdk" {
		maps.Copy(active, s.runtime.desktop.disabled.Sections(appspec.Stock().Sections))
	}
	maps.Copy(active, s.runtime.web.Sections())
	if s.runtime.workflow.Enabled && s.timeline.native && os.Getenv("DSH_PROFILE") != "status-only" {
		active["tool:"+s.runtime.workflow.Name] = s.runtime.workflow.Policy()
		if s.structuredMember() != nil {
			active["tool:structured_output"] = workflow.StructuredPolicy
		}
	}
	if s.programsEnabled() {
		bindings := s.boundRegistry()
		if s.runtime.plan.section != "" && plan.entered && s.hasPresetTool("exit_plan_mode") {
			bindings = bindings.WithTool(s.planReviewTool()).InNameOrder()
		}
		active["tools:ptc-only"] = ptc.Only
		active["tools:sdk"] = ptc.SDK(bindings.Definitions())
	}
	if s.runtime.mcp != nil {
		maps.Copy(active, s.runtime.mcp.Sections())
	}
	if cfg := s.runtime.fileConfig; cfg != nil && os.Getenv("DSH_PROFILE") != "status-only" {
		if cfg.Read {
			active["tool:read"] = "Use the read tool — not shell commands like cat, sed, head, or tail — to inspect text files. Use offset and limit to read a line range or continue a large file."
		}
		if cfg.Write {
			suffix := ""
			if cfg.Edit {
				suffix = " and prefer edit for targeted changes"
			}
			active["tool:write"] = "Read an existing file before overwriting it with write" + suffix + "."
		}
		if cfg.ApplyPatch {
			active["tool:apply_patch"] = project.PatchGuidance
		}
		if cfg.Edit {
			active["tool:edit"] = "Read a file before editing it unless you just created or edited it in this session."
		}
	}
	if s.runtime.search != nil && os.Getenv("DSH_PROFILE") != "status-only" {
		active["tool:glob"] = search.GlobGuidance
		active["tool:grep"] = search.GrepGuidance
	}
	if s.child == nil && sdkBashAvailable && os.Getenv("DSH_PROFILE") != "status-only" {
		if s.runtime.commands.Independent {
			if s.runtime.commands.Power {
				active["tool:pwsh"] = pwsh.Policy
			} else {
				active["tool:bash"] = jobs.BashPolicy
			}
		}
		if s.runtime.commands.Controls {
			active["tool:jobs"] = jobs.JobsPolicy
		}
	}
	if s.teamToolsEnabled() {
		active["team:policy"] = team.Policy
	}
	if (s.runtime.childOptions.spawn || s.runtime.childOptions.fork) && s.timeline.native && os.Getenv("DSH_PROFILE") != "status-only" {
		active[sdkChildSection] = s.runtime.childOptions.guidance()
	}
	if plan.entered && s.runtime.plan.section != "" {
		active[sdkPlanPolicy] = trimSystemText("The following instructions apply only while plan mode is active.\n\n" + s.runtime.plan.section)
		active[sdkPlanStatus] = sdkPlanInactive
		if plan.active {
			active[sdkPlanStatus] = sdkPlanActive
		}
	}
	s.applyPreset(active)
	if _, seen := state.sections[sdkPersonaSection]; !seen && active[sdkPersonaSection] == "" {
		delete(active, sdkPersonaSection)
	}
	if state.rebuild {
		surface, err := s.readSurfaceLocked()
		if err != nil {
			return nil, err
		}
		var head int
		var intents []sdkSystemIntent
		for _, node := range surface.nodes {
			if node.message.Role != "system" {
				continue
			}
			if head == 0 {
				head = node.seq
			} else if len(node.message.UserBlocks) != 0 {
				empty, err := newSystemMessage(nil, nil, false)
				if err != nil {
					return nil, err
				}
				intents = append(intents, sdkSystemIntent{empty, node.seq})
			}
		}
		reset, err := newSystemMessage(active, nil, true)
		return append(intents, sdkSystemIntent{reset, head}), err
	}
	changes, notices := map[string]string{}, map[string]string{}
	for name, text := range active {
		previous, seen := state.sections[name]
		if seen && previous == text {
			continue
		}
		changes[name] = text
		if seen && name != sdkPlanStatus {
			notice := sdkSystemReplacement(name)
			if text == "" {
				notice = sdkPersonaRemove
			}
			notices[name] = notice
		}
	}
	if state.recorded && len(changes) == 0 {
		return nil, nil
	}
	message, err := newSystemMessage(changes, notices, false)
	return []sdkSystemIntent{{message: message}}, err
}

func readSystemEvent(event sdkEvent) (sdkSystemData, harness.Message, error) {
	var data sdkSystemData
	corrupt := harness.Code("session_corrupt")
	decoder := json.NewDecoder(bytes.NewReader(event.Data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&data) != nil || data.Turn < 1 || data.Step < 1 ||
		data.Message.Role != "system" || data.Message.ID == "" ||
		data.Message.Source.Kind != "system-prompt" || data.Message.Content == nil {
		return data, harness.Message{}, corrupt
	}
	legacy := data.Message.Source.Sections == nil
	if !legacy && !sdkUserID.MatchString(data.Message.ID) {
		return data, harness.Message{}, corrupt
	}
	for _, block := range data.Message.Content {
		if block.Type != "text" || block.Text == nil || block.Attachment != nil || !legacy && trimSystemText(*block.Text) != *block.Text {
			return data, harness.Message{}, corrupt
		}
	}
	message := data.Message.modelMessage(event.Seq)
	if legacy {
		var raw struct {
			Message struct {
				Source map[string]json.RawMessage
			}
		}
		if json.Unmarshal(event.Data, &raw) != nil || raw.Message.Source["sections"] != nil {
			return data, harness.Message{}, corrupt
		}
		return data, message, nil
	}
	index, previousOrder := 0, -1001
	previousName := ""
	for _, section := range data.Message.Source.Sections {
		order, known := sdkSystemSectionOrder[section.Name]
		if mcp.Section(section.Name) {
			order, known = 3100, true
		} else if !known && workflow.ValidSection(section.Name) {
			order, known = 2600, true
		}
		if !known || section.Order != order || order < previousOrder || (order == previousOrder && (order != 3100 || section.Name <= previousName)) || section.State != "active" {
			return data, harness.Message{}, corrupt
		}
		if section.NoticeIndex != nil {
			if data.Message.Source.Reset || !slices.Equal(section.NoticeIndex, []int{index}) || index >= len(data.Message.Content) {
				return data, harness.Message{}, corrupt
			}
			notice := *data.Message.Content[index].Text
			if notice != sdkSystemReplacement(section.Name) && (section.Name != sdkPersonaSection || notice != sdkPersonaRemove) {
				return data, harness.Message{}, corrupt
			}
			index++
		}
		if section.ContentIndex != index || index >= len(data.Message.Content) || section.Name != sdkPersonaSection && *data.Message.Content[index].Text == "" {
			return data, harness.Message{}, corrupt
		}
		index++
		previousOrder, previousName = order, section.Name
	}
	if index != len(data.Message.Content) {
		return data, harness.Message{}, corrupt
	}
	return data, message, nil
}

func (message sdkSystemMessage) modelMessage(seq int) harness.Message {
	result := harness.Message{Role: "system", SystemSeq: seq}
	var nonempty []string
	for _, block := range message.Content {
		if block.Text != nil {
			result.UserBlocks = append(result.UserBlocks, *block.Text)
			if *block.Text != "" {
				nonempty = append(nonempty, *block.Text)
			}
		}
	}
	result.Content = strings.Join(nonempty, "\n\n")
	return result
}

func (surface *sdkSurface) applySystem(event sdkEvent) error {
	data, message, err := readSystemEvent(event)
	if err != nil {
		return err
	}
	corrupt := harness.Code("session_corrupt")
	tokens, err := sdkSurfaceMessageTokens(event)
	if err != nil {
		return err
	}
	node := sdkSurfaceNode{seq: event.Seq, afterRevision: surface.afterRevision, message: message, structuralTokens: tokens}
	if event.SurfaceOp == "append" {
		if len(event.SourceEventSeqs) != 0 {
			return corrupt
		}
		surface.nodes = append(surface.nodes, node)
	} else {
		replace, ok := event.SurfaceOp.(map[string]any)
		if !ok || len(event.SourceEventSeqs) != 1 || replace["op"] != "replace" || !surface.system.rebuild {
			return corrupt
		}
		target := event.SourceEventSeqs[0]
		index := slices.IndexFunc(surface.nodes, func(node sdkSurfaceNode) bool {
			return node.seq == target && node.message.Role == "system"
		})
		if index < 0 || replace["startSeq"] != float64(target) || replace["endSeq"] != float64(target) {
			return corrupt
		}
		node.afterRevision = surface.nodes[index].afterRevision
		surface.nodes[index] = node
	}
	surface.system.commit(data.Message)
	return nil
}
