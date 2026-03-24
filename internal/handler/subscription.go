package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"subscription-service/internal/domain"
	"subscription-service/internal/repository/postgres"
)

type SubscriptionService interface {
	Create(ctx context.Context, in domain.CreateSubscriptionInput) (domain.Subscription, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.Subscription, error)
	List(ctx context.Context, f domain.ListFilter) ([]domain.Subscription, error)
	Update(ctx context.Context, id uuid.UUID, in domain.UpdateSubscriptionInput) (domain.Subscription, error)
	Delete(ctx context.Context, id uuid.UUID) error
	CalculateTotalCost(ctx context.Context, q domain.TotalCostQuery) (domain.TotalCostResult, error)
}

type SubscriptionHandler struct {
	svc    SubscriptionService
	logger *slog.Logger
}

func NewSubscriptionHandler(svc SubscriptionService, logger *slog.Logger) *SubscriptionHandler {
	return &SubscriptionHandler{svc: svc, logger: logger}
}

// Create godoc
// @Summary      Create a subscription
// @Description  Create a new subscription record
// @Tags         subscriptions
// @Accept       json
// @Produce      json
// @Param        body  body      domain.CreateSubscriptionInput  true  "Subscription payload"
// @Success      201   {object}  domain.Subscription
// @Failure      400   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Router       /subscriptions [post]
func (h *SubscriptionHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in domain.CreateSubscriptionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	sub, err := h.svc.Create(r.Context(), in)
	if err != nil {
		if isValidationErr(err) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		h.logger.ErrorContext(r.Context(), "create subscription handler", slog.Any("error", err))
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

// GetByID godoc
// @Summary      Get a subscription by ID
// @Description  Retrieve a subscription record by its UUID
// @Tags         subscriptions
// @Produce      json
// @Param        id   path      string  true  "Subscription UUID"
// @Success      200  {object}  domain.Subscription
// @Failure      400  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Router       /subscriptions/{id} [get]
func (h *SubscriptionHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid subscription id")
		return
	}

	sub, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

// List godoc
// @Summary      List subscriptions
// @Description  List all subscriptions with optional filters
// @Tags         subscriptions
// @Produce      json
// @Param        user_id       query     string  false  "Filter by user UUID"
// @Param        service_name  query     string  false  "Filter by service name"
// @Success      200           {array}   domain.Subscription
// @Failure      400           {object}  errorResponse
// @Failure      500           {object}  errorResponse
// @Router       /subscriptions [get]
func (h *SubscriptionHandler) List(w http.ResponseWriter, r *http.Request) {
	filter := domain.ListFilter{}

	if raw := r.URL.Query().Get("user_id"); raw != "" {
		id, err := parseUUID(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid user_id")
			return
		}
		filter.UserID = &id
	}
	if sn := r.URL.Query().Get("service_name"); sn != "" {
		filter.ServiceName = &sn
	}

	subs, err := h.svc.List(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if subs == nil {
		subs = []domain.Subscription{}
	}
	writeJSON(w, http.StatusOK, subs)
}

// Update godoc
// @Summary      Update a subscription
// @Description  Partially update a subscription record
// @Tags         subscriptions
// @Accept       json
// @Produce      json
// @Param        id    path      string                          true  "Subscription UUID"
// @Param        body  body      domain.UpdateSubscriptionInput  true  "Fields to update"
// @Success      200   {object}  domain.Subscription
// @Failure      400   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Router       /subscriptions/{id} [patch]
func (h *SubscriptionHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid subscription id")
		return
	}

	var in domain.UpdateSubscriptionInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	sub, err := h.svc.Update(r.Context(), id, in)
	if err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		if isValidationErr(err) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

// Delete godoc
// @Summary      Delete a subscription
// @Description  Delete a subscription record by its UUID
// @Tags         subscriptions
// @Param        id  path  string  true  "Subscription UUID"
// @Success      204
// @Failure      400  {object}  errorResponse
// @Failure      404  {object}  errorResponse
// @Failure      500  {object}  errorResponse
// @Router       /subscriptions/{id} [delete]
func (h *SubscriptionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid subscription id")
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		if errors.Is(err, postgres.ErrNotFound) {
			writeError(w, http.StatusNotFound, "subscription not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TotalCost godoc
// @Summary      Calculate total subscription cost
// @Description  Returns the total cost of subscriptions for the given period with optional filters
// @Tags         subscriptions
// @Produce      json
// @Param        start_period  query     string  true   "Period start (MM-YYYY)"
// @Param        end_period    query     string  true   "Period end (MM-YYYY)"
// @Param        user_id       query     string  false  "Filter by user UUID"
// @Param        service_name  query     string  false  "Filter by service name"
// @Success      200           {object}  domain.TotalCostResult
// @Failure      400           {object}  errorResponse
// @Failure      500           {object}  errorResponse
// @Router       /subscriptions/total-cost [get]
func (h *SubscriptionHandler) TotalCost(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	startPeriod, err := domain.ParseMonthDate(q.Get("start_period"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid start_period: "+err.Error())
		return
	}
	endPeriod, err := domain.ParseMonthDate(q.Get("end_period"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid end_period: "+err.Error())
		return
	}

	tcq := domain.TotalCostQuery{
		StartPeriod: startPeriod,
		EndPeriod:   endPeriod,
	}

	if raw := q.Get("user_id"); raw != "" {
		id, err := parseUUID(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid user_id")
			return
		}
		tcq.UserID = &id
	}
	if sn := q.Get("service_name"); sn != "" {
		tcq.ServiceName = &sn
	}

	result, err := h.svc.CalculateTotalCost(r.Context(), tcq)
	if err != nil {
		if isValidationErr(err) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// helpers

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func parseUUID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}

func isValidationErr(err error) bool {
	// Errors wrapping "validation:" prefix are user-facing
	return len(err.Error()) > 0 && containsPrefix(err.Error(), "validation:")
}

func containsPrefix(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	return s[:len(prefix)] == prefix
}
