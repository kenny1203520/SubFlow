package application

import (
	"strings"
	"unicode/utf8"
)

const (
	// ImportNewMember is the member choice that creates a temporary member.
	ImportNewMember = "new"

	ImportMemberMatch      = "match"
	ImportMemberCreate     = "create"
	ImportMemberUnresolved = "unresolved"

	importTokenPrefix    = "import-new:"
	maxImportMemberName  = 100
	maxImportNewMembers  = 50
	importErrMemberNeeds = "member_create_forbidden"
)

// ImportMember is how one name in the file resolves to a group member.
type ImportMember struct {
	Name   string `json:"name"`
	UserID string `json:"userId,omitempty"`
	Action string `json:"action"`
	Error  string `json:"error,omitempty"`
}

// importMemberResolver maps names found in a file to member ids. A name that
// will become a temporary member gets a placeholder token until commit.
type importMemberResolver struct {
	members   map[string]bool     // user id
	byName    map[string][]string // lower-cased name to user ids
	choices   map[string]string   // lower-cased file name to user id or "new"
	canCreate bool

	resolved map[string]*ImportMember
	order    []string
	created  int
}

func newImportMemberResolver(names map[string]string, choices map[string]string, canCreate bool) *importMemberResolver {
	r := &importMemberResolver{members: map[string]bool{}, byName: map[string][]string{}, choices: map[string]string{}, canCreate: canCreate, resolved: map[string]*ImportMember{}}
	for id, name := range names {
		r.members[id] = true
		key := nameKey(name)
		r.byName[key] = append(r.byName[key], id)
	}
	for name, choice := range choices {
		r.choices[nameKey(name)] = choice
	}
	return r
}

func nameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// resolve returns the member id (or token) for a name, or an error code.
func (r *importMemberResolver) resolve(name string) (string, string) {
	key := nameKey(name)
	member, seen := r.resolved[key]
	if !seen {
		member = r.decide(strings.TrimSpace(name), key)
		r.resolved[key] = member
		r.order = append(r.order, key)
	}
	switch member.Action {
	case ImportMemberMatch:
		return member.UserID, ""
	case ImportMemberCreate:
		return importTokenPrefix + key, ""
	}
	return "", member.Error
}

func (r *importMemberResolver) decide(name, key string) *ImportMember {
	member := &ImportMember{Name: name, Action: ImportMemberUnresolved}
	choice := r.choices[key]
	switch {
	case choice != "" && choice != ImportNewMember:
		if !r.members[choice] {
			member.Error = "member_not_found"
			return member
		}
		member.UserID, member.Action = choice, ImportMemberMatch
		return member
	case choice == "" && len(r.byName[key]) == 1:
		member.UserID, member.Action = r.byName[key][0], ImportMemberMatch
		return member
	case choice == "" && len(r.byName[key]) > 1:
		member.Error = "member_ambiguous"
		return member
	}
	switch {
	case !r.canCreate:
		member.Error = importErrMemberNeeds
	case utf8.RuneCountInString(name) > maxImportMemberName:
		member.Error = "member_name_too_long"
	case r.created >= maxImportNewMembers:
		member.Error = "too_many_new_members"
	default:
		r.created++
		member.Action = ImportMemberCreate
	}
	return member
}

// peek returns the member a name stands for, or "" when there is none yet,
// without listing the name or planning a new member.
func (r *importMemberResolver) peek(name string) string {
	key := nameKey(name)
	if choice := r.choices[key]; choice != "" {
		if r.members[choice] {
			return choice
		}
		return ""
	}
	if len(r.byName[key]) == 1 {
		return r.byName[key][0]
	}
	return ""
}

// allowed is every id a split may name.
func (r *importMemberResolver) allowed() []string {
	ids := make([]string, 0, len(r.members)+r.created)
	for id := range r.members {
		ids = append(ids, id)
	}
	for _, key := range r.order {
		if r.resolved[key].Action == ImportMemberCreate {
			ids = append(ids, importTokenPrefix+key)
		}
	}
	return ids
}

func (r *importMemberResolver) list() []ImportMember {
	values := make([]ImportMember, 0, len(r.order))
	for _, key := range r.order {
		values = append(values, *r.resolved[key])
	}
	return values
}
