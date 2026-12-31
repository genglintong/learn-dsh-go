package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"dsh-lesson/internal/account"
	"dsh-lesson/internal/credentials"
	"dsh-lesson/internal/discovery"
)

type messagesDeepSeek struct {
	observe           func(map[string]any)
	account           *account.Provider
	official          *discovery.Official
	credentialFailure string
	authHeader        string
	policy            *discovery.Model
	extensions        func(string) MessagesExtensions
	endpoint          string
	model             string
	key               string
	sessionID         string
	client            *http.Client
	images            ImageStore
	imagePolicy       *RequestImagePolicy
	imageBudget       imageRequestBudget
	uploadIndex       providerUploadIndex
	fileQuota         *fileQuotaRecovery
	controls          GenerationControls
	toolHistory       *ToolHistory
	retainStream      bool
}

func (d *messagesDeepSeek) historyPolicy() discovery.Model {
	if d.policy != nil && d.policy.ID == d.model {
		return *d.policy
	}
	if d.model == "deepseek-flash" {
		return discovery.Model{SystemPromptUpdate: "in-history", ToolUpdate: "addition-only"}
	}
	return discovery.Model{}
}

type GenerationControls struct {
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
	MaxTokens       int64  `json:"maxTokens,omitempty"`
}

// MessagesExtensions are prepared afresh on each HTTP attempt.
type MessagesExtensions struct {
	Log, Packages any
	Parent        string
	Accept        func()
}

func BindMessagesExtensions(model Model, prepare func(string) MessagesExtensions) Model {
	if d, ok := model.(*messagesDeepSeek); ok {
		bound := *d
		bound.extensions = prepare
		return &bound
	}
	return model
}

// BindMessagesStream attaches a read-only observer to this model invocation.
// Auxiliary summaries, title generation and child sessions use their own model.
func BindMessagesStream(model Model, observe func(map[string]any)) Model {
	if adapter, ok := model.(*messagesDeepSeek); ok && observe != nil {
		bound := *adapter
		bound.observe = observe
		return &bound
	}
	return model
}

// BindMessagesModel changes the selected deployment for one activation.
// HTTP transport, provider credentials and attachment ownership stay local.
func BindMessagesModel(model Model, name string, policy *RequestImagePolicy) Model {
	if adapter, ok := model.(*messagesDeepSeek); ok {
		selected := *adapter
		selected.model, selected.imagePolicy = name, policy
		return &selected
	}
	return model
}

// BindMessagesControls takes a per-session copy, leaving shared adapter state alone.
func BindMessagesControls(model Model, controls GenerationControls) Model {
	if adapter, ok := model.(*messagesDeepSeek); ok {
		selected := *adapter
		selected.controls = controls
		return &selected
	}
	return model
}

func BindMessagesToolHistory(model Model, history ToolHistory) Model {
	if adapter, ok := model.(*messagesDeepSeek); ok {
		selected := *adapter
		selected.toolHistory = &history
		return &selected
	}
	return model
}

func BindMessagesSessionID(model Model, id string) Model {
	if adapter, ok := model.(*messagesDeepSeek); ok {
		selected := *adapter
		selected.sessionID = id
		return &selected
	}
	return model
}

// NewSDKMessagesDeepSeek adds local attachments and durable attempt data.
func NewSDKMessagesDeepSeek(base, model, key string, images ImageStore, imagePolicy *RequestImagePolicy, fileQuotaCleanupBatch int, filesHome string) (Model, error) {
	if fileQuotaCleanupBatch < 0 || fileQuotaCleanupBatch > 1000 {
		return nil, Code("invalid_config")
	}
	return sdkMessages(base, model, key, "", nil, images, imagePolicy, fileQuotaCleanupBatch, filesHome)
}

// NewSDKOfficialMessages keeps the route open even when authentication
// failed. The attempt records a fixed failure code before any Files or model IO.
func NewSDKOfficialMessages(base, model, key, failure string, provider *discovery.Official, images ImageStore, policy *RequestImagePolicy, batch int, filesHome string) (Model, error) {
	if failure != "" && failure != credentials.MissingCredential && failure != credentials.InvalidCredential || batch < 0 || batch > 1000 {
		return nil, Code("invalid_config")
	}
	m, err := sdkMessages(base, model, key, failure, nil, images, policy, batch, filesHome)
	if err != nil {
		return nil, err
	}
	m.official = provider
	return m, nil
}

