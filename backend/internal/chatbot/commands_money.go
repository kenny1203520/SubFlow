package chatbot

import (
	"context"
	"strings"

	"subflow/internal/application"
)

// maxSuggestionButtons keeps replies within every platform's button limits.
const maxSuggestionButtons = 3

func moneyCommands(facade Facade) []Command {
	return []Command{
		command{"balance", Aliases{ZH: []string{"餘額", "查帳"}, EN: []string{"balance", "balances"}}, Requirement{Binding: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				group, err := facade.GroupInfo(ctx, i.Actor)
				if err != nil {
					return Reply{}, err
				}
				balances, err := facade.Balances(ctx, i.Actor)
				if err != nil {
					return Reply{}, err
				}
				lines := []string{i.text("balance_title", group.Name)}
				for _, balance := range balances {
					key, amount := "balance_even", balance.AmountMinor
					switch {
					case amount > 0:
						key = "balance_receives"
					case amount < 0:
						key, amount = "balance_owes", -amount
					}
					lines = append(lines, i.text(key, balance.Name, application.FormatAmount(amount, group.Currency), group.Currency))
				}
				return Reply{Text: strings.Join(lines, "\n"), Buttons: []Button{{Label: i.text("settle_button"), Command: "/settle"}}}, nil
			}},
		command{"settle", Aliases{ZH: []string{"結算"}, EN: []string{"settle"}}, Requirement{Binding: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				suggestions, err := facade.Suggestions(ctx, i.Actor)
				if err != nil {
					return Reply{}, err
				}
				if len(suggestions) == 0 {
					return i.say("settle_none"), nil
				}
				reply := Reply{}
				lines := []string{i.text("settle_title")}
				for _, s := range suggestions {
					amount := application.FormatAmount(s.AmountMinor, s.Currency)
					lines = append(lines, i.text("settle_line", s.FromName, s.ToName, amount, s.Currency))
					if i.Actor.Bound() && s.FromUserID == i.Actor.MemberID && len(reply.Buttons) < maxSuggestionButtons {
						reply.Buttons = append(reply.Buttons, Button{Label: i.text("paid_button", s.ToName, amount), Command: "/paid " + amount + " ~" + reference(s.ToUserID)})
					}
				}
				reply.Text = strings.Join(lines, "\n")
				return reply, nil
			}},
		command{"paid", Aliases{ZH: []string{"還款", "已還"}, EN: []string{"paid"}}, Requirement{Binding: true, Account: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				if len(i.Args) < 2 {
					return Reply{}, usage("paid")
				}
				group, err := facade.GroupInfo(ctx, i.Actor)
				if err != nil {
					return Reply{}, err
				}
				amount, currency, rest, err := amountArgs(i.Args, group.Currency)
				if err != nil {
					return Reply{}, err
				}
				if currency != group.Currency || len(rest) == 0 {
					return Reply{}, usage("paid")
				}
				members, err := facade.Members(ctx, i.Actor)
				if err != nil {
					return Reply{}, err
				}
				to, err := application.MatchMember(members, strings.Join(rest, " "))
				if err != nil {
					return Reply{}, err
				}
				settlement, actor, err := facade.Settle(ctx, i.Actor, to.ID, amount)
				if err != nil {
					return Reply{}, err
				}
				i.Actor = actor
				key := "paid"
				if settlement.Status == "pending" {
					key = "paid_pending"
				}
				return i.say(key, to.Name, application.FormatAmount(settlement.AmountMinor, settlement.Currency), settlement.Currency), nil
			}},
	}
}
