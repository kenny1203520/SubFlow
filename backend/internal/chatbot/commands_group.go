package chatbot

import (
	"context"
	"strings"

	"subflow/internal/application"
	"subflow/internal/domain"
)

func groupCommands(facade Facade) []Command {
	return []Command{
		command{"new", Aliases{ZH: []string{"開團", "建立群組"}, EN: []string{"new", "newgroup"}}, Requirement{Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				args, request := i.Args, application.ChatGroupRequest{Timezone: i.Settings["timezone"]}
				if n := len(args); n > 1 && domain.IsCurrency(domain.Currency(args[n-1])) {
					request.Currency, args = domain.Currency(args[n-1]), args[:n-1]
				}
				if request.Name = strings.Join(args, " "); request.Name == "" {
					return Reply{}, usage("new")
				}
				group, err := facade.CreateGroup(ctx, i.Identity, i.Event.ChatID, request)
				if err != nil {
					return Reply{}, err
				}
				// The audit row belongs to the new group.
				if i.Binding, err = facade.Binding(ctx, i.Identity.Platform, i.Event.ChatID); err != nil {
					return Reply{}, err
				}
				return i.say("created", group.Name, group.Currency), nil
			}},
		command{"bind", Aliases{ZH: []string{"綁定"}, EN: []string{"bind"}}, Requirement{Account: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				name := strings.Join(i.Args, " ")
				if name == "" {
					return Reply{}, usage("bind")
				}
				group, err := facade.BindGroup(ctx, i.Identity, i.Event.ChatID, name)
				if err != nil {
					return Reply{}, err
				}
				return i.say("bound", group.Name), nil
			}},
		command{"unbind", Aliases{ZH: []string{"解除綁定"}, EN: []string{"unbind"}}, Requirement{Binding: true, Account: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				if err := facade.Unbind(ctx, i.Identity, i.Event.ChatID); err != nil {
					return Reply{}, err
				}
				return i.say("unbound"), nil
			}},
		command{"push", Aliases{ZH: []string{"通知"}, EN: []string{"push"}}, Requirement{Binding: true, Account: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				if len(i.Args) != 1 {
					return Reply{}, usage("push")
				}
				enabled, key := false, "push_off"
				switch strings.ToLower(i.Args[0]) {
				case "on", "開", "開啟":
					enabled, key = true, "push_on"
				case "off", "關", "關閉":
				default:
					return Reply{}, usage("push")
				}
				if err := facade.SetPush(ctx, i.Identity, i.Event.ChatID, enabled); err != nil {
					return Reply{}, err
				}
				return i.say(key), nil
			}},
	}
}