func NewSDKAccountMessages(account *account.Provider, model string, images ImageStore, imagePolicy *RequestImagePolicy, fileQuotaCleanupBatch int, filesHome string) (Model, error) {
	if account == nil || fileQuotaCleanupBatch < 0 || fileQuotaCleanupBatch > 1000 {
		return nil, Code("invalid_config")
	}
	return sdkMessages(account.BaseURL(), model, "", "", account, images, imagePolicy, fileQuotaCleanupBatch, filesHome)
}
func sdkMessages(base, model, key, failure string, account *account.Provider, images ImageStore, imagePolicy *RequestImagePolicy, fileQuotaCleanupBatch int, filesHome string) (*messagesDeepSeek, error) {
	d, err := messagesDeployment(base, model, key, failure, account)
	if err != nil {
		return nil, err
	}
	d.images = images
	if account == nil {
		d.uploadIndex = newProviderUploadIndex(filesHome, strings.TrimSuffix(d.endpoint, "/messages"), d.key)
	} else {
		d.uploadIndex.home = filesHome
	}
	d.imageBudget, err = readImageRequestBudget()
	if err != nil {
		return nil, err
	}
	d.imagePolicy = imagePolicy
	if fileQuotaCleanupBatch > 0 {
		d.fileQuota = &fileQuotaRecovery{batch: fileQuotaCleanupBatch}
	}
	d.retainStream = true
	return d, nil
}

// NewMessagesDeepSeek connects the course models to DeepSeek's Messages API.
func NewMessagesDeepSeek(base, model, key string) (Model, error) {
	d, err := newMessagesDeepSeek(base, model, key)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func newMessagesDeepSeek(base, model, key string) (*messagesDeepSeek, error) {
	return messagesDeployment(base, model, key, "", nil)
}
func messagesDeployment(base, model, key, failure string, provider *account.Provider) (*messagesDeepSeek, error) {
	if base == "" {
		base = "https://api.deepseek.com/anthropic"
	}
	parsed, err := url.Parse(base)
	key = strings.TrimSpace(key)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.ForceQuery || strings.Contains(base, "#") || strings.TrimSpace(model) == "" || provider == nil && key == "" && failure == "" ||
		strings.IndexFunc(key, func(r rune) bool { return r <= ' ' || r == 127 }) >= 0 {
		return nil, Code("invalid_config")
	}
	host := parsed.Hostname()
	local := host == "127.0.0.1" || host == "localhost" || host == "::1"
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && local) {
		return nil, Code("invalid_config")
	}
	endpoint := strings.TrimRight(parsed.String(), "/")
	if !strings.HasSuffix(strings.TrimRight(parsed.EscapedPath(), "/"), "/v1") {
		endpoint += "/v1"
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return &messagesDeepSeek{account: provider, credentialFailure: failure, authHeader: "x-api-key", endpoint: endpoint + "/messages", model: model, key: key, client: client}, nil
}

type messagesPayload struct {
	Log          any                   `json:"dsh_session_log,omitempty"`
	Packages     any                   `json:"dsh_plugin_packages,omitempty"`
	Model        string                `json:"model"`
	System       string                `json:"system,omitempty"`
	Messages     []messagesPayloadTurn `json:"messages"`
	Tools        []messagesTool        `json:"tools,omitempty"`
	Stream       bool                  `json:"stream"`
	MaxTokens    int64                 `json:"max_tokens"`
	Thinking     map[string]string     `json:"thinking"`
	OutputConfig map[string]string     `json:"output_config,omitempty"`
}

type messagesTool struct {
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	InputSchema  map[string]any `json:"input_schema"`
	DeferLoading bool           `json:"defer_loading,omitempty"`
}

type messagesPayloadTurn struct {
	Role    string                 `json:"role"`
	Content []messagesPayloadBlock `json:"content"`
}

type messagesPayloadBlock struct {
	Type      string                  `json:"type"`
	Text      *string                 `json:"text,omitempty"`
	Thinking  *string                 `json:"thinking,omitempty"`
	Signature *string                 `json:"signature,omitempty"`
	ID        string                  `json:"id,omitempty"`
	Name      string                  `json:"name,omitempty"`
	Input     json.RawMessage         `json:"input,omitempty"`
	ToolUseID string                  `json:"tool_use_id,omitempty"`
	Content   *[]messagesPayloadBlock `json:"content,omitempty"`
	IsError   *bool                   `json:"is_error,omitempty"`
	Source    *messagesImageSource    `json:"source,omitempty"`
	Tool      *messagesToolReference  `json:"tool,omitempty"`
}

type messagesToolReference struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

type messagesImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"`
	Data      string `json:"data,omitempty"`
	FileID    string `json:"file_id,omitempty"`
}

func (d *messagesDeepSeek) Complete(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	tokens := d.controls.MaxTokens
	if tokens == 0 {
		tokens = 4096
	}
	return d.complete(ctx, messages, tools, tokens, 20*time.Second, false)
}

