package chatbot

import (
	"context"
	"strings"

	"subflow/internal/application"
	"subflow/internal/domain"
)

// Requirement is what the chain checks before a command runs.
type Requirement struct {
	// Binding: the chat must be bound, and the actor is resolved.
	Binding bool
	// Account: the sender must have linked a SubFlow account.
	Account bool
	// Writes: the command changes something.
	Writes bool
}

// Aliases are the words that start a command. English words need a leading
// slash in group chats, so ordinary talk does not trigger the bot.
type Aliases struct {
	ZH []string
	EN []string
}

// Command is one chat instruction.
type Command interface {
	Name() string
	Aliases() Aliases
	Requires() Requirement
	Execute(ctx context.Context, invocation *Invocation) (Reply, error)
}

// Invocation is one command being run.
type Invocation struct {
	Event    Event
	Platform Platform
	Settings map[string]string
	Command  Command
	Args     []string
	Lang     Lang

	Identity domain.ChatIdentity
	Account  string
	Binding  *domain.ChatBinding
	// Actor is set for commands that require a binding.
	Actor application.ChatActor
}

func (i *Invocation) text(key string, args ...any) string { return translate(i.Lang, key, args...) }

func (i *Invocation) say(key string, args ...any) Reply { return Reply{Text: i.text(key, args...)} }

// auditIdentity returns the user and group an audit row belongs to.
func (i *Invocation) auditIdentity() (actorID, groupID string) {
	if actorID = i.Actor.AuditID(); actorID == "" {
		actorID = i.Account
	}
	if i.Binding != nil {
		groupID = i.Binding.GroupID
	}
	return actorID, groupID
}

// Router maps the first word of a message to a command.
type Router struct {
	english map[string]Command
	chinese map[string]Command
}

func NewRouter(commands ...Command) *Router {
	router := &Router{english: map[string]Command{}, chinese: map[string]Command{}}
	for _, command := range commands {
		aliases := command.Aliases()
		for _, alias := range aliases.EN {
			router.english[alias] = command
		}
		for _, alias := range aliases.ZH {
			router.chinese[alias] = command
		}
	}
	return router
}

// Match splits a message into its command and arguments. Unmatched text is not
// meant for the bot.
func (r *Router) Match(text, locale string, private bool) (Command, []string, Lang, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil, nil, "", false
	}
	word, slashed := strings.CutPrefix(fields[0], "/")
	word, _, _ = strings.Cut(word, "@")
	if command, ok := r.chinese[word]; ok {
		return command, fields[1:], language(locale, LangZH), true
	}
	if command, ok := r.english[strings.ToLower(word)]; ok && (slashed || private) {
		return command, fields[1:], language(locale, LangEN), true
	}
	return nil, nil, language(locale, LangZH), false
}
