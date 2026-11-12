package judge

import (
	"context"
	"fmt"

	"github.com/peterbourgon/ff/v4"

	"github.com/StevenACoffman/anarch-lint/internal/judging"
)

// retryConfig holds the configuration for judge retry.
type retryConfig struct {
	*Config
	flags   *ff.FlagSet
	command *ff.Command
}

func newRetry(parent *Config) {
	cfg := retryConfig{Config: parent}
	cfg.flags = ff.NewFlagSet("retry").SetParent(parent.Flags)
	cfg.command = &ff.Command{
		Name:      "retry",
		Usage:     "anarch-lint judge retry",
		ShortHelp: "ask again each question whose reply the parser rejected, showing why",
		Flags:     cfg.flags,
		Exec:      cfg.exec,
	}
	parent.Command.Subcommands = append(parent.Command.Subcommands, cfg.command)
}

func (cfg *retryConfig) exec(_ context.Context, _ []string) error {
	m, err := cfg.readManifest()
	if err != nil {
		return fmt.Errorf("judge retry: %w", err)
	}
	replies, err := cfg.replies(&m, false)
	if err != nil {
		return fmt.Errorf("judge retry: %w", err)
	}
	retried := judging.Retry(&m, replies)
	written, err := cfg.write(&retried, replies)
	if err != nil {
		return fmt.Errorf("judge retry: %w", err)
	}
	if _, err := fmt.Fprintf(cfg.Stdout, "%d questions asked again, %d prompts to answer in %s "+
		"(at most %d rounds each), then run judge admit\n",
		len(retried.Items)-len(m.Items), written, cfg.path(cfg.RunDir), judging.MaxRounds,
	); err != nil {
		return fmt.Errorf("judge retry: %w", err)
	}
	return nil
}
