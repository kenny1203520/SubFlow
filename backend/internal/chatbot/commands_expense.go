package chatbot

import (
	"context"
	"strings"

	"subflow/internal/application"
	"subflow/internal/domain"
)

const listedExpenses = 5

// reference is the short form of a record id a chat shows and accepts.
func reference(id string) string { return id[max(0, len(id)-6):] }

// amountArgs reads "<amount> [CUR]" from the front of args. The currency must
// be upper case, so words such as "cup" stay part of a title.
func amountArgs(args []string, fallback domain.Currency) (int64, domain.Currency, []string, error) {
	text, currency, rest := args[0], fallback, args[1:]
	if len(rest) > 0 && domain.IsCurrency(domain.Currency(rest[0])) {
		currency, rest = domain.Currency(rest[0]), rest[1:]
	}
	amount, err := application.ParseAmount(text, currency)
	if err != nil {
		return 0, "", nil, application.ChatReasonError("invalid_amount", err)
	}
	return amount, currency, rest, nil
}

func expenseCommands(facade Facade) []Command {
	return []Command{
		command{"add", Aliases{ZH: []string{"記帳", "記"}, EN: []string{"add"}}, Requirement{Binding: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) { return addExpense(ctx, facade, i) }},
		command{"edit", Aliases{ZH: []string{"修改"}, EN: []string{"edit"}}, Requirement{Binding: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) { return editExpense(ctx, facade, i) }},
		command{"delete", Aliases{ZH: []string{"刪除"}, EN: []string{"delete", "del"}}, Requirement{Binding: true, Writes: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				if len(i.Args) != 1 {
					return Reply{}, usage("delete")
				}
				id, err := facade.FindExpense(ctx, i.Actor, i.Args[0])
				if err != nil {
					return Reply{}, err
				}
				expense, err := facade.DeleteExpense(ctx, i.Actor, id)
				if err != nil {
					return Reply{}, err
				}
				return i.say("deleted", reference(id), expense.Title, application.FormatAmount(expense.AmountMinor, expense.Currency), expense.Currency), nil
			}},
		command{"list", Aliases{ZH: []string{"明細", "清單"}, EN: []string{"list"}}, Requirement{Binding: true},
			func(ctx context.Context, i *Invocation) (Reply, error) {
				page, err := facade.Expenses(ctx, i.Actor, 1, listedExpenses)
				if err != nil {
					return Reply{}, err
				}
				if len(page.Items) == 0 {
					return i.say("list_empty"), nil
				}
				lines := []string{i.text("list_title")}
				for _, item := range page.Items {
					lines = append(lines, i.text("list_line", reference(item.ID), item.IncurredOn.Format("01/02"), item.Title, application.FormatAmount(item.AmountMinor, item.Currency), item.Currency))
				}
				return Reply{Text: strings.Join(lines, "\n")}, nil
			}},
	}
}

// addExpense reads "<amount> [CUR] <title> [@member...]".
func addExpense(ctx context.Context, facade Facade, i *Invocation) (Reply, error) {
	if len(i.Args) < 2 {
		return Reply{}, usage("add")
	}
	group, err := facade.GroupInfo(ctx, i.Actor)
	if err != nil {
		return Reply{}, err
	}
	amount, currency, rest, err := amountArgs(i.Args, group.Currency)
	if err != nil {
		return Reply{}, err
	}
	var title, names []string
	for _, word := range rest {
		if len(word) > 1 && strings.HasPrefix(word, "@") {
			names = append(names, word)
		} else {
			title = append(title, word)
		}
	}
	if len(title) == 0 {
		return Reply{}, usage("add")
	}
	input := application.ChatExpenseInput{Title: strings.Join(title, " "), AmountMinor: amount, Currency: currency}
	if len(names) > 0 {
		members, err := facade.Members(ctx, i.Actor)
		if err != nil {
			return Reply{}, err
		}
		for _, name := range names {
			member, err := application.MatchMember(members, name)
			if err != nil {
				return Reply{}, err
			}
			input.Participants = append(input.Participants, member.ID)
		}
		input.WithPayer = true
	}
	expense, actor, err := facade.CreateExpense(ctx, i.Actor, input)
	if err != nil {
		return Reply{}, err
	}
	i.Actor = actor
	ref := reference(expense.ID)
	return Reply{
		Text: i.text("added", ref, expense.Title, application.FormatAmount(expense.AmountMinor, expense.Currency), expense.Currency, len(expense.Splits)),
		Buttons: []Button{
			{Label: i.text("balance_button"), Command: "/balance"},
			{Label: i.text("delete_button"), Command: "/delete " + ref},
		},
	}, nil
}

// editExpense reads "<ref> [<amount> [CUR]] [title]".
func editExpense(ctx context.Context, facade Facade, i *Invocation) (Reply, error) {
	if len(i.Args) < 2 {
		return Reply{}, usage("edit")
	}
	id, err := facade.FindExpense(ctx, i.Actor, i.Args[0])
	if err != nil {
		return Reply{}, err
	}
	group, err := facade.GroupInfo(ctx, i.Actor)
	if err != nil {
		return Reply{}, err
	}
	var input application.ChatExpenseInput
	rest := i.Args[1:]
	// Anything starting with a digit is meant as an amount, so a mistyped
	// one is refused instead of becoming the title.
	if first := rest[0][0]; first >= '0' && first <= '9' {
		fallback := group.Currency
		page, err := facade.Expenses(ctx, i.Actor, 1, 100)
		if err != nil {
			return Reply{}, err
		}
		for _, item := range page.Items {
			if item.ID == id {
				fallback = item.Currency
			}
		}
		if input.AmountMinor, input.Currency, rest, err = amountArgs(rest, fallback); err != nil {
			return Reply{}, err
		}
	}
	input.Title = strings.Join(rest, " ")
	expense, err := facade.UpdateExpense(ctx, i.Actor, id, input)
	if err != nil {
		return Reply{}, err
	}
	return i.say("edited", reference(expense.ID), expense.Title, application.FormatAmount(expense.AmountMinor, expense.Currency), expense.Currency), nil
}
