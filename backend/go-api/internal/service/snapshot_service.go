package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"groundwork/internal/models"
	"groundwork/internal/repository"

	"github.com/google/uuid"
)

// ErrUnknownMethodology means no methodology has that slug and version.
var ErrUnknownMethodology = errors.New("unknown methodology or version")

// ValidationError is a problem with the request the client can fix; Message is safe to show.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

// maxSnapshotRange keeps one Earth Engine job to at most a year of imagery.
const maxSnapshotRange = 366 * 24 * time.Hour

type CreateSnapshotInput struct {
	ParcelID           uuid.UUID
	OwnerID            uuid.UUID
	Methodology        string // slug, e.g. "ndvi-s2-median"
	MethodologyVersion string // required; never defaults to the latest
	DateStart          string // YYYY-MM-DD
	DateEnd            string // YYYY-MM-DD
	// Optional; any the methodology takes but the request leaves out get their defaults.
	Parameters map[string]float64
}

type SnapshotService interface {
	CreateSnapshot(in CreateSnapshotInput) (uuid.UUID, error)
	GetSnapshot(id, ownerID uuid.UUID) (*repository.SnapshotDetail, error)
	GetArtifact(id, ownerID uuid.UUID, key string) (*repository.Artifact, error)
	ListParcelSnapshots(parcelID, ownerID uuid.UUID) ([]repository.SnapshotSummary, error)
	ListMethodologies(ownerID uuid.UUID) ([]models.Methodology, error)
	CreateSeries(in CreateSeriesInput) (repository.SeriesRef, error)
	ListParcelSeries(parcelID, ownerID uuid.UUID) ([]repository.SeriesSummary, error)
	CreateGroup(in CreateGroupInput) (repository.GroupRef, error)
	ListParcelGroups(parcelID, ownerID uuid.UUID) ([]repository.GroupSummary, error)
	VerifyParcel(parcelID, ownerID uuid.UUID) (*repository.ChainCheck, error)
	ExportParcel(parcelID, ownerID uuid.UUID) (*repository.AuditExport, error)
}

type snapshotService struct {
	snapshots     repository.SnapshotRepository
	methodologies repository.MethodologyRepository
	limits        repository.Limits
	now           func() time.Time
}

func NewSnapshotService(snapshots repository.SnapshotRepository, methodologies repository.MethodologyRepository, limits repository.Limits) SnapshotService {
	return &snapshotService{snapshots: snapshots, methodologies: methodologies, limits: limits, now: time.Now}
}

// VerifyParcel returns repository.ErrParcelNotFound for someone else's parcel.
func (s *snapshotService) VerifyParcel(parcelID, ownerID uuid.UUID) (*repository.ChainCheck, error) {
	return s.snapshots.VerifyParcelForOwner(parcelID, ownerID)
}

// ExportParcel returns repository.ErrParcelNotFound for someone else's parcel.
func (s *snapshotService) ExportParcel(parcelID, ownerID uuid.UUID) (*repository.AuditExport, error) {
	return s.snapshots.ExportParcelForOwner(parcelID, ownerID)
}

// GetArtifact returns one of the snapshot's artifacts, or nil when there is none or it isn't the owner's.
func (s *snapshotService) GetArtifact(id, ownerID uuid.UUID, key string) (*repository.Artifact, error) {
	return s.snapshots.ArtifactForOwner(id, ownerID, key)
}

// GetSnapshot returns nil, nil when the snapshot doesn't exist or isn't the owner's.
func (s *snapshotService) GetSnapshot(id, ownerID uuid.UUID) (*repository.SnapshotDetail, error) {
	return s.snapshots.GetByIDForOwner(id, ownerID)
}

// ListParcelSnapshots returns repository.ErrParcelNotFound for someone else's parcel.
func (s *snapshotService) ListParcelSnapshots(parcelID, ownerID uuid.UUID) ([]repository.SnapshotSummary, error) {
	return s.snapshots.ListByParcelForOwner(parcelID, ownerID)
}

func (s *snapshotService) ListMethodologies(ownerID uuid.UUID) ([]models.Methodology, error) {
	return s.methodologies.List(ownerID)
}

