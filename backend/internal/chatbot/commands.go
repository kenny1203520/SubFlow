package chatbot

import (
	"context"

	"subflow/internal/application"
	"subflow/internal/domain"
)

// command is the Command every instruction is built from.
type command struct {
	name    string
	aliases Aliases
	require Requirement
	run     func(context.Context, *Invocation) (Reply, error)
}

func (c command) Name() string          { return c.name }
func (c command) Aliases() Aliases      { return c.aliases }
func (c command) Requires() Requirement { return c.require }
func (c command) Execute(ctx context.Context, i *Invocation) (Reply, error) {
	return c.run(ctx, i)
}

// Commands returns every chat instruction.
func Commands(facade Facade) []Command {
	var all []Command
	all = append(all, accountCommands(facade)...)
	all = append(all, groupCommands(facade)...)
	all = append(all, expenseCommands(facade)...)
	return append(all, moneyCommands(facade)...)
}

func usage(name string) error {
	return application.ChatReasonError("usage_"+name, domain.ErrInvalid)
}
