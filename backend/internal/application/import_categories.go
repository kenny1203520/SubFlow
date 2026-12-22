package application

import (
	"context"

	"subflow/internal/domain"
)

const fallbackCategoryKey = "other"

// ImportCategory is how one category name in the file resolves.
type ImportCategory struct {
	Name       string `json:"name"`
	CategoryID string `json:"categoryId,omitempty"`
	Action     string `json:"action"` // match or default
}

type importCategoryResolver struct {
	ids      map[string]bool
	byName   map[string]string
	fallback string
	choices  map[string]string
	resolved map[string]ImportCategory
	order    []string
}

func (s *Service) newImportCategoryResolver(ctx context.Context, userID, groupID string, choices map[string]string) (*importCategoryResolver, error) {
	values, err := s.Stores.Categories.List(ctx, userID, groupID, false)
	if err != nil {
		return nil, err
	}
	r := &importCategoryResolver{ids: map[string]bool{}, byName: map[string]string{}, choices: map[string]string{}, resolved: map[string]ImportCategory{}}
	labels := []map[string]string{exportMessagesFor(domain.LocaleZhTW).category, exportMessagesFor(domain.LocaleEN).category}
	add := func(name, id string) {
		if key := nameKey(name); key != "" && r.byName[key] == "" {
			r.byName[key] = id
		}
	}
	// Custom names first, so a group's own category wins over a system label.
	for _, value := range values {
		if value.Kind != "" && value.Kind != "expense" {
			continue
		}
		r.ids[value.ID] = true
		add(value.CustomName, value.ID)
	}
	for _, value := range values {
		if !r.ids[value.ID] || value.SystemKey == "" {
			continue
		}
		add(value.SystemKey, value.ID)
		for _, label := range labels {
			add(label[value.SystemKey], value.ID)
		}
		if value.SystemKey == fallbackCategoryKey {
			r.fallback = value.ID
		}
	}
	for name, id := range choices {
		r.choices[nameKey(name)] = id
	}
	return r, nil
}

// resolve returns the category id for a file value, a warning when the name
// was unknown, and an error code when the user's choice is not usable.
func (r *importCategoryResolver) resolve(name string) (id, warning, problem string) {
	key := nameKey(name)
	if key == "" {
		return "", "", ""
	}
	value, seen := r.resolved[key]
	if !seen {
		value = ImportCategory{Name: name, CategoryID: r.byName[key], Action: "match"}
		if choice, chosen := r.choices[key]; chosen {
			value.CategoryID = choice
		} else if value.CategoryID == "" {
			value.CategoryID, value.Action = r.fallback, "default"
		}
		r.resolved[key] = value
		r.order = append(r.order, key)
	}
	if value.CategoryID != "" && !r.ids[value.CategoryID] {
		return "", "", "invalid_category"
	}
	if value.Action == "default" {
		warning = "category_defaulted"
	}
	return value.CategoryID, warning, ""
}

func (r *importCategoryResolver) list() []ImportCategory {
	values := make([]ImportCategory, 0, len(r.order))
	for _, key := range r.order {
		values = append(values, r.resolved[key])
	}
	return values
}
