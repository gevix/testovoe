package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// MonthDate represents a month+year date stored as the first day of the month.
type MonthDate struct {
	time.Time
}

const monthLayout = "01-2006"

func ParseMonthDate(s string) (MonthDate, error) {
	t, err := time.Parse(monthLayout, s)
	if err != nil {
		return MonthDate{}, fmt.Errorf("invalid date %q, expected MM-YYYY: %w", s, err)
	}
	return MonthDate{t}, nil
}

func (m MonthDate) String() string {
	return m.Format(monthLayout)
}

func (m MonthDate) MarshalJSON() ([]byte, error) {
	return []byte(`"` + m.String() + `"`), nil
}

func (m *MonthDate) UnmarshalJSON(b []byte) error {
	s := string(b)
	if len(s) < 2 {
		return errors.New("empty date")
	}
	// strip quotes
	s = s[1 : len(s)-1]
	parsed, err := ParseMonthDate(s)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// Subscription is the core domain entity.
type Subscription struct {
	ID          uuid.UUID  `json:"id"`
	ServiceName string     `json:"service_name"`
	Price       int        `json:"price"`
	UserID      uuid.UUID  `json:"user_id"`
	StartDate   MonthDate  `json:"start_date"`
	EndDate     *MonthDate `json:"end_date,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// CreateSubscriptionInput holds validated input for creating a subscription.
type CreateSubscriptionInput struct {
	ServiceName string     `json:"service_name"`
	Price       int        `json:"price"`
	UserID      uuid.UUID  `json:"user_id"`
	StartDate   MonthDate  `json:"start_date"`
	EndDate     *MonthDate `json:"end_date,omitempty"`
}

func (i CreateSubscriptionInput) Validate() error {
	if i.ServiceName == "" {
		return errors.New("service_name is required")
	}
	if i.Price < 0 {
		return errors.New("price must be non-negative")
	}
	if i.UserID == uuid.Nil {
		return errors.New("user_id is required")
	}
	if i.StartDate.IsZero() {
		return errors.New("start_date is required")
	}
	if i.EndDate != nil && !i.EndDate.After(i.StartDate.Time) {
		return errors.New("end_date must be after start_date")
	}
	return nil
}

// UpdateSubscriptionInput holds fields that can be updated (all optional).
type UpdateSubscriptionInput struct {
	ServiceName *string    `json:"service_name,omitempty"`
	Price       *int       `json:"price,omitempty"`
	StartDate   *MonthDate `json:"start_date,omitempty"`
	EndDate     *MonthDate `json:"end_date,omitempty"`
}

func (i UpdateSubscriptionInput) Validate() error {
	if i.Price != nil && *i.Price < 0 {
		return errors.New("price must be non-negative")
	}
	return nil
}

// ListFilter is used for filtering subscription queries.
type ListFilter struct {
	UserID      *uuid.UUID
	ServiceName *string
}

// TotalCostQuery is the input for the aggregate endpoint.
type TotalCostQuery struct {
	StartPeriod MonthDate
	EndPeriod   MonthDate
	UserID      *uuid.UUID
	ServiceName *string
}

func (q TotalCostQuery) Validate() error {
	if q.StartPeriod.IsZero() {
		return errors.New("start_period is required")
	}
	if q.EndPeriod.IsZero() {
		return errors.New("end_period is required")
	}
	if q.EndPeriod.Before(q.StartPeriod.Time) {
		return errors.New("end_period must be >= start_period")
	}
	return nil
}

// TotalCostResult is the response for the aggregate endpoint.
type TotalCostResult struct {
	TotalCost int `json:"total_cost"`
}
