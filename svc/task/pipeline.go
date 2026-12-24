package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/bizshuk/agentsdk/core"
	"github.com/bizshuk/agentsdk/tool"
	"github.com/bizshuk/ocr_agent/svc/reader"
	"github.com/bizshuk/ocr_agent/svc/target"
)

// MAX_TOKENS caps the reply: one tool call carrying the metadata.
const MAX_TOKENS = 4096

// MAX_ATTEMPTS is how many times one image is offered to the model before
// the run gives up on it. A provider may answer HTTP 200 with
// stop_reason "tool_use" and an empty body — the payload was dropped
// upstream, not refused by the model — so the same image is asked again.
const MAX_ATTEMPTS = 3

// Pipeline processes documents for one task. The prompt and the mv tool spec
// are built once; each document is one read and one model call.
type Pipeline struct {
	provider core.Provider
	reader   reader.Reader
	contract Contract
	targets  []target.Target
	prompt   string
	spec     core.ToolSpec
}

// Outcome is one image's result. When the model called no tool, Filed is
// false and Reply holds whatever it said instead.
type Outcome struct {
	Filed bool
	Reply string
	MvOutput
}

// New builds a pipeline. targets must already be validated.
func New(provider core.Provider, r reader.Reader, description string, c Contract, targets []target.Target) (Pipeline, error) {
	if provider == nil {
		return Pipeline{}, errors.New("task has no provider")
	}
	spec, err := mvSpec(targets)
	if err != nil {
		return Pipeline{}, err
	}
	return Pipeline{
		provider: provider,
		reader:   r,
		contract: c,
		targets:  targets,
		prompt:   Prompt(description, c, targets),
		spec:     spec,
	}, nil
}

// Process reads source, sends the result with the prompt and the mv tool, then dispatches the
// model's mv call through an agentSDK registry. A dry-run (apply=false)
// still makes the call and resolves the destination; only the move is skipped.
func (p Pipeline) Process(ctx context.Context, source string, apply bool) (Outcome, error) {
	document, err := p.reader.Read(ctx, source)
	if err != nil {
		return Outcome{}, err
	}
	reply, err := p.ask(ctx, document)
	if err != nil {
		return Outcome{}, err
	}

	var calls []core.ToolCall
	for _, call := range reply.ToolCalls {
		if call.Name == TOOL_NAME {
			calls = append(calls, call)
		}
	}
	switch len(calls) {
	case 0:
		return Outcome{Reply: reply.Text}, nil
	case 1:
	default:
		return Outcome{}, fmt.Errorf("model called %s %d times", TOOL_NAME, len(calls))
	}

	registry := tool.NewRegistry()
	registry.Register(&mv{spec: p.spec, contract: p.contract, targets: p.targets, source: source, apply: apply})
	result := registry.Call(ctx, calls[0])
	if !result.OK {
		return Outcome{}, fmt.Errorf("%s: %s", TOOL_NAME, result.Error)
	}
	raw, ok := result.Output.(json.RawMessage)
	if !ok {
		return Outcome{}, fmt.Errorf("%s returned %T", TOOL_NAME, result.Output)
	}
	out := Outcome{Filed: true}
	if err := json.Unmarshal(raw, &out.MvOutput); err != nil {
		return Outcome{}, fmt.Errorf("decode %s result: %w", TOOL_NAME, err)
	}
	return out, nil
}

// ask sends the document to the model and returns its reply.
//
// A reply that carries neither a tool call nor any text is not a decision by
// the model — it is a body the provider dropped. The image is asked again
// instead of being left in place with no reason, which would have it retried
// every night and fail every night.
func (p Pipeline) ask(ctx context.Context, document core.Part) (core.ModelResult, error) {
	var last core.ModelResult
	for attempt := 1; attempt <= MAX_ATTEMPTS; attempt++ {
		reply, err := p.provider.Generate(ctx, core.ModelRequest{
			Options: core.ModelOptions{MaxTokens: MAX_TOKENS},
			Tools:   []core.ToolSpec{p.spec},
			Messages: []core.Message{{
				Role: core.ROLE_USER,
				Parts: []core.Part{
					{Kind: core.PART_KIND_PLAIN_TEXT, Text: p.prompt},
					document,
				},
			}},
		})
		if err != nil {
			return core.ModelResult{}, fmt.Errorf("model request: %w", err)
		}
		last = reply.NormalizeContent()
		if !isEmpty(last) {
			return last, nil
		}
	}
	return core.ModelResult{}, fmt.Errorf("model returned an empty reply %d times", MAX_ATTEMPTS)
}

// isEmpty reports a reply with neither a tool call nor any text: the model
// produced nothing at all.
func isEmpty(reply core.ModelResult) bool {
	return len(reply.ToolCalls) == 0 && strings.TrimSpace(reply.Text) == ""
}
