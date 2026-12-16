package routes

import (
	"net/http"

	"groundwork/internal/app"
	"groundwork/internal/middleware"
	"groundwork/internal/models"
)

// Protected: Authenticate has already run (see routes.go).
func registerParcels(mux *http.ServeMux, a *app.App) {
	mux.HandleFunc("GET /parcels/{id}/boundary.geojson", a.Parcels.Boundary)
	mux.HandleFunc("GET /parcels/{id}/reviews", a.Parcels.Review)
	for _, pattern := range []string{"POST /parcels/{id}/auditors", "DELETE /parcels/{id}/auditors", "POST /parcels/{id}/claims"} {
		mux.Handle(pattern, middleware.RequireRole(models.RoleAssetHolder, http.HandlerFunc(a.Parcels.Review)))
	}
	mux.Handle("POST /parcels/{id}/claims/{claim}/verdicts", middleware.RequireRole(models.RoleAuditor, http.HandlerFunc(a.Parcels.Review)))
	mux.HandleFunc("GET /parcels", a.Parcels.List)
	mux.HandleFunc("GET /parcels/{id}", a.Parcels.Get)
	mux.Handle("POST /parcels", middleware.RequireRole(models.RoleAssetHolder, http.HandlerFunc(a.Parcels.Create)))
}