// GenerateTitle keeps auxiliary calls independent of the main turn and its tool history.
func GenerateTitle(ctx context.Context, model Model, session, system, input string, tokens int, timeout time.Duration) (Message, error) {
	d, ok := BindMessagesSessionID(model, session).(*messagesDeepSeek)
	if !ok {
		return Message{}, Code("unsupported_provider")
	}
	return d.complete(ctx, []Message{{Role: "system", Content: system}, {Role: "user", Content: input}}, nil, int64(tokens), timeout, false)
}

const CompactionMaxTokens = 65536
const messagesToolChangesBeta = "mid-conversation-tool-changes-2026-07-01"

// Summarize uses the same Messages adapter with the standalone compaction cap.
func (d *messagesDeepSeek) Summarize(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	return d.complete(ctx, messages, tools, CompactionMaxTokens, 120*time.Second, true)
}

func (d *messagesDeepSeek) complete(ctx context.Context, messages []Message, tools []ToolDefinition, maxTokens int64, timeout time.Duration, summary bool) (Message, error) {
	if d.account != nil {
		return d.accountRequest(ctx, messages, tools, maxTokens, timeout, summary)
	}
	if d.credentialFailure != "" {
		return accountFailure(ctx, d.credentialFailure)
	}
	if d.official != nil {
		catalog, _, err := d.official.Catalog(ctx)
		if err != nil {
			return accountFailure(ctx, "provider_transport")
		}
		if refusal := catalog.Refusal(d.model); refusal != "" {
			return accountFailure(ctx, refusal)
		}
		selected := *d
		policy := catalog.Find(d.model)
		selected.policy = &policy
		d = &selected
	}
	messages, tools = projectMessageTools(d.historyPolicy().ToolUpdate, messages, tools, d.toolHistory)
	images, err := d.prepareImages(ctx, messages)
	if err != nil {
		var budget ImageOffloadRequired
		if errors.As(err, &budget) {
			return (&messagesResponse{}).failed(err, ctx, ctx)
		}
		if errors.Is(err, Code("attachment_missing")) || errors.Is(err, Code("attachment_corrupt")) || errors.Is(err, Code("attachment_io")) {
			return (&messagesResponse{}).failed(messagesTransportFailure(ctx, ctx), ctx, ctx)
		}
		return Message{}, err
	}
	payload := messagesPayload{
		Model: d.model, Stream: true, MaxTokens: maxTokens,
		Thinking: map[string]string{"type": "disabled"},
	}
	if effort := d.controls.ReasoningEffort; effort != "" && effort != "off" {
		payload.Thinking["type"] = "enabled"
		payload.OutputConfig = map[string]string{"effort": effort}
	}
	for _, tool := range tools {
		payload.Tools = append(payload.Tools, messagesTool{tool.Function.Name, tool.Function.Description, tool.Function.Parameters, tool.DeferLoading})
	}
	for attempt := 0; ; attempt++ {
		files := d.resolveProviderFiles(ctx, images.unique)
		if ctx.Err() != nil {
			return Message{}, Code("provider_transport")
		}
		if len(files) == 0 {
			if err := d.imageBudget.required(images.inlineLengths, true); err != nil {
				return (&messagesResponse{}).failed(err, ctx, ctx)
			}
		}
		payload.Messages, err = d.messagesHistory(messages, images.byID, files, &payload.System)
		if err != nil {
			return Message{}, err
		}
		answer, detail, err := d.requestMessages(ctx, payload, len(files) > 0, timeout, summary)
		stale, invalidateErr := d.invalidateStaleFiles(ctx, files, images.byID, detail)
		if invalidateErr != nil {
			if ctx.Err() != nil {
				return Message{}, Code("provider_transport")
			}
			return Message{}, err
		}
		if !stale || attempt > 0 {
			return answer, err
		}
	}
}

