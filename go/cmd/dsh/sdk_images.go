package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/account"
	"dsh-lesson/internal/credentials"
)

func (r *sdkRuntime) messagesModel(provider, model string) (harness.Model, error) {
	if provider == account.ProviderName {
		if r.account == nil {
			return nil, harness.Code("unsupported_provider")
		}
		return harness.NewSDKAccountMessages(r.account, model, r.images, accountImages(r.accountModels.Find(model)),
			r.accountConfig.FileQuotaCleanupBatch, sdkFilesHome(r.app.Journal.Root))
	}
	key, failure, err := credentials.ModelAccess(r.deepSeek.apiKeyEnv, os.Getenv)
	if err != nil {
		return nil, harness.Code("invalid_config")
	}
	return harness.NewSDKOfficialMessages(os.Getenv("DEEPSEEK_BASE_URL"), model, key, failure, r.official,
		r.images, r.apiImages(model), r.deepSeek.options.FileQuotaCleanupBatch, sdkFilesHome(r.app.Journal.Root))
}

func sdkDSHHome() string {
	home := os.Getenv("DSH_HOME")
	if strings.TrimSpace(home) == "" {
		return ""
	}
	return expandSDKHomePath(home)
}

func expandSDKHomePath(home string) string {
	if home == "~" || strings.HasPrefix(home, "~/") || strings.HasPrefix(home, "~\\") {
		if userHome, err := os.UserHomeDir(); err == nil {
			return filepath.Join(userHome, strings.TrimLeft(home[1:], "/\\"))
		}
	}
	return home
}

func sdkAttachmentStore(journalRoot string, home *string) (harness.ImageStore, error) {
	var selected, legacyRoot string
	if home == nil {
		if sdkDSHHome() == "" && os.Getenv("DSH_STORE") != "" {
			return harness.ImageStore{Root: journalRoot}, nil
		}
		selected = sdkFilesHome(journalRoot)
		legacyRoot = journalRoot
	} else {
		selected = expandSDKHomePath(*home)
	}
	root, err := filepath.Abs(selected)
	if err != nil {
		return harness.ImageStore{}, harness.Code("invalid_config")
	}
	return harness.NewDSHImageStore(root, legacyRoot), nil
}

func sdkFilesHome(store string) string {
	if home := sdkDSHHome(); home != "" {
		return home
	}
	if os.Getenv("DSH_STORE") == "" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".dsh")
		}
	}
	return store
}

type sdkInputBlock struct {
	sdkBlock
	upload         *sdkImageUpload
	admissionError error
}

type sdkImageUpload struct {
	data, media, name json.RawMessage
}

type sdkDecodedImage struct {
	data     []byte
	metadata *sdkImageUpload
	media    string
}

type sdkImageLimits struct {
	maxImages, maxBatchBytes, maxImageBytes int64
	intake                                  harness.ImageIntakePolicy
	home                                    *string
}

var sdkDefaultImageLimits = sdkImageLimits{
	maxImages: harness.MaxUploadImages, maxBatchBytes: harness.MaxImageBatch, maxImageBytes: harness.MaxImageUpload,
	intake: harness.DefaultImageIntakePolicy(),
}

func sdkImageLimitPatch(fields map[string]any) (sdkImageLimits, error) {
	limits := sdkDefaultImageLimits
	for key, raw := range fields {
		if key == "dshHome" {
			home, ok := raw.(string)
			if !ok {
				return sdkImageLimits{}, harness.Code("invalid_config")
			}
			limits.home = &home
			continue
		}
		value, ok := catalogInteger(raw)
		if !ok || value > 9007199254740991 {
			return sdkImageLimits{}, harness.Code("invalid_config")
		}
		switch key {
		case "maxImageBytes":
			limits.maxImageBytes = value
		case "maxImagesPerMessage":
			limits.maxImages = value
		case "maxMessageImageBytes":
			limits.maxBatchBytes = value
		case "maxImagePixels":
			limits.intake.MaxPixels = value
		case "maxImageDimension":
			limits.intake.MaxDimension = value
		case "normalizedImageMaxPixels":
			limits.intake.NormalizedMaxPixels = value
		case "normalizedImageMaxDimension":
			limits.intake.NormalizedMaxDimension = value
		case "normalizedImageMaxBytes":
			limits.intake.NormalizedTargetBytes = value
		default:
			return sdkImageLimits{}, harness.Code("invalid_config")
		}
	}
	return limits, nil
}

