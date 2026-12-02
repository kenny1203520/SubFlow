package application

import (
	"context"

	"subflow/internal/domain"
)

func (s *Service) CategoryRequestFailure(ctx context.Context, actor, action, id string, cause error) error {
	return s.auditedFailure(ctx, actor, "", action, "category", id, "invalid_request", cause)
}

func (s *Service) CreateCategory(ctx context.Context, actor string, value domain.Category) (*domain.Category, error) {
	return s.mutateCategory(ctx, actor, value, true)
}

func (s *Service) UpdateCategory(ctx context.Context, actor string, value domain.Category) (*domain.Category, error) {
	return s.mutateCategory(ctx, actor, value, false)
}

func (s *Service) mutateCategory(ctx context.Context, actor string, value domain.Category, create bool) (*domain.Category, error) {
	action := "category.updated"
	if create {
		action = "category.created"
	}
	group := value.GroupID
	var result *domain.Category
	err := s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		var inner error
		if create {
			result, inner = s.createCategory(tx, actor, value)
		} else {
			current, readErr := s.Stores.Categories.Get(tx, value.ID)
			if readErr != nil {
				return readErr
			}
			group = current.GroupID
			result, inner = s.updateCategory(tx, actor, value)
		}
		return inner
	})
	if err != nil {
		return nil, s.auditedFailure(ctx, actor, group, action, "category", value.ID, failureReason(err), err)
	}
	return result, nil
}