func (d *messagesDeepSeek) requestMessages(ctx context.Context, payload messagesPayload, usingFiles bool, timeout time.Duration, summary bool) (Message, string, error) {
	var ext MessagesExtensions
	if d.extensions != nil {
		ext = d.extensions(d.endpoint)
		payload.Log, payload.Packages = ext.Log, ext.Packages
	}
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return Message{}, "", Code("invalid_model_request")
	}
	body := bytes.TrimSuffix(raw.Bytes(), []byte("\n"))
	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, "", Code("invalid_config")
	}
	req.Header.Set(d.authHeader, d.key)
	if ext.Parent != "" {
		req.Header.Set("X-DeepSeek-Harness-Session-Type", "subagent")
		req.Header.Set("X-DeepSeek-Harness-Subagent-Parent-Session-Id", ext.Parent)
	}
	req.Header.Set("Anthropic-Version", "2023-06-01")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if d.sessionID != "" {
		// Match fetch's ByteString conversion and HTTP whitespace normalization.
		// net/http would otherwise send UTF-8 and reject surrounding CR/LF.
		var value strings.Builder
		for _, char := range strings.Trim(d.sessionID, "\t\n\r ") {
			if char > 255 {
				_, failure := (&messagesResponse{}).failed(messagesTransportFailure(ctx, caller), ctx, caller)
				return Message{}, "", failure
			}
			value.WriteByte(byte(char))
		}
		req.Header.Set("X-DeepSeek-Harness-Session-Id", value.String())
	}
	if summary {
		req.Header.Set("X-DeepSeek-Harness-Compact", "1")
	}
	var betas []string
	if usingFiles {
		betas = append(betas, messagesFilesBeta)
	}
	if slices.ContainsFunc(payload.Messages, func(turn messagesPayloadTurn) bool {
		return slices.ContainsFunc(turn.Content, func(block messagesPayloadBlock) bool {
			return block.Type == "tool_addition" || block.Type == "tool_removal"
		})
	}) {
		betas = append(betas, messagesToolChangesBeta)
	}
	if len(betas) > 0 {
		req.Header.Set("Anthropic-Beta", strings.Join(betas, ","))
	}
	resp, err := d.client.Do(req)
	if err != nil {
		if d.retainStream {
			_, failure := (&messagesResponse{}).failed(messagesTransportFailure(ctx, caller), ctx, caller)
			return Message{}, "", failure
		}
		return Message{}, "", Code("provider_transport")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if !d.retainStream {
			return Message{}, "", Code("provider_http")
		}
		fields := readMessagesProviderError(resp.Body)
		_, failure := (&messagesResponse{}).failed(messagesProviderFailure(fields, resp.StatusCode, resp.Header.Get("Retry-After")), ctx, caller)
		return Message{}, fields.detail(), failure
	}
	// A 2xx response acknowledges the request even if the following stream fails.
	if ext.Accept != nil {
		ext.Accept()
	}
	result, err := readMessagesAssistant(resp.Body, d.model, ctx, caller, d.observe)
	if !d.retainStream {
		result.Stream = nil
		if failure, ok := err.(*AssistantStreamFailure); ok {
			err = failure.Cause
			if provider, ok := err.(*ProviderError); ok {
				switch provider.Code {
				case "STREAM_CLOSED", "TRANSPORT", "SERVER", "EMPTY_RESPONSE", "AUTH", "INVALID_REQUEST", "RATE_LIMIT", "QUOTA", "CONTEXT_WINDOW_EXCEEDED":
					err = Code("provider_stream")
				case "TIMEOUT":
					err = Code("provider_transport")
				}
			}
		}
	}
	if err == nil {
		result.ReplayModel = d.model
	}
	return result, "", err
}

