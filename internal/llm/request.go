package llm

import (
	"clicoder/internal/model"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// buildParams maps a request to SDK params. Pure.
func buildParams(req model.Request) (anthropic.BetaMessageNewParams, error) {
	tools, err := toolParams(req.Tools)
	if err != nil {
		return anthropic.BetaMessageNewParams{}, err
	}
	msgs, err := messageParams(req.Messages, req.Model)
	if err != nil {
		return anthropic.BetaMessageNewParams{}, err
	}
	p := anthropic.BetaMessageNewParams{
		Model:        anthropic.Model(req.Model),
		MaxTokens:    int64(req.MaxTokens),
		System:       systemParams(req.System, req.StaticCount),
		Messages:     msgs,
		Tools:        tools,
		CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
	}
	if serverFallback(req.Model) {
		p.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		p.Betas = append(p.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
	}
	if adaptiveThinking(req.Model) {
		p.Thinking = anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{}}
		p.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(req.Effort)}
		if req.TaskBudget > 0 && taskBudget(req.Model) {
			p.OutputConfig.TaskBudget = anthropic.BetaTokenTaskBudgetParam{Total: int64(req.TaskBudget)}
			if req.TaskRemaining > 0 {
				p.OutputConfig.TaskBudget.Remaining = anthropic.Int(int64(req.TaskRemaining))
			}
			p.Betas = append(p.Betas, anthropic.AnthropicBetaTaskBudgets2026_03_13)
		}
	}
	return p, nil
}

// systemParams puts cache breakpoint 1 on the last static section and breakpoint 2 on
// the last section (lessons, skills index), which change less often than history.
func systemParams(sections []string, static int) []anthropic.BetaTextBlockParam {
	out := make([]anthropic.BetaTextBlockParam, len(sections))
	for i, s := range sections {
		out[i] = anthropic.BetaTextBlockParam{Text: s}
		if i == static-1 || i == len(sections)-1 {
			out[i].CacheControl = anthropic.NewBetaCacheControlEphemeralParam()
		}
	}
	return out
}

// toolParams sorts tools by name so the cached prefix is deterministic.
func toolParams(specs []model.ToolSpec) ([]anthropic.BetaToolUnionParam, error) {
	sorted := slices.SortedFunc(slices.Values(specs), func(a, b model.ToolSpec) int { return cmp.Compare(a.Name, b.Name) })
	out := make([]anthropic.BetaToolUnionParam, 0, len(sorted))
	for _, s := range sorted {
		var sch toolSchema
		if err := json.Unmarshal(s.Schema, &sch); err != nil {
			return nil, fmt.Errorf("tool %s schema: %w", s.Name, err)
		}
		out = append(out, anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
			Name:        s.Name,
			Description: anthropic.String(s.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{
				Properties:  sch.Properties,
				Required:    sch.Required,
				ExtraFields: map[string]any{"additionalProperties": false},
			},
			Strict:              anthropic.Bool(true),
			EagerInputStreaming: anthropic.Bool(true),
		}})
	}
	return out, nil
}

// messageParams maps history. A system message goes out as role "system" where the model
// takes it, else as a <system-reminder> block at the end of the user message before it.
func messageParams(msgs []model.Message, modelID string) ([]anthropic.BetaMessageParam, error) {
	native := midSystem(modelID)
	out := make([]anthropic.BetaMessageParam, 0, len(msgs))
	for i, m := range msgs {
		if m.Role == model.RoleSystem {
			if i == 0 || msgs[i-1].Role != model.RoleUser {
				return nil, errSystemPlacement
			}
			out = appendSystem(out, textOf(m), native)
			continue
		}
		blocks, err := blockParams(m.Blocks)
		if err != nil {
			return nil, err
		}
		if m.Role == model.RoleAssistant {
			out = append(out, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}})
			continue
		}
		out = append(out, anthropic.NewBetaUserMessage(blocks...))
	}
	return out, nil
}

// blockParams re-sends assistant blocks from Raw, unchanged; user blocks are built from fields.
func blockParams(blocks []model.Block) ([]anthropic.BetaContentBlockParamUnion, error) {
	out := make([]anthropic.BetaContentBlockParamUnion, 0, len(blocks))
	for _, b := range blocks {
		switch {
		case len(b.Raw) > 0:
			var u anthropic.BetaContentBlockUnion
			if err := json.Unmarshal(b.Raw, &u); err != nil {
				return nil, fmt.Errorf("replay block: %w", err)
			}
			out = append(out, u.ToParam())
		case b.Kind == model.BlockToolResult:
			out = append(out, anthropic.NewBetaToolResultBlock(b.ToolID, b.Text, b.IsError))
		default:
			out = append(out, anthropic.NewBetaTextBlock(b.Text))
		}
	}
	return out, nil
}

func appendSystem(out []anthropic.BetaMessageParam, text string, native bool) []anthropic.BetaMessageParam {
	if native {
		return append(out, anthropic.BetaMessageParam{OfSystem: &anthropic.BetaSystemMessageParam{
			Content: []anthropic.BetaSystemMessageParamContentUnion{{OfText: &anthropic.BetaTextBlockParam{Text: text}}},
		}})
	}
	user := out[len(out)-1].OfUser
	user.Content = append(user.Content, anthropic.NewBetaTextBlock("<system-reminder>\n"+text+"\n</system-reminder>"))
	return out
}

func textOf(m model.Message) string {
	var b strings.Builder
	for _, bl := range m.Blocks {
		b.WriteString(bl.Text)
	}
	return b.String()
}
