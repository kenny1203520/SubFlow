package chatbot

import (
	"context"
	"strings"

	"subflow/internal/application"
	"subflow/internal/domain"
)

// private reports whether a link for the sender alone can be shown here.
func private(i *Invocation) bool {
	return i.Event.Private || i.Platform.Capabilities().PrivateReplies
}

func accountCommands(facade Facade) []Command {
	return []Command{
		command{"help", Aliases{ZH: []string{"說明", "幫助"}, EN: []string{"help", "start"}}, Requirement{},
			func(_ context.Context, i *Invocation) (Reply, error) { return i.say("help"), nil }},
		command{"link", Aliases{ZH: []string{"連結帳號", "綁定帳號"}, EN: []string{"link"}}, Requirement{Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				// The code proves who is linking, so it counts only when
				// nobody else can have read it.
				if !i.Event.Private {
					return i.say("link_private"), nil
				}
				if len(i.Args) == 0 {
					return i.say("link_help"), nil
				}
				return linkAccount(ctx, facade, i)
			}},
		command{"unlink", Aliases{ZH: []string{"取消連結"}, EN: []string{"unlink"}}, Requirement{Account: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				if err := facade.Unlink(ctx, i.Identity); err != nil {
					return Reply{}, err
				}
				return i.say("unlinked"), nil
			}},
		command{"web", Aliases{ZH: []string{"網頁", "開啟網頁"}, EN: []string{"web", "open"}}, Requirement{Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) { return openWeb(ctx, facade, i) }},
	}
}

// linkAccount reads "<code> [confirm]". Without confirm, or before this
// identity has been shown the account, it only says whose code it is.
func linkAccount(ctx context.Context, facade Facade, i *Invocation) (Reply, error) {
	args, confirmed := i.Args, false
	if last := len(args) - 1; last > 0 && (strings.EqualFold(args[last], "confirm") || args[last] == "確認") {
		args, confirmed = args[:last], true
	}
	code := strings.Join(args, "")
	if confirmed {
		target, err := facade.LinkWithCode(ctx, i.Identity, code)
		if err == nil {
			return i.say("linked", application.CleanChatName(target.Name), target.MaskedEmail), nil
		}
		if application.FailureReason(err) != "confirm_required" {
			return Reply{}, err
		}
	}
	target, err := facade.PreviewLinkCode(ctx, i.Identity, code)
	if err != nil {
		return Reply{}, err
	}
	lines := []string{i.text("link_preview", application.CleanChatName(target.Name), target.MaskedEmail)}
	for _, move := range target.Moves {
		key := "link_moves"
		if move.Owner {
			key = "link_moves_owner"
		}
		lines = append(lines, i.text(key, application.CleanChatName(move.Group)))
	}
	lines = append(lines, i.text("link_confirm", code))
	return Reply{Text: strings.Join(lines, "\n")}, nil
}

// openWeb offers the web page of this chat's group, or in a private chat of
// every group the sender takes part in.
func openWeb(ctx context.Context, facade Facade, i *Invocation) (Reply, error) {
	var groups []string
	if i.Binding != nil {
		actor, err := facade.Actor(ctx, i.Identity, i.Event.ChatID, i.Binding.GroupID)
		if err != nil {
			return Reply{}, err
		}
		if err := facade.Seen(ctx, actor); err != nil {
			return Reply{}, err
		}
		if linker, ok := i.Platform.(MiniAppLinker); ok {
			webURL, err := facade.MiniAppURL(i.Binding.ID)
			if err != nil {
				return Reply{}, err
			}
			if address, ok := linker.MiniAppAddress(webURL, i.Binding.ID); ok {
				return Reply{Text: i.text("web"), Buttons: []Button{{Label: i.text("web_button"), URL: address, WebApp: true}}}, nil
			}
		}
		groups = []string{i.Binding.GroupID}
	}
	if !private(i) {
		return i.say("private_only", "/web"), nil
	}
	if groups == nil {
		joined, err := facade.JoinedGroups(ctx, i.Identity)
		if err != nil {
			return Reply{}, err
		}
		for _, id := range joined {
			// A group the sender was removed from is left out.
			if _, err := facade.Actor(ctx, i.Identity, i.Event.ChatID, id); err == nil {
				groups = append(groups, id)
			}
		}
	}
	links, err := facade.WebLinks(ctx, i.Identity, groups)
	if err != nil {
		return Reply{}, err
	}
	if len(links) == 0 {
		return Reply{}, application.ChatReasonError("not_bound", domain.ErrNotFound)
	}
	reply := Reply{Text: i.text("web"), Private: true}
	for _, link := range links {
		reply.Buttons = append(reply.Buttons, Button{Label: i.text("web_group_button", link.Group.Name), URL: link.URL})
	}
	return reply, nil
}