func (d *messagesDeepSeek) messagesHistory(messages []Message, images map[string]requestImage, files map[string]string, system *string) ([]messagesPayloadTurn, error) {
	history := make([]messagesPayloadTurn, 0, len(messages))
	var systemTexts []string
	var updates []messagesPayloadTurn
	flushSystem := func() error {
		if len(updates) == 0 {
			return nil
		}
		if len(history) == 0 || history[len(history)-1].Role != "user" {
			return Code("invalid_model_request")
		}
		history = append(history, updates...)
		updates = nil
		return nil
	}
	var imageStore ImageStore
	imageRootResolved := false
	for _, message := range messages {
		if message.SDKUnsupportedContent != "" {
			return nil, &ProviderError{Code: "UNSUPPORTED_CONTENT", Detail: "DeepSeek Messages cannot represent " + message.SDKUnsupportedContent}
		}
		role := message.Role
		if role == "developer" && message.Developer != nil {
			var content []messagesPayloadBlock
			for _, change := range message.Developer.Changes {
				kind := "tool_addition"
				if change.Type == "tool-removal" {
					kind = "tool_removal"
				}
				content = append(content, messagesPayloadBlock{Type: kind, Tool: &messagesToolReference{Type: "tool_reference", Name: change.ToolName}})
			}
			if len(content) > 0 {
				updates = append(updates, messagesPayloadTurn{Role: "system", Content: content})
			}
			continue
		}
		if role == "system" {
			if text := message.Content; text != "" {
				if d.historyPolicy().SystemPromptUpdate == "in-history" && len(history) > 0 {
					updates = append(updates, messagesPayloadTurn{Role: "system", Content: []messagesPayloadBlock{{Type: "text", Text: &text}}})
				} else {
					systemTexts = append(systemTexts, text)
				}
			}
			continue
		}
		content := make([]messagesPayloadBlock, 0, 1+len(message.ToolCalls))
		if blocks := message.InputBlocks(); len(blocks) != 0 {
			if role != "user" && role != "tool" {
				return nil, Code("invalid_model_request")
			}
			imageIndex := 0
			for _, block := range blocks {
				if block.Type == "text" && block.Text != nil {
					if *block.Text != "" {
						content = append(content, messagesPayloadBlock{Type: "text", Text: block.Text})
					}
					continue
				}
				if block.Type != "image" || block.Attachment == nil || !block.Attachment.Valid() {
					return nil, Code("invalid_attachment_ref")
				}
				ref := *block.Attachment
				if !imageRootResolved {
					imageRootResolved = true
					imageStore = ResolveImageRequestStore(d.images)
				}
				_, offloaded := slices.BinarySearch(message.OffloadedImages, imageIndex)
				content = append(content, d.projectImage(imageStore, ref, images[ref.ID], files[ref.ID], offloaded)...)
				imageIndex++
			}
		} else if len(message.UserBlocks) != 0 {
			for _, value := range message.UserBlocks {
				if value != "" {
					text := value
					content = append(content, messagesPayloadBlock{Type: "text", Text: &text})
				}
			}
		} else if message.Content != "" {
			text := message.Content
			content = append(content, messagesPayloadBlock{Type: "text", Text: &text})
		}
		switch role {
		case "assistant":
			var err error
			content, err = assistantWireBlocks(message, content, d.model)
			if err != nil {
				return nil, err
			}
		case "tool":
			role = "user"
			result := content
			block := messagesPayloadBlock{Type: "tool_result", ToolUseID: message.ToolCallID, Content: &result}
			if message.IsError || d.images.Root != "" {
				isError := message.IsError
				block.IsError = &isError
			}
			content = []messagesPayloadBlock{block}
		case "user":
		default:
			return nil, Code("invalid_model_request")
		}
		if len(content) == 0 {
			continue
		}
		if role == "assistant" {
			if err := flushSystem(); err != nil {
				return nil, err
			}
		}
		if last := len(history) - 1; last >= 0 && history[last].Role == role {
			history[last].Content = append(history[last].Content, content...)
		} else {
			history = append(history, messagesPayloadTurn{Role: role, Content: content})
		}
	}
	if err := flushSystem(); err != nil {
		return nil, err
	}
	*system = strings.Join(systemTexts, "\n\n")
	pending := map[string]bool{}
	for i, message := range history {
		if message.Role == "system" {
			continue
		}
		if message.Role == "assistant" {
			for _, block := range message.Content {
				if block.Type != "tool_use" {
					continue
				}
				if block.ID == "" || block.Name == "" || pending[block.ID] {
					return nil, Code("invalid_model_request")
				}
				pending[block.ID] = true
			}
			continue
		}
		var results, other []messagesPayloadBlock
		for _, block := range message.Content {
			if block.Type != "tool_result" {
				other = append(other, block)
				continue
			}
			if !pending[block.ToolUseID] {
				return nil, Code("invalid_model_request")
			}
			results = append(results, block)
			delete(pending, block.ToolUseID)
		}
		if len(pending) != 0 {
			return nil, Code("invalid_model_request")
		}
		if len(results) > 0 {
			history[i].Content = append(results, other...)
		}
	}
	if len(pending) != 0 {
		return nil, Code("invalid_model_request")
	}
	return history, nil
}

func attachmentIdentity(ref ImageRef) string {
	if ref.Name == "" {
		return ref.ID
	}
	return wireImageQuote(ref.Name) + " (" + ref.ID + ")"
}

func wireImageQuote(value string) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return strings.TrimSuffix(out.String(), "\n")
}

func (d *messagesDeepSeek) projectImage(store ImageStore, ref ImageRef, image requestImage, fileID string, offloaded bool) []messagesPayloadBlock {
	vision := d.imagePolicy != nil
	if !vision || offloaded {
		var path string
		if vision {
			path = store.DisplayObjectPath(ref)
		}
		text := RequestImageText(path, ref, ref.ImageSize, vision, offloaded)
		return []messagesPayloadBlock{{Type: "text", Text: &text}}
	}
	text := RequestImageText(image.sourcePath, ref, image.version.ImageSize, true, false)
	var source messagesImageSource
	if fileID != "" {
		source = messagesImageSource{Type: "file", FileID: fileID}
	} else {
		source = messagesImageSource{Type: "base64", MediaType: image.version.MediaType, Data: base64.StdEncoding.EncodeToString(image.data)}
	}
	return []messagesPayloadBlock{
		{Type: "text", Text: &text},
		{Type: "image", Source: &source},
	}
}