// CreateSnapshot validates the request and queues the snapshot. The job is picked
// up by the Python worker; the caller gets the snapshot id straight away.
func (s *snapshotService) CreateSnapshot(in CreateSnapshotInput) (uuid.UUID, error) {
	slug := strings.TrimSpace(in.Methodology)
	version := strings.TrimSpace(in.MethodologyVersion)
	if slug == "" || version == "" {
		return uuid.Nil, &ValidationError{"methodology and methodology_version are required"}
	}

	m, err := s.loadMethodology(slug, version)
	if err != nil {
		return uuid.Nil, err
	}

	var start, end time.Time
	if m.Windowless {
		// Any dates in the request are ignored: the snapshot records the day it was read.
		start, end = s.today(), s.today()
	} else if start, end, err = s.parseDates(in.DateStart, in.DateEnd, true); err != nil {
		return uuid.Nil, err
	}

	params, err := s.checkMethodology(m, start, end, in.Parameters)
	if err != nil {
		return uuid.Nil, err
	}

	return s.snapshots.CreateWithJob(repository.NewSnapshot{
		ParcelID:           in.ParcelID,
		OwnerID:            in.OwnerID,
		MethodologyID:      m.ID,
		MethodologyVersion: m.Version,
		DateStart:          start,
		DateEnd:            end,
		Parameters:         params,
		Limits:             s.limits,
	})
}

func (s *snapshotService) loadMethodology(slug, version string) (*models.Methodology, error) {
	m, err := s.methodologies.GetBySlugVersion(slug, version)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, ErrUnknownMethodology
	}
	return m, nil
}

// windowedMethodology loads a methodology for a series or combined run, which are built on
// date windows, so a windowless one is refused.
func (s *snapshotService) windowedMethodology(slug, version, use string) (*models.Methodology, error) {
	m, err := s.loadMethodology(slug, version)
	if err != nil {
		return nil, err
	}
	if m.Windowless {
		return nil, &ValidationError{fmt.Sprintf("%s takes no date range, so it can't be part of a %s", m.Name, use)}
	}
	return m, nil
}

// checkMethodology checks the request against the methodology: its data must cover the whole
// window, and the parameters are resolved with their defaults.
func (s *snapshotService) checkMethodology(m *models.Methodology, start, end time.Time, given map[string]float64) (repository.Parameters, error) {
	if start.Before(m.DataStart) {
		return nil, &ValidationError{
			fmt.Sprintf("date_start cannot be before %s, the first day of data for %s", m.DataStart.Format(time.DateOnly), m.Name),
		}
	}
	if m.DataEnd != nil && end.After(*m.DataEnd) {
		return nil, &ValidationError{
			fmt.Sprintf("date_end cannot be after %s, the latest day %s has data for so far", m.DataEnd.Format(time.DateOnly), m.Name),
		}
	}
	return s.resolveParameters(m.ID, given)
}

func (s *snapshotService) today() time.Time {
	now := s.now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// resolveParameters checks the request's parameters against the methodology's and fills in
// defaults. The database checks the same rules on insert; this gives the client a clear message.
func (s *snapshotService) resolveParameters(methodologyID uuid.UUID, given map[string]float64) (repository.Parameters, error) {
	specs, err := s.methodologies.Parameters(methodologyID)
	if err != nil {
		return nil, err
	}

	known := make(map[string]bool, len(specs))
	for _, spec := range specs {
		known[spec.Name] = true
	}
	var unknown []string
	for name := range given {
		if !known[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, &ValidationError{fmt.Sprintf("unknown parameter %q for this methodology", unknown[0])}
	}

	resolved := make(repository.Parameters, len(specs))
	for _, spec := range specs {
		value, ok := given[spec.Name]
		if !ok {
			value = spec.Default
		}
		if value < spec.Min || value > spec.Max {
			return nil, &ValidationError{fmt.Sprintf("%s must be between %g and %g", spec.Name, spec.Min, spec.Max)}
		}
		resolved[spec.Name] = value
	}
	return resolved, nil
}

// limitRange caps the range at a year; a series range can be longer because each window is short.
func (s *snapshotService) parseDates(rawStart, rawEnd string, limitRange bool) (time.Time, time.Time, error) {
	start, err := time.Parse(time.DateOnly, strings.TrimSpace(rawStart))
	if err != nil {
		return time.Time{}, time.Time{}, &ValidationError{"date_start must be a date in YYYY-MM-DD format"}
	}
	end, err := time.Parse(time.DateOnly, strings.TrimSpace(rawEnd))
	if err != nil {
		return time.Time{}, time.Time{}, &ValidationError{"date_end must be a date in YYYY-MM-DD format"}
	}

	today := s.today()

	switch {
	case end.Before(start):
		return time.Time{}, time.Time{}, &ValidationError{"date_end must be on or after date_start"}
	case end.After(today):
		return time.Time{}, time.Time{}, &ValidationError{"date_end cannot be in the future"}
	case limitRange && end.Sub(start) > maxSnapshotRange:
		return time.Time{}, time.Time{}, &ValidationError{"the date range cannot be longer than one year"}
	}

	return start, end, nil
}