func decodeSDKPromptBlocks(raw json.RawMessage, blocks *[]json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return harness.Code("Cannot read properties of undefined (reading 'filter')")
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return harness.Code("Cannot read properties of null (reading 'filter')")
	}
	if err := json.Unmarshal(raw, blocks); err != nil {
		return harness.Code("blocks.filter is not a function")
	}
	return nil
}

func parseSDKInput(raw []json.RawMessage, query bool) ([]sdkInputBlock, string, error) {
	blocks := make([]sdkInputBlock, 0, len(raw))
	var prompt strings.Builder
	nonText := false
	for _, input := range raw {
		fields, ok := object(input)
		kind, stringKind := stringValue(fields["type"])
		if query && !stringKind {
			return nil, "", harness.Code("SDK content blocks require a string type")
		}
		if !ok {
			if bytes.Equal(bytes.TrimSpace(input), []byte("null")) {
				return nil, "", harness.Code("Cannot read properties of null (reading 'type')")
			}
			return nil, "", harness.Code("unsupported_content_block")
		}
		var block sdkInputBlock
		block.Type = kind
		switch kind {
		case "text":
			if (query && len(fields) != 2) || json.Unmarshal(fields["text"], &block.Text) != nil || block.Text == nil {
				if query {
					return nil, "", harness.Code("SDK text blocks require only type and string text")
				}
				return nil, "", harness.Code("unsupported_content_block")
			}
			prompt.WriteString(*block.Text)
			delete(fields, "text")
		case "image":
			nonText = true
			if _, encoded := fields["data"]; encoded {
				if query && !validSDKQueryUpload(fields) {
					return nil, "", harness.Code("SDK encoded images require string data, a supported mimeType and an optional string name")
				}
				block.upload = &sdkImageUpload{data: fields["data"], media: fields["mimeType"], name: fields["name"]}
				clear(fields)
			} else {
				if attachment := strings.TrimSpace(string(fields["attachment"])); query && !strings.HasPrefix(attachment, "{") {
					return nil, "", harness.Code("SDK image blocks require encoded data or a durable attachment reference")
				}
				if json.Unmarshal(fields["attachment"], &block.Attachment) != nil ||
					block.Attachment == nil || !block.Attachment.Valid() {
					block.admissionError = harness.Code("invalid_attachment_ref")
				}
				delete(fields, "attachment")
			}
		default:
			nonText = true
			if !stringKind {
				return nil, "", harness.Code("unsupported_content_block")
			}
		}
		delete(fields, "type")
		if len(fields) != 0 {
			block.Extra = fields
		}
		blocks = append(blocks, block)
	}
	text := prompt.String()
	if query && !nonText && strings.TrimFunc(text, sdkCommandSpace) == "" {
		return nil, "", harness.Code("session/query requires non-blank text or non-text content")
	}
	return blocks, text, nil
}

func validSDKQueryUpload(fields map[string]json.RawMessage) bool {
	isString := func(raw json.RawMessage) bool { return len(raw) != 0 && raw[0] == '"' }
	expected := 3
	if name, found := fields["name"]; found {
		if !isString(name) {
			return false
		}
		expected++
	}
	media, _ := stringValue(fields["mimeType"])
	return len(fields) == expected && isString(fields["data"]) && harness.SupportedImageType(media)
}

func decodeSDKImageData(raw json.RawMessage) ([]byte, error) {
	if input, ok := stringValue(raw); ok {
		return harness.DecodeImageUpload(input)
	}
	const prefix = "The first argument must be of type string or an instance of Buffer, ArrayBuffer, or Array or an Array-like Object. Received "
	if len(raw) == 0 {
		return nil, harness.Code(prefix + "undefined")
	}
	switch raw[0] {
	case 'n':
		return nil, harness.Code(prefix + "null")
	case 't', 'f':
		return nil, harness.Code(prefix + "type boolean (" + string(raw) + ")")
	case '[':
		return nil, harness.Code("Image upload is not canonical base64.")
	case '{':
		fields, _ := object(raw)
		kind, _ := stringValue(fields["type"])
		if len(fields["length"]) != 0 || kind == "Buffer" && bytes.HasPrefix(fields["data"], []byte("[")) {
			return nil, harness.Code("Image upload is not canonical base64.")
		}
		return nil, harness.Code(prefix + "an instance of Object")
	default:
		var number float64
		if json.Unmarshal(raw, &number) == nil {
			return nil, harness.Code(prefix + "type number (" + sdkJSONString(number) + ")")
		}
		return nil, harness.Code(prefix + "type number")
	}
}