func assistantWireBlocks(message Message, fallback []messagesPayloadBlock, model string) ([]messagesPayloadBlock, error) {
	blocks := make([]messagesPayloadBlock, 0, len(message.ToolCalls))
	for _, call := range message.ToolCalls {
		input := json.RawMessage(call.Function.Arguments)
		if !isJSONObject(input) {
			// Chat Completions history can contain arguments rejected by the tool.
			input = json.RawMessage("{}")
		}
		blocks = append(blocks, messagesPayloadBlock{Type: "tool_use", ID: call.ID, Name: call.Function.Name, Input: input})
	}
	if len(message.Blocks) == 0 {
		return append(fallback, blocks...), nil
	}
	byID := make(map[string]messagesPayloadBlock, len(blocks))
	for _, block := range blocks {
		byID[block.ID] = block
	}
	ordered := make([]messagesPayloadBlock, 0, len(message.Blocks))
	for _, block := range message.Blocks {
		switch block.Type {
		case "text":
			text := block.Text
			ordered = append(ordered, messagesPayloadBlock{Type: "text", Text: &text})
		case "reasoning":
			thinking := block.Text
			wire := messagesPayloadBlock{Type: "thinking", Thinking: &thinking}
			if message.ReplayModel != "" && message.ReplayModel == model {
				wire.Signature = block.Signature
			}
			ordered = append(ordered, wire)
		case "tool_use":
			value, ok := byID[block.CallID]
			if !ok {
				return nil, Code("invalid_model_request")
			}
			ordered = append(ordered, value)
			delete(byID, block.CallID)
		default:
			return nil, Code("invalid_model_request")
		}
	}
	if len(byID) != 0 {
		return nil, Code("invalid_model_request")
	}
	return ordered, nil
}

func isJSONObject(data []byte) bool {
	data = bytes.TrimSpace(data)
	return len(data) > 0 && data[0] == '{' && json.Valid(data)
}

