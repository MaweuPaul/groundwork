package routes

import (
	"net/http"

	"groundwork/internal/app"
	"groundwork/internal/middleware"
	"groundwork/internal/models"
)

// Protected: Authenticate has already run (see routes.go).
func registerShares(mux *http.ServeMux, a *app.App) {
	mux.Handle("POST /parcels/{id}/shares", middleware.RequireRole(models.RoleAssetHolder, http.HandlerFunc(a.Shares.Create)))
	mux.HandleFunc("GET /parcels/{id}/shares", a.Shares.List)
	mux.Handle("DELETE /parcels/{id}/shares/{share}", middleware.RequireRole(models.RoleAssetHolder, http.HandlerFunc(a.Shares.Revoke)))
}

// Public: anyone with a share link. Limited per caller so tokens can't be guessed at speed.
func registerPublicReports(mux *http.ServeMux, a *app.App) {
	l := a.Limits
	mux.Handle("GET /public/reports/{token}", middleware.RateLimit(l.PublicReport, l.ClientIP, http.HandlerFunc(a.Shares.Public)))
}
