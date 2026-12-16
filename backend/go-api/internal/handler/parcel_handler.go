package handler

import (
	"errors"
	"net/http"
	"strings"

	"gorm.io/datatypes"

	"groundwork/internal/httpx"
	"groundwork/internal/logging"
	"groundwork/internal/middleware"
	"groundwork/internal/models"
	"groundwork/internal/repository"
	"groundwork/internal/service"
)

type ParcelHandler struct {
	reviews *repository.Reviews
	service service.ParcelService
	refs    service.RefService
}

func NewParcelHandler(service service.ParcelService, refs service.RefService, reviews *repository.Reviews) *ParcelHandler {
	return &ParcelHandler{service: service, refs: refs, reviews: reviews}
}

// What a client may send. ID, owner, area and timestamps are never taken from the body.
type createParcelRequest struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Geometry    datatypes.JSON `json:"geometry"`
	Metadata    datatypes.JSON `json:"metadata"`
}

func (h *ParcelHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createParcelRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if strings.TrimSpace(req.Name) == "" || len(req.Geometry) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "name and geometry are required")
		return
	}

	// metadata is NOT NULL in the database; an omitted field would be sent as NULL.
	if len(req.Metadata) == 0 {
		req.Metadata = datatypes.JSON("{}")
	}

	parcel := models.Parcel{
		Name:        strings.TrimSpace(req.Name),
		Description: req.Description,
		Geometry:    req.Geometry,
		Metadata:    req.Metadata,
	}

	user := middleware.UserFrom(r.Context())
	err := h.service.CreateParcel(user.ID, &parcel)
	if errors.Is(err, repository.ErrInvalidGeometry) {
		httpx.WriteError(w, http.StatusBadRequest, "geometry must be a valid Polygon or MultiPolygon with no self-intersections or overlapping pieces")
		return
	}
	if err != nil {
		logging.From(r.Context()).Error("parcels: create", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, parcel)
}

func (h *ParcelHandler) List(w http.ResponseWriter, r *http.Request) {
	user := middleware.UserFrom(r.Context())
	parcels, err := h.service.ListParcels(user.ID)
	if err != nil {
		logging.From(r.Context()).Error("parcels: list", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, parcels)
}

// Get returns 404 both for a missing parcel and for someone else's, so IDs can't be probed.
// {id} is the parcel's UUID or short ID.
func (h *ParcelHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := resolveRef(w, r, h.refs.ParcelID, "parcel not found")
	if !ok {
		return
	}

	user := middleware.UserFrom(r.Context())
	parcel, err := h.service.GetParcelByIDForOwner(id, user.ID)
	if err != nil {
		logging.From(r.Context()).Error("parcels: get", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if parcel == nil {
		httpx.WriteError(w, http.StatusNotFound, "parcel not found")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, parcel)
}