func sdkInvalidImageMedia(raw json.RawMessage) error {
	media := "undefined"
	if len(raw) != 0 {
		if value, ok := stringValue(raw); ok {
			media = value
		} else if raw[0] == '{' {
			media = "[object Object]"
		} else {
			media = string(raw)
		}
	}
	return harness.Code("Image type " + media + " is not accepted by this deployment.")
}

func sdkUploadName(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	if name, ok := stringValue(raw); ok {
		return name, nil
	}
	switch raw[0] {
	case 'n':
		return "", harness.Code("Cannot read properties of null (reading 'slice')")
	case '[':
		return "", harness.Code("leaf.replace is not a function")
	default:
		return "", harness.Code("value.lastIndexOf is not a function")
	}
}

func firstSDKText(blocks []sdkInputBlock) *string {
	for _, block := range blocks {
		if block.Text != nil {
			return block.Text
		}
	}
	return nil
}

func prepareSDKInput(parsed []sdkInputBlock, limits sdkImageLimits) ([]sdkBlock, []harness.PreparedImage, error) {
	var decoded []sdkDecodedImage
	var total int64
	// Wire decoding precedes every attachment-store limit and MIME check.
	for _, block := range parsed {
		if block.upload == nil {
			continue
		}
		data, err := decodeSDKImageData(block.upload.data)
		if err != nil {
			return nil, nil, err
		}
		total += int64(len(data))
		decoded = append(decoded, sdkDecodedImage{data: data, metadata: block.upload})
	}
	if int64(len(decoded)) > limits.maxImages {
		return nil, nil, harness.Code("Image batch exceeds the configured image-count limit.")
	}
	if total > limits.maxBatchBytes {
		return nil, nil, harness.Code("Image batch exceeds the configured aggregate image-byte limit.")
	}
	for i := range decoded {
		upload := &decoded[i]
		media, _ := stringValue(upload.metadata.media)
		if !harness.SupportedImageType(media) {
			return nil, nil, sdkInvalidImageMedia(upload.metadata.media)
		}
		upload.media = media
	}
	blocks := make([]sdkBlock, 0, len(parsed))
	var prepared []harness.PreparedImage
	for _, block := range parsed {
		if block.upload != nil {
			upload := decoded[len(prepared)]
			if int64(len(upload.data)) > limits.maxImageBytes {
				return nil, nil, harness.Code("Image exceeds the configured byte limit.")
			}
			name, nameError := sdkUploadName(upload.metadata.name)
			image, err := harness.PrepareImage(upload.data, upload.media, name, limits.intake)
			if err != nil {
				return nil, nil, err
			}
			if nameError != nil {
				return nil, nil, nameError
			}
			prepared = append(prepared, image)
			block.Attachment = &image.Ref
		}
		blocks = append(blocks, block.sdkBlock)
	}
	return blocks, prepared, nil
}

func publishSDKInput(store harness.ImageStore, input []sdkInputBlock, limits sdkImageLimits) ([]sdkBlock, error) {
	blocks, images, err := prepareSDKInput(input, limits)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	for _, image := range images {
		if !seen[image.Ref.ID] {
			if err := store.Publish(image); err != nil {
				return nil, err
			}
			seen[image.Ref.ID] = true
		}
	}
	return blocks, nil
}

func (user sdkUserMessage) modelMessage() harness.Message {
	text, _ := user.text()
	message := harness.Message{Role: "user", Content: text}
	var blocks []harness.UserBlock
	var texts []string
	var hasImage bool
	for _, block := range user.Content {
		switch block.Type {
		case "text":
			if block.Text != nil {
				blocks = append(blocks, harness.UserBlock{Type: "text", Text: block.Text})
				texts = append(texts, *block.Text)
			}
		case "image":
			blocks = append(blocks, harness.UserBlock{Type: "image", Attachment: block.Attachment})
			hasImage = true
		case "reasoning", "tool-call":
		case "tool-addition", "tool-removal":
			message.SDKUnsupportedContent = "tool-change blocks outside developer messages"
		default:
			if message.SDKUnsupportedContent == "" {
				message.SDKUnsupportedContent = "user/tool-result content " + block.Type
			}
		}
	}
	if hasImage {
		message.UserContent = blocks
	} else if len(texts) > 1 {
		message.UserBlocks = texts
	}
	return message
}
