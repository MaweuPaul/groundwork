package handler

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"groundwork/internal/httpx"
	"groundwork/internal/middleware"
	"groundwork/internal/repository"
	"net/http"
	"strings"
	"unicode/utf8"
)

func (h *ParcelHandler) Boundary(w http.ResponseWriter, r *http.Request) {
	id, ok := resolveRef(w, r, h.refs.ParcelID, "parcel not found")
	if !ok {
		return
	}
	p, err := h.service.GetParcelByIDForOwner(id, middleware.UserFrom(r.Context()).ID)
	if err != nil {
		httpx.WriteError(w, 500, "could not load boundary")
		return
	}
	if p == nil {
		httpx.WriteError(w, 404, "parcel not found")
		return
	}
	w.Header().Set("Content-Type", "application/geo+json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "attachment; filename=\"groundwork-"+p.ShortID+".geojson\"")
	json.NewEncoder(w).Encode(map[string]any{"type": "Feature", "id": p.ShortID, "geometry": p.Geometry,
		"properties": map[string]any{"name": p.Name, "area_ha": p.AreaHa}})
}

func (h *ParcelHandler) Review(w http.ResponseWriter, r *http.Request) {
	id, ok := resolveRef(w, r, h.refs.ParcelID, "parcel not found")
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	user := middleware.UserFrom(r.Context())
	var result any = map[string]bool{"ok": true}
	var err error
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		result, err = h.reviews.List(id, user.ID)
	} else {
		var req struct{ Username, Statement, Reason, Decision string }
		if httpx.DecodeJSON(w, r, &req) != nil {
			httpx.WriteError(w, 400, "invalid request")
			return
		}
		switch r.Pattern {
		case "POST /parcels/{id}/auditors", "DELETE /parcels/{id}/auditors":
			err = h.reviews.Access(id, user.ID, strings.TrimSpace(req.Username), r.Method == http.MethodPost)
		default:
			var claim uuid.UUID
			text := strings.TrimSpace(req.Statement)
			if r.PathValue("claim") != "" {
				claim, err = uuid.Parse(r.PathValue("claim"))
				if err != nil || claim == uuid.Nil || (req.Decision != "supported" && req.Decision != "unsupported" && req.Decision != "inconclusive") {
					httpx.WriteError(w, 400, "invalid claim or decision")
					return
				}
				text = strings.TrimSpace(req.Reason)
			} else {
				req.Decision = ""
			}
			if text == "" || utf8.RuneCountInString(text) > 2000 {
				httpx.WriteError(w, 400, "enter between 1 and 2000 characters")
				return
			}
			err = h.reviews.Submit(id, user.ID, claim, text, req.Decision)
		}
	}
	switch {
	case errors.Is(err, repository.ErrParcelNotFound):
		httpx.WriteError(w, 404, "parcel not found")
	case errors.Is(err, repository.ErrReviewConflict):
		httpx.WriteError(w, 409, err.Error())
	case errors.Is(err, repository.ErrUnknownAuditor):
		httpx.WriteError(w, 400, err.Error())
	case err != nil:
		httpx.WriteError(w, 500, "could not process review")
	default:
		httpx.WriteJSON(w, 200, result)
	}
}
