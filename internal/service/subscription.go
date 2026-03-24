package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"subscription-service/internal/domain"
)

//go:generate mockgen -source=subscription.go -destination=../mocks/subscription_service.go

// Repository is the storage interface expected by the service.
type Repository interface {
	Create(ctx context.Context, in domain.CreateSubscriptionInput) (domain.Subscription, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.Subscription, error)
	List(ctx context.Context, f domain.ListFilter) ([]domain.Subscription, error)
	Update(ctx context.Context, id uuid.UUID, in domain.UpdateSubscriptionInput) (domain.Subscription, error)
	Delete(ctx context.Context, id uuid.UUID) error
	ListForPeriod(ctx context.Context, start, end time.Time, f domain.ListFilter) ([]domain.Subscription, error)
}

type SubscriptionService struct {
	repo   Repository
	logger *slog.Logger
}

func NewSubscriptionService(repo Repository, logger *slog.Logger) *SubscriptionService {
	return &SubscriptionService{repo: repo, logger: logger}
}

func (s *SubscriptionService) Create(ctx context.Context, in domain.CreateSubscriptionInput) (domain.Subscription, error) {
	if err := in.Validate(); err != nil {
		return domain.Subscription{}, fmt.Errorf("validation: %w", err)
	}
	sub, err := s.repo.Create(ctx, in)
	if err != nil {
		s.logger.ErrorContext(ctx, "create subscription", slog.Any("error", err))
		return domain.Subscription{}, err
	}
	s.logger.InfoContext(ctx, "subscription created", slog.String("id", sub.ID.String()))
	return sub, nil
}

func (s *SubscriptionService) GetByID(ctx context.Context, id uuid.UUID) (domain.Subscription, error) {
	sub, err := s.repo.GetByID(ctx, id)
	if err != nil {
		s.logger.WarnContext(ctx, "get subscription by id", slog.String("id", id.String()), slog.Any("error", err))
		return domain.Subscription{}, err
	}
	return sub, nil
}

func (s *SubscriptionService) List(ctx context.Context, f domain.ListFilter) ([]domain.Subscription, error) {
	subs, err := s.repo.List(ctx, f)
	if err != nil {
		s.logger.ErrorContext(ctx, "list subscriptions", slog.Any("error", err))
		return nil, err
	}
	return subs, nil
}

func (s *SubscriptionService) Update(ctx context.Context, id uuid.UUID, in domain.UpdateSubscriptionInput) (domain.Subscription, error) {
	if err := in.Validate(); err != nil {
		return domain.Subscription{}, fmt.Errorf("validation: %w", err)
	}
	sub, err := s.repo.Update(ctx, id, in)
	if err != nil {
		s.logger.WarnContext(ctx, "update subscription", slog.String("id", id.String()), slog.Any("error", err))
		return domain.Subscription{}, err
	}
	s.logger.InfoContext(ctx, "subscription updated", slog.String("id", id.String()))
	return sub, nil
}

func (s *SubscriptionService) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		s.logger.WarnContext(ctx, "delete subscription", slog.String("id", id.String()), slog.Any("error", err))
		return err
	}
	s.logger.InfoContext(ctx, "subscription deleted", slog.String("id", id.String()))
	return nil
}

func (s *SubscriptionService) CalculateTotalCost(ctx context.Context, q domain.TotalCostQuery) (domain.TotalCostResult, error) {
	if err := q.Validate(); err != nil {
		return domain.TotalCostResult{}, fmt.Errorf("validation: %w", err)
	}

	filter := domain.ListFilter{
		UserID:      q.UserID,
		ServiceName: q.ServiceName,
	}

	subs, err := s.repo.ListForPeriod(ctx, q.StartPeriod.Time, q.EndPeriod.Time, filter)
	if err != nil {
		s.logger.ErrorContext(ctx, "list subscriptions for period", slog.Any("error", err))
		return domain.TotalCostResult{}, err
	}

	total := 0
	for _, sub := range subs {
		months := intersectingMonths(sub, q.StartPeriod.Time, q.EndPeriod.Time)
		total += sub.Price * months
	}

	s.logger.InfoContext(ctx, "total cost calculated",
		slog.Int("total", total),
		slog.Int("subscriptions", len(subs)),
	)
	return domain.TotalCostResult{TotalCost: total}, nil
}

// intersectingMonths counts how many months a subscription overlaps with [periodStart, periodEnd].
// Both subscription dates and period dates are first-of-month values.
func intersectingMonths(sub domain.Subscription, periodStart, periodEnd time.Time) int {
	// Clamp subscription start to period start
	effectiveStart := sub.StartDate.Time
	if effectiveStart.Before(periodStart) {
		effectiveStart = periodStart
	}

	// Clamp subscription end: if nil, assume it runs through periodEnd
	effectiveEnd := periodEnd
	if sub.EndDate != nil && sub.EndDate.Time.Before(periodEnd) {
		effectiveEnd = sub.EndDate.Time
	}

	if effectiveEnd.Before(effectiveStart) {
		return 0
	}

	// Count inclusive months
	months := (effectiveEnd.Year()-effectiveStart.Year())*12 +
		int(effectiveEnd.Month()) - int(effectiveStart.Month()) + 1
	if months < 0 {
		return 0
	}
	return months
}
