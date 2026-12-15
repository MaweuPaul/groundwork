package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"groundwork/internal/httpx"
	"groundwork/internal/logging"
	"groundwork/internal/middleware"
	"groundwork/internal/repository"
	"groundwork/internal/service"
)

type ShareHandler struct {
	service service.ShareService
	refs    service.RefService
}

func NewShareHandler(service service.ShareService, refs service.RefService) *ShareHandler {
	return &ShareHandler{service: service, refs: refs}
}

func (h *ShareHandler) writeError(w http.ResponseWriter, r *http.Request, err error, action string) {
	switch {
	case errors.Is(err, repository.ErrParcelNotFound):
		httpx.WriteError(w, http.StatusNotFound, "parcel not found")
	case errors.Is(err, repository.ErrShareNotFound):
		httpx.WriteError(w, http.StatusNotFound, "share not found")
	case errors.Is(err, repository.ErrNothingToShare):
		httpx.WriteError(w, http.StatusConflict, "this parcel has no sealed records to share yet")
	case errors.Is(err, repository.ErrChainBroken):
		httpx.WriteError(w, http.StatusConflict, "this parcel's records fail their chain check, so its report can't be shared")
	default:
		logging.From(r.Context()).Error("shares: "+action, "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
	}
}

func (h *ShareHandler) Create(w http.ResponseWriter, r *http.Request) {
	parcelID, ok := resolveRef(w, r, h.refs.ParcelID, "parcel not found")
	if !ok {
		return
	}
	share, err := h.service.Create(parcelID, middleware.UserFrom(r.Context()).ID)
	if err != nil {
		h.writeError(w, r, err, "create")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, share)
}

func (h *ShareHandler) List(w http.ResponseWriter, r *http.Request) {
	parcelID, ok := resolveRef(w, r, h.refs.ParcelID, "parcel not found")
	if !ok {
		return
	}
	shares, err := h.service.List(parcelID, middleware.UserFrom(r.Context()).ID)
	if err != nil {
		h.writeError(w, r, err, "list")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, shares)
}

func (h *ShareHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	parcelID, ok := resolveRef(w, r, h.refs.ParcelID, "parcel not found")
	if !ok {
		return
	}
	shareID, err := uuid.Parse(r.PathValue("share"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "share not found")
		return
	}
	if err := h.service.Revoke(parcelID, shareID, middleware.UserFrom(r.Context()).ID); err != nil {
		h.writeError(w, r, err, "revoke")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Public serves a shared report to anyone with the link. The chain is rechecked on every
// request, so the answer is never cached.
func (h *ShareHandler) Public(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	report, err := h.service.Public(r.PathValue("token"))
	switch {
	case errors.Is(err, repository.ErrShareNotFound):
		httpx.WriteError(w, http.StatusNotFound, "report not found")
	case errors.Is(err, repository.ErrShareRevoked):
		httpx.WriteError(w, http.StatusGone, "the owner has turned this link off")
	case err != nil:
		logging.From(r.Context()).Error("shares: public", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
	default:
		httpx.WriteJSON(w, http.StatusOK, report)
	}
}
