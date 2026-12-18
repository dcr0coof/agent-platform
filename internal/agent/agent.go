package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/dcr0coof/agent-platform/internal/llm"
	"github.com/dcr0coof/agent-platform/internal/memory"
	"github.com/dcr0coof/agent-platform/internal/tool"
)

// Agent 通用 AI Agent
type Agent struct {
	name      string
	llmClient llm.Client
	memory    memory.Memory
	tools     *tool.Registry
	maxIter   int
	runGate   chan struct{}
}

// New 创建 Agent
func New(name string, llmClient llm.Client, mem memory.Memory, tools *tool.Registry, maxIter int) *Agent {
	if maxIter <= 0 {
		maxIter = 10
	}
	return &Agent{
		name:      name,
		llmClient: llmClient,
		memory:    mem,
		tools:     tools,
		maxIter:   maxIter,
		runGate:   make(chan struct{}, 1),
	}
}

// SetSystemPrompt 设置系统提示词
func (a *Agent) SetSystemPrompt(prompt string) {
	a.runGate <- struct{}{}
	defer func() { <-a.runGate }()
	a.memory.SetSystem(prompt)
}

// Clear 清空当前会话。与 Run 串行，避免运行结束时写回已清除的历史。
func (a *Agent) Clear() {
	a.runGate <- struct{}{}
	defer func() { <-a.runGate }()
	a.memory.Clear()
}

// Run 处理一条用户消息，返回最终文本回复
func (a *Agent) Run(ctx context.Context, userMessage string) (string, error) {
	return a.RunObserved(ctx, userMessage, nil)
}

// RunObserved reports observable operations, never private model reasoning.
// Returning an observer error stops the turn before history is committed.
func (a *Agent) RunObserved(ctx context.Context, userMessage string, observe func(kind, detail string) error) (string, error) {
	emit := func(kind, detail string) error {
		if observe != nil {
			return observe(kind, detail)
		}
		return nil
	}
	if strings.TrimSpace(userMessage) == "" {
		return "", fmt.Errorf("用户消息不能为空")
	}
	select {
	case a.runGate <- struct{}{}:
		defer func() { <-a.runGate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// 仅在本回合成功后提交记忆。失败、取消和迭代耗尽不污染下一次对话。
	messages := a.memory.All()
	start := len(messages)
	messages = append(messages, llm.Message{Role: llm.RoleUser, Content: userMessage})

	// 构建工具定义列表
	toolDefs := buildToolDefs(a.tools)

	for i := 0; i < a.maxIter; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		if err := emit("model.started", fmt.Sprintf("第 %d 次模型请求", i+1)); err != nil {
			return "", err
		}
		resp, err := a.llmClient.Chat(ctx, messages, toolDefs)
		if err != nil {
			return "", fmt.Errorf("LLM 调用失败: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if resp == nil {
			return "", fmt.Errorf("LLM 返回空响应")
		}
		if err := emit("model.completed", "模型已返回响应"); err != nil {
			return "", err
		}

		// LLM 返回工具调用
		if len(resp.ToolCalls) > 0 {
			ids := make(map[string]bool, len(resp.ToolCalls))
			for _, tc := range resp.ToolCalls {
				if tc.ID == "" || ids[tc.ID] || tc.Type != "function" || tc.Function.Name == "" {
					return "", fmt.Errorf("LLM 返回无效工具调用")
				}
				ids[tc.ID] = true
			}
			// 记录 assistant 的工具调用请求
			messages = append(messages, llm.Message{
				Role:      llm.RoleAssistant,
				Content:   resp.Content,
				ToolCalls: resp.ToolCalls,
			})

			// 逐个执行工具
			for _, tc := range resp.ToolCalls {
				if err := ctx.Err(); err != nil {
					return "", err
				}
				toolResult, err := dispatchTool(ctx, a.tools, tc, emit)
				if err != nil {
					return "", err
				}
				messages = append(messages, llm.Message{
					Role:       llm.RoleTool,
					Content:    toolResult,
					ToolCallID: tc.ID,
				})
			}
			// 继续循环，让 LLM 处理工具结果
			continue
		}

		// LLM 返回纯文本
		if strings.TrimSpace(resp.Content) == "" {
			return "", fmt.Errorf("LLM 返回空文本且没有工具调用")
		}
		messages = append(messages, llm.Message{Role: llm.RoleAssistant, Content: resp.Content})
		for _, msg := range messages[start:] {
			a.memory.Add(msg)
		}
		return resp.Content, nil
	}

	return "", fmt.Errorf("达到最大迭代次数 %d，工具调用未收敛", a.maxIter)
}

// buildToolDefs 将注册表中的工具转为 LLM 需要的 ToolDef 列表
func buildToolDefs(reg *tool.Registry) []llm.ToolDef {
	tools := reg.List()
	defs := make([]llm.ToolDef, 0, len(tools))
	for _, t := range tools {
		def := llm.ToolDef{Type: "function"}
		def.Function.Name = t.Name()
		def.Function.Description = t.Description()
		def.Function.Parameters = t.Parameters()
		defs = append(defs, def)
	}
	return defs
}

// Validation errors are paired tool results, while observer errors and
// cancellation abort the entire turn before it can enter memory.
func dispatchTool(ctx context.Context, reg *tool.Registry, tc llm.ToolCall, emit func(string, string) error) (string, error) {
	t, err := reg.Get(tc.Function.Name)
	if err != nil {
		const reason = "本轮未开放该工具，请按可用工具列表调整请求"
		return "工具执行失败: " + reason, emit("tool.rejected", reason)
	}
	params, err := toolArguments(tc.Function.Arguments, t.Parameters())
	if err != nil {
		reason := fmt.Sprintf("%s 参数被拒绝，%v", t.Name(), err)
		return "工具执行失败: " + reason, emit("tool.rejected", reason)
	}
	if err := emit("tool.started", t.Name()); err != nil {
		return "", err
	}
	result, err := executeTool(ctx, t, params)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		result = fmt.Sprintf("工具执行失败: %v", err)
	}
	return result, emit("tool.completed", t.Name())
}

func executeTool(ctx context.Context, t tool.Tool, params map[string]any) (result string, err error) {
	defer func() {
		if recover() != nil {
			result, err = "", fmt.Errorf("工具 %s 执行异常", t.Name())
		}
	}()
	return t.Execute(ctx, params)
}
