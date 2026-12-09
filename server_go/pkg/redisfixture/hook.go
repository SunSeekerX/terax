// Package redisfixture connects command fixtures to the go-redis v9 hook API.
package redisfixture

import (
	"context"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

type CommandProcessor interface {
	ProcessCommand(context.Context, redis.Cmder) error
}

type hook struct{ processor CommandProcessor }

func NewHook(processor CommandProcessor) redis.Hook { return hook{processor: processor} }

// HandshakeReply keeps connection setup out of recorded RESP2 fixture commands.
func HandshakeReply(command []string) string {
	switch strings.ToLower(command[0]) {
	case "hello":
		return "-ERR unknown command 'hello'\r\n"
	case "client":
		return "+OK\r\n"
	default:
		return ""
	}
}

func (hook) DialHook(next redis.DialHook) redis.DialHook { return next }

func (h hook) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, command redis.Cmder) error {
		if command.Name() == "hello" {
			command.(*redis.MapStringInterfaceCmd).SetVal(map[string]interface{}{})
			command.SetErr(nil)
			return nil
		}
		command.SetErr(fmt.Errorf("unhandled fixture command: %s", command.Name()))
		if err := h.processor.ProcessCommand(ctx, command); err != nil {
			return err
		}
		return command.Err()
	}
}

func (h hook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	if processor, ok := h.processor.(interface {
		ProcessPipelineHook(redis.ProcessPipelineHook) redis.ProcessPipelineHook
	}); ok {
		return processor.ProcessPipelineHook(next)
	}
	return func(ctx context.Context, commands []redis.Cmder) error {
		processor, ok := h.processor.(interface {
			ProcessCommands(context.Context, []redis.Cmder) error
		})
		if !ok {
			return fmt.Errorf("unhandled fixture pipeline")
		}
		for _, command := range commands {
			command.SetErr(fmt.Errorf("unhandled fixture command: %s", command.Name()))
		}
		if err := processor.ProcessCommands(ctx, commands); err != nil {
			return err
		}
		for _, command := range commands {
			if err := command.Err(); err != nil {
				return err
			}
		}
		return nil
	}
}
