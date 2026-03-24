package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"subscription-service/internal/domain"
)

// ErrNotFound is returned when a record is not found.
var ErrNotFound = errors.New("subscription not found")

type SubscriptionRepository struct {
	db *sqlx.DB
}

func NewSubscriptionRepository(db *sqlx.DB) *SubscriptionRepository {
	return &SubscriptionRepository{db: db}
}

// row is the internal DB model.
type subscriptionRow struct {
	ID          uuid.UUID  `db:"id"`
	ServiceName string     `db:"service_name"`
	Price       int        `db:"price"`
	UserID      uuid.UUID  `db:"user_id"`
	StartDate   time.Time  `db:"start_date"`
	EndDate     *time.Time `db:"end_date"`
	CreatedAt   time.Time  `db:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at"`
}

func rowToDomain(r subscriptionRow) domain.Subscription {
	s := domain.Subscription{
		ID:          r.ID,
		ServiceName: r.ServiceName,
		Price:       r.Price,
		UserID:      r.UserID,
		StartDate:   domain.MonthDate{Time: r.StartDate},
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
	if r.EndDate != nil {
		md := domain.MonthDate{Time: *r.EndDate}
		s.EndDate = &md
	}
	return s
}

func (r *SubscriptionRepository) Create(ctx context.Context, in domain.CreateSubscriptionInput) (domain.Subscription, error) {
	const q = `
		INSERT INTO subscriptions (service_name, price, user_id, start_date, end_date)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, service_name, price, user_id, start_date, end_date, created_at, updated_at`

	var row subscriptionRow
	err := r.db.QueryRowxContext(ctx, q,
		in.ServiceName, in.Price, in.UserID, in.StartDate.Time,
		endDateArg(in.EndDate),
	).StructScan(&row)
	if err != nil {
		return domain.Subscription{}, fmt.Errorf("create subscription: %w", err)
	}
	return rowToDomain(row), nil
}

func (r *SubscriptionRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.Subscription, error) {
	const q = `
		SELECT id, service_name, price, user_id, start_date, end_date, created_at, updated_at
		FROM subscriptions WHERE id = $1`

	var row subscriptionRow
	err := r.db.QueryRowxContext(ctx, q, id).StructScan(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Subscription{}, ErrNotFound
	}
	if err != nil {
		return domain.Subscription{}, fmt.Errorf("get subscription by id: %w", err)
	}
	return rowToDomain(row), nil
}

func (r *SubscriptionRepository) List(ctx context.Context, f domain.ListFilter) ([]domain.Subscription, error) {
	q := `SELECT id, service_name, price, user_id, start_date, end_date, created_at, updated_at FROM subscriptions WHERE 1=1`
	args := []any{}
	argN := 1

	if f.UserID != nil {
		q += fmt.Sprintf(" AND user_id = $%d", argN)
		args = append(args, *f.UserID)
		argN++
	}
	if f.ServiceName != nil {
		q += fmt.Sprintf(" AND service_name = $%d", argN)
		args = append(args, *f.ServiceName)
		argN++
	}
	q += " ORDER BY created_at DESC"

	rows, err := r.db.QueryxContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}
	defer rows.Close()

	var result []domain.Subscription
	for rows.Next() {
		var row subscriptionRow
		if err := rows.StructScan(&row); err != nil {
			return nil, fmt.Errorf("scan subscription row: %w", err)
		}
		result = append(result, rowToDomain(row))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list subscriptions rows: %w", err)
	}
	return result, nil
}

func (r *SubscriptionRepository) Update(ctx context.Context, id uuid.UUID, in domain.UpdateSubscriptionInput) (domain.Subscription, error) {
	setClauses := []string{}
	args := []any{}
	argN := 1

	if in.ServiceName != nil {
		setClauses = append(setClauses, fmt.Sprintf("service_name = $%d", argN))
		args = append(args, *in.ServiceName)
		argN++
	}
	if in.Price != nil {
		setClauses = append(setClauses, fmt.Sprintf("price = $%d", argN))
		args = append(args, *in.Price)
		argN++
	}
	if in.StartDate != nil {
		setClauses = append(setClauses, fmt.Sprintf("start_date = $%d", argN))
		args = append(args, in.StartDate.Time)
		argN++
	}
	if in.EndDate != nil {
		setClauses = append(setClauses, fmt.Sprintf("end_date = $%d", argN))
		args = append(args, in.EndDate.Time)
		argN++
	}

	if len(setClauses) == 0 {
		return r.GetByID(ctx, id)
	}

	setClauses = append(setClauses, fmt.Sprintf("updated_at = $%d", argN))
	args = append(args, time.Now())
	argN++

	args = append(args, id)
	q := fmt.Sprintf(`
		UPDATE subscriptions SET %s
		WHERE id = $%d
		RETURNING id, service_name, price, user_id, start_date, end_date, created_at, updated_at`,
		joinClauses(setClauses), argN)

	var row subscriptionRow
	err := r.db.QueryRowxContext(ctx, q, args...).StructScan(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Subscription{}, ErrNotFound
	}
	if err != nil {
		return domain.Subscription{}, fmt.Errorf("update subscription: %w", err)
	}
	return rowToDomain(row), nil
}

func (r *SubscriptionRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM subscriptions WHERE id = $1`
	res, err := r.db.ExecContext(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete subscription: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete subscription rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListForPeriod returns all subscriptions that overlap [start, end] for aggregation.
func (r *SubscriptionRepository) ListForPeriod(ctx context.Context, start, end time.Time, f domain.ListFilter) ([]domain.Subscription, error) {
	// Overlap condition:
	//   sub.start_date <= period_end  AND (sub.end_date IS NULL OR sub.end_date >= period_start)
	q := `SELECT id, service_name, price, user_id, start_date, end_date, created_at, updated_at
		FROM subscriptions
		WHERE start_date <= $1 AND (end_date IS NULL OR end_date >= $2)`
	args := []any{end, start}
	argN := 3

	if f.UserID != nil {
		q += fmt.Sprintf(" AND user_id = $%d", argN)
		args = append(args, *f.UserID)
		argN++
	}
	if f.ServiceName != nil {
		q += fmt.Sprintf(" AND service_name = $%d", argN)
		args = append(args, *f.ServiceName)
		argN++
	}

	rows, err := r.db.QueryxContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions for period: %w", err)
	}
	defer rows.Close()

	var result []domain.Subscription
	for rows.Next() {
		var row subscriptionRow
		if err := rows.StructScan(&row); err != nil {
			return nil, fmt.Errorf("scan subscription row: %w", err)
		}
		result = append(result, rowToDomain(row))
	}
	return result, rows.Err()
}

func endDateArg(md *domain.MonthDate) any {
	if md == nil {
		return nil
	}
	return md.Time
}

func joinClauses(clauses []string) string {
	result := ""
	for i, c := range clauses {
		if i > 0 {
			result += ", "
		}
		result += c
	}
	return result
}