type messagesFrame struct {
	Type    string `json:"type"`
	Index   *int   `json:"index"`
	Message *struct {
		Usage json.RawMessage `json:"usage"`
	} `json:"message"`
	Usage        json.RawMessage     `json:"usage"`
	Error        messagesErrorFields `json:"error"`
	ContentBlock *struct {
		Type      string          `json:"type"`
		Text      *string         `json:"text"`
		Thinking  *string         `json:"thinking"`
		Signature json.RawMessage `json:"signature"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
	} `json:"content_block"`
	Delta *struct {
		Type        string          `json:"type"`
		Text        *string         `json:"text"`
		Thinking    *string         `json:"thinking"`
		Signature   *string         `json:"signature"`
		PartialJSON *string         `json:"partial_json"`
		StopReason  *string         `json:"stop_reason"`
		StopDetails json.RawMessage `json:"stop_details"`
	} `json:"delta"`
}

type messagesResponseBlock struct {
	index        int
	kind         string
	closed       bool
	text         strings.Builder
	input        strings.Builder
	call         ToolCall
	signature    strings.Builder
	hasSignature bool
}

type messagesResponse struct {
	started    bool
	stopReason string
	blocks     []*messagesResponseBlock
	byIndex    map[int]*messagesResponseBlock
	usage      TokenUsage
	failure    error
	refusal    error
	stream     assistantStream
}

func readMessagesAssistant(body io.Reader, model string, request, caller context.Context, observe func(map[string]any)) (Message, error) {
	scanner := bufio.NewScanner(io.LimitReader(body, 8<<20))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	response := messagesResponse{byIndex: map[int]*messagesResponseBlock{}, stream: assistantStream{records: []AssistantStreamRecord{}, observe: observe}}
	var eventName string
	var data []string
	firstLine := true
	for scanner.Scan() {
		line := scanner.Text()
		if !utf8.ValidString(line) {
			return response.failed(Code("provider_stream"), request, caller)
		}
		if firstLine {
			line = strings.TrimPrefix(line, "\ufeff")
			firstLine = false
		}
		if line != "" {
			field, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "event":
				eventName = value
			case "data":
				data = append(data, value)
			}
			continue
		}
		if len(data) > 0 {
			var frame messagesFrame
			if err := json.Unmarshal([]byte(strings.Join(data, "\n")), &frame); err != nil ||
				frame.Type == "" || (eventName != "" && frame.Type != eventName) || !response.accept(frame) {
				if response.failure != nil {
					return response.failed(response.failure, request, caller)
				}
				return response.failed(Code("provider_stream"), request, caller)
			}
			if frame.Type == "message_stop" {
				if response.refusal != nil {
					response.recordUsage()
					return response.failed(response.refusal, request, caller)
				}
				answer, err := response.assistant()
				if err != nil || request.Err() != nil {
					return response.failed(err, request, caller)
				}
				response.recordUsage()
				response.recordFinish(model)
				answer.Usage = &response.usage
				answer.Stream = response.stream.records
				return answer, nil
			}
		}
		eventName, data = "", data[:0]
	}
	if err := scanner.Err(); err != nil {
		var network net.Error
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &network) {
			return response.failed(messagesTransportFailure(request, caller), request, caller)
		}
		return response.failed(Code("provider_stream"), request, caller)
	}
	return response.failed(&ProviderError{Code: "STREAM_CLOSED", Detail: "DeepSeek Messages stream ended before message_stop"}, request, caller)
}

func (response *messagesResponse) failed(err error, request, caller context.Context) (Message, error) {
	if request.Err() != nil {
		err = messagesTransportFailure(request, caller)
	}
	if response.stream.records == nil {
		response.stream.records = []AssistantStreamRecord{}
	}
	var partial *Message
	if caller.Err() == nil {
		response.stream.push(map[string]any{"type": "finish", "reason": map[string]any{"kind": "error", "failure": ProviderErrorFacts(err)}})
	} else {
		answer := Message{Role: "assistant", Stream: response.stream.records}
		var text strings.Builder
		for _, block := range response.blocks {
			if block.kind == "tool_use" || strings.TrimSpace(block.text.String()) == "" {
				continue
			}
			kind, value := block.streamType(), block.text.String()
			answer.Blocks = append(answer.Blocks, AssistantBlock{Type: kind, Text: value})
			if kind == "text" {
				text.WriteString(value)
			}
		}
		if len(answer.Blocks) > 0 {
			answer.Content = text.String()
			partial = &answer
		}
	}
	return Message{}, &AssistantStreamFailure{Cause: err, Stream: response.stream.records, Partial: partial}
}

func (response *messagesResponse) accept(frame messagesFrame) bool {
	switch frame.Type {
	case "error":
		response.failure = messagesProviderFailure(frame.Error, 0, "")
		return false
	case "message_start":
		if response.started || frame.Message == nil {
			return false
		}
		if response.failure = response.usage.updateMessages(frame.Message.Usage); response.failure != nil {
			return false
		}
		response.started = true
	case "content_block_start":
		return response.startBlock(frame)
	case "content_block_delta", "content_block_stop":
		return response.updateBlock(frame)
	case "message_delta":
		if !response.started || frame.Delta == nil {
			return false
		}
		if len(frame.Usage) > 0 {
			if response.failure = response.usage.updateMessages(frame.Usage); response.failure != nil {
				return false
			}
		}
		if frame.Delta.StopReason == nil {
			return true
		}
		switch *frame.Delta.StopReason {
		case "end_turn", "stop_sequence", "tool_use", "max_tokens":
			response.stopReason = *frame.Delta.StopReason
		case "refusal":
			detail := "DeepSeek refused to answer under its content safety review"
			var details struct {
				Explanation string `json:"explanation"`
			}
			if json.Unmarshal(frame.Delta.StopDetails, &details) == nil && details.Explanation != "" {
				detail += ": " + details.Explanation
			}
			response.refusal = &ProviderError{Code: "CONTENT_REFUSED", Detail: detail}
		default:
			return false
		}
	}
	return true
}

func (response *messagesResponse) startBlock(frame messagesFrame) bool {
	if !response.started || response.stopReason != "" || frame.Index == nil || *frame.Index < 0 ||
		response.byIndex[*frame.Index] != nil || frame.ContentBlock == nil {
		return false
	}
	native := frame.ContentBlock
	block := &messagesResponseBlock{kind: native.Type, index: len(response.blocks)}
	switch native.Type {
	case "text":
		if native.Text == nil {
			return false
		}
		block.text.WriteString(*native.Text)
	case "thinking":
		if native.Thinking == nil {
			return false
		}
		block.text.WriteString(*native.Thinking)
		if len(native.Signature) != 0 {
			var signature *string
			if json.Unmarshal(native.Signature, &signature) != nil || signature == nil {
				return false
			}
			block.hasSignature = true
			block.signature.WriteString(*signature)
		}
	case "tool_use":
		if native.ID == "" || native.Name == "" || !isJSONObject(native.Input) {
			return false
		}
		var arguments bytes.Buffer
		if json.Compact(&arguments, native.Input) != nil {
			return false
		}
		block.call = toolCall(native.ID, native.Name, arguments.String())
	default:
		return false
	}
	response.byIndex[*frame.Index] = block
	response.blocks = append(response.blocks, block)
	response.stream.push(map[string]any{"type": "block-start", "index": block.index, "blockType": block.streamType()})
	if block.kind == "tool_use" {
		response.stream.push(map[string]any{"type": "tool-call-delta", "index": block.index, "id": block.call.ID,
			"name": block.call.Function.Name, "argumentsDelta": ""})
	} else if block.text.Len() > 0 {
		response.stream.push(map[string]any{"type": block.streamType() + "-delta", "index": block.index, "text": block.text.String()})
	}
	return true
}

func (response *messagesResponse) updateBlock(frame messagesFrame) bool {
	if frame.Index == nil || response.byIndex[*frame.Index] == nil {
		return false
	}
	block := response.byIndex[*frame.Index]
	if block.closed {
		return false
	}
	if frame.Type == "content_block_stop" {
		block.closed = true
		response.stream.push(map[string]any{"type": "block-end", "index": block.index, "block": block.streamBlock()})
		return true
	}
	if frame.Delta == nil {
		return false
	}
	delta := frame.Delta
	switch {
	case block.kind == "text" && delta.Type == "text_delta" && delta.Text != nil:
		block.text.WriteString(*delta.Text)
		response.stream.push(map[string]any{"type": "text-delta", "index": block.index, "text": *delta.Text})
	case block.kind == "thinking" && delta.Type == "thinking_delta" && delta.Thinking != nil:
		block.text.WriteString(*delta.Thinking)
		response.stream.push(map[string]any{"type": "reasoning-delta", "index": block.index, "text": *delta.Thinking})
	case block.kind == "thinking" && delta.Type == "signature_delta" && delta.Signature != nil:
		block.hasSignature = true
		block.signature.WriteString(*delta.Signature)
	case block.kind == "tool_use" && delta.Type == "input_json_delta" && delta.PartialJSON != nil:
		block.input.WriteString(*delta.PartialJSON)
		response.stream.push(map[string]any{"type": "tool-call-delta", "index": block.index, "id": block.call.ID, "argumentsDelta": *delta.PartialJSON})
	default:
		return false
	}
	return true
}

func (block *messagesResponseBlock) streamType() string {
	switch block.kind {
	case "tool_use":
		return "tool-call"
	case "thinking":
		return "reasoning"
	default:
		return "text"
	}
}

func (block *messagesResponseBlock) streamBlock() map[string]any {
	if block.kind != "tool_use" {
		return map[string]any{"type": block.streamType(), "text": block.text.String()}
	}
	arguments := block.call.Function.Arguments
	if block.input.Len() > 0 {
		arguments = block.input.String()
	}
	return map[string]any{"type": "tool-call", "id": block.call.ID, "name": block.call.Function.Name, "arguments": arguments}
}

func (response *messagesResponse) recordUsage() {
	response.usage.TotalTokens = response.usage.total()
	response.stream.push(map[string]any{"type": "usage", "usage": response.usage})
}

func (response *messagesResponse) recordFinish(model string) {
	kind := "stop"
	switch response.stopReason {
	case "tool_use":
		kind = "tool-calls"
	case "max_tokens":
		kind = "max-tokens"
	}
	blocks := make([]map[string]string, 0, len(response.blocks))
	for _, block := range response.blocks {
		replay := map[string]string{"type": block.streamType()}
		if block.kind == "thinking" && block.hasSignature {
			replay["signature"] = block.signature.String()
		}
		blocks = append(blocks, replay)
	}
	response.stream.push(map[string]any{"type": "finish", "reason": map[string]string{"kind": kind}, "replayState": map[string]any{
		"response": map[string]any{"kind": "deepseek-messages", "version": 1, "model": model}, "blocks": blocks,
	}})
}

func (response *messagesResponse) assistant() (Message, error) {
	capped := response.stopReason == "max_tokens"
	if response.stopReason == "" {
		return Message{}, Code("provider_stream")
	}
	if len(response.blocks) == 0 && !capped && response.stopReason != "tool_use" {
		return Message{}, &ProviderError{Code: "EMPTY_RESPONSE", Detail: "DeepSeek Messages returned no content"}
	}
	answer := Message{Role: "assistant", MaxTokensReached: capped, Blocks: []AssistantBlock{}}
	var text strings.Builder
	for _, block := range response.blocks {
		if !block.closed {
			return Message{}, Code("provider_stream")
		}
		if block.kind == "thinking" {
			reasoning := AssistantBlock{Type: "reasoning", Text: block.text.String()}
			if block.hasSignature {
				signature := block.signature.String()
				reasoning.Signature = &signature
			}
			answer.Blocks = append(answer.Blocks, reasoning)
			continue
		}
		if block.kind == "text" {
			value := block.text.String()
			text.WriteString(value)
			answer.Blocks = append(answer.Blocks, AssistantBlock{Type: "text", Text: value})
			continue
		}
		if capped {
			continue
		}
		call := block.call
		if block.input.Len() > 0 {
			call.Function.Arguments = block.input.String()
		}
		if !isJSONObject([]byte(call.Function.Arguments)) {
			return Message{}, Code("provider_stream")
		}
		answer.ToolCalls = append(answer.ToolCalls, call)
		answer.Blocks = append(answer.Blocks, AssistantBlock{Type: "tool_use", CallID: call.ID})
	}
	answer.Content = text.String()
	return answer, nil
}
