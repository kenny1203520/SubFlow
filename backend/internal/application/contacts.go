package application

import (
	"context"
	"net/mail"
	"strings"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

type ContactInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func normalizeContactInput(input ContactInput) (domain.Contact, error) {
	name := strings.TrimSpace(input.Name)
	email := domain.NormalizeEmail(input.Email)
	parsed, err := mail.ParseAddress(email)
	if name == "" || err != nil || parsed.Address != email {
		return domain.Contact{}, domain.ErrInvalid
	}
	return domain.Contact{Name: name, Email: email}, nil
}

func (s *Service) ListContacts(ctx context.Context, userID string, request ports.PageRequest) (ports.Page[domain.Contact], error) {
	return s.Stores.Contacts.List(ctx, userID, request)
}

func (s *Service) CreateContact(ctx context.Context, userID string, input ContactInput) (*domain.Contact, error) {
	value, err := normalizeContactInput(input)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "contact.created", "contact", "", "invalid_input", err)
	}
	value.OwnerID = userID
	err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if createErr := s.Stores.Contacts.Create(tx, &value); createErr != nil {
			return createErr
		}
		return s.audit(tx, userID, "", "contact.created", "contact", value.ID, "success", encodeAuditSummary(map[string]any{"name": value.Name}, nil))
	})
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "contact.created", "contact", "", "write_failed", err)
	}
	return &value, nil
}

func (s *Service) UpdateContact(ctx context.Context, userID, id string, input ContactInput) (*domain.Contact, error) {
	current, err := s.Stores.Contacts.Get(ctx, id)
	if err == nil && current.OwnerID != userID {
		err = domain.ErrForbidden
	}
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "contact.updated", "contact", id, failureReason(err), err)
	}
	value, err := normalizeContactInput(input)
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "contact.updated", "contact", id, "invalid_input", err)
	}
	value.ID, value.OwnerID, value.CreatedAt = current.ID, current.OwnerID, current.CreatedAt
	err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if updateErr := s.Stores.Contacts.Update(tx, &value); updateErr != nil {
			return updateErr
		}
		return s.audit(tx, userID, "", "contact.updated", "contact", value.ID, "success", encodeAuditSummary(map[string]any{"name": value.Name}, nil))
	})
	if err != nil {
		return nil, s.auditedFailure(ctx, userID, "", "contact.updated", "contact", id, "write_failed", err)
	}
	return &value, nil
}

func (s *Service) DeleteContact(ctx context.Context, userID, id string) error {
	current, err := s.Stores.Contacts.Get(ctx, id)
	if err == nil && current.OwnerID != userID {
		err = domain.ErrForbidden
	}
	if err != nil {
		return s.auditedFailure(ctx, userID, "", "contact.deleted", "contact", id, failureReason(err), err)
	}
	err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if deleteErr := s.Stores.Contacts.Delete(tx, id); deleteErr != nil {
			return deleteErr
		}
		return s.audit(tx, userID, "", "contact.deleted", "contact", id, "success")
	})
	if err != nil {
		return s.auditedFailure(ctx, userID, "", "contact.deleted", "contact", id, "write_failed", err)
	}
	return nil
}
