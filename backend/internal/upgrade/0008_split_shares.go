package upgrade

import (
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	pbadapter "subflow/internal/adapters/pocketbase"
)

const (
	SplitSharesID       = "0008_split_shares"
	SplitSharesChecksum = "sha256:780bbef500045c12d555bda373370a15e3bb3596d2e573ddeb6f5b4f394a504b"
)

var (
	splitSharesModeCollections = []string{
		pbadapter.CollectionExpenses,
		pbadapter.CollectionIncomes,
		pbadapter.CollectionSubscriptions,
		pbadapter.CollectionSubscriptionRevisions,
	}
	splitSharesWeightCollections = []string{
		pbadapter.CollectionExpenseSplits,
		pbadapter.CollectionIncomeSplits,
	}
)

// splitShares adds the "shares" split mode and the per-participant weight
// column. Existing records keep their mode and an empty weight, so no backfill
// is needed. Subscription and recurring-income splits are stored as JSON and
// carry the weight without a schema change.
func splitShares() Migration {
	return Migration{
		ID:       SplitSharesID,
		Checksum: SplitSharesChecksum,
		Requires: []string{UsersLocaleID},
		Up: func(app core.App) error {
			for _, name := range splitSharesModeCollections {
				collection, mode, err := splitModeField(app, name)
				if err != nil {
					return err
				}
				if slices.Contains(mode.Values, "shares") {
					continue
				}
				mode.Values = append(mode.Values, "shares")
				if err := app.Save(collection); err != nil {
					return err
				}
			}
			for _, name := range splitSharesWeightCollections {
				collection, err := app.FindCollectionByNameOrId(name)
				if err != nil {
					return fmt.Errorf("%s collection is missing: %w", name, err)
				}
				if collection.Fields.GetByName("shares") != nil {
					continue
				}
				collection.Fields.Add(&core.NumberField{Name: "shares", OnlyInt: true})
				if err := app.Save(collection); err != nil {
					return err
				}
			}
			return nil
		},
		Verify: func(app core.App) error {
			for _, name := range splitSharesModeCollections {
				_, mode, err := splitModeField(app, name)
				if err != nil {
					return err
				}
				if !slices.Contains(mode.Values, "shares") {
					return fmt.Errorf("%s split mode does not accept shares", name)
				}
			}
			for _, name := range splitSharesWeightCollections {
				collection, err := app.FindCollectionByNameOrId(name)
				if err != nil {
					return err
				}
				if _, ok := collection.Fields.GetByName("shares").(*core.NumberField); !ok {
					return fmt.Errorf("%s shares field is missing", name)
				}
			}
			return nil
		},
	}
}

func splitModeField(app core.App, name string) (*core.Collection, *core.SelectField, error) {
	collection, err := app.FindCollectionByNameOrId(name)
	if err != nil {
		return nil, nil, fmt.Errorf("%s collection is missing: %w", name, err)
	}
	field, ok := collection.Fields.GetByName("split_mode").(*core.SelectField)
	if !ok {
		return nil, nil, fmt.Errorf("%s split_mode field is missing", name)
	}
	return collection, field, nil
}
