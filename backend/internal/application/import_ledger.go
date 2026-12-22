package application

import (
	"context"
	"strings"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

const ledgerPageSize = 100

// ledgerKey is what an existing record and a file row must agree on, besides
// the people involved, to look like the same transaction.
type ledgerKey struct {
	kind, date, title string
	amount            int64
	currency          domain.Currency
}

type ledgerParty struct{ id, name string }

// matches compares a member of an existing record with a row's name and the
// member that name resolves to.
func (p ledgerParty) matches(other ledgerParty) bool {
	return other.id != "" && p.id == other.id || other.name != "" && p.name == nameKey(other.name)
}

type ledgerEntry struct {
	id      string
	parties []ledgerParty
}

// importLedger finds the group's existing records that a file row may repeat,
// however they were created. Each record accounts for at most one row.
type importLedger struct {
	entries map[ledgerKey][]ledgerEntry
	claimed map[string]bool
}

func (l *importLedger) claim(recordID string) { l.claimed[recordID] = true }

func (l *importLedger) take(key ledgerKey, parties ...ledgerParty) bool {
	for _, entry := range l.entries[key] {
		if l.claimed[entry.id] || len(entry.parties) != len(parties) {
			continue
		}
		same := true
		for i, party := range entry.parties {
			same = same && party.matches(parties[i])
		}
		if same {
			l.claim(entry.id)
			return true
		}
	}
	return false
}

func ledgerText(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
}

// loadImportLedger indexes by calendar day in the group's timezone, the basis
// the export writes dates in.
func (s *Service) loadImportLedger(ctx context.Context, group domain.Group, location *time.Location) (*importLedger, error) {
	ledger := &importLedger{entries: map[ledgerKey][]ledgerEntry{}, claimed: map[string]bool{}}
	names := map[string]string{}
	party := func(id string) ledgerParty {
		name, ok := names[id]
		if !ok {
			if user, err := s.Stores.Users.Get(ctx, id); err == nil {
				name = nameKey(user.Name)
			}
			names[id] = name
		}
		return ledgerParty{id: id, name: name}
	}
	add := func(kind string, date time.Time, title string, amount int64, currency domain.Currency, id string, parties ...ledgerParty) {
		if currency == "" {
			currency = group.Currency
		}
		key := ledgerKey{kind, date.In(location).Format(time.DateOnly), ledgerText(title), amount, currency}
		ledger.entries[key] = append(ledger.entries[key], ledgerEntry{id: id, parties: parties})
	}
	for page := 1; ; page++ {
		result, err := s.Stores.Expenses.List(ctx, group.ID, ports.PageRequest{Page: page, PerPage: ledgerPageSize, Sort: "incurred_on"})
		if err != nil {
			return nil, err
		}
		for _, value := range result.Items {
			add(importKindExpense, value.IncurredOn, value.Title, value.AmountMinor, value.Currency, value.ID, party(value.PaidBy))
		}
		if page >= result.TotalPages || len(result.Items) == 0 {
			break
		}
	}
	for page := 1; ; page++ {
		result, err := s.Stores.Settlements.List(ctx, group.ID, ports.SettlementQuery{PageRequest: ports.PageRequest{Page: page, PerPage: ledgerPageSize, Sort: "settled_on"}})
		if err != nil {
			return nil, err
		}
		for _, value := range result.Items {
			if settlementCounts(value) {
				add(importKindSettlement, value.SettledOn, "", value.AmountMinor, value.Currency, value.ID, party(value.FromUserID), party(value.ToUserID))
			}
		}
		if page >= result.TotalPages || len(result.Items) == 0 {
			break
		}
	}
	return ledger, nil
}
