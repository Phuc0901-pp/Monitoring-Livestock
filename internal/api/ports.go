package api

import (
	"time"

	"livestock-monitor/internal/domain"
	"livestock-monitor/internal/simulator"
)

// FarmRepository defines the persistence/query port required by the HTTP layer.
// Defining this interface in package api decouples HTTP handlers from concrete
// storage implementations (e.g., in-memory simulator vs PostgreSQL/TimescaleDB).
type FarmRepository interface {
	FarmExists(farmID string) bool
	Overview(allowedFarms map[string]bool) domain.OverviewResponse
	ListHeats(allowedFarms map[string]bool, farmID, urgency string) []domain.HeatEvent
	ListReproIssues(allowedFarms map[string]bool, farmID, issueType string) []domain.ReproIssue
	ListHealthAlerts(allowedFarms map[string]bool, farmID string, suspectedInjury *bool, triageState string) []domain.HealthAlert
	UpdateHealthTriage(id, actorID string, actorRole domain.Role, req domain.TriageUpdateRequest, allowedFarms map[string]bool) (domain.HealthAlert, domain.HealthAlert, error)
	ListDevices(allowedFarms map[string]bool, farmID, state, kind string) simulator.DevicesResponse
	ListTickets(allowedFarms map[string]bool, farmID string) []domain.MaintenanceTicket
	CreateTicket(req domain.CreateTicketRequest, allowedFarms map[string]bool) (domain.MaintenanceTicket, error)
	ListAlerts(allowedFarms map[string]bool, farmID, severity string) []domain.CorrelatedAlert
	AcknowledgeAlert(id string, allowedFarms map[string]bool) (domain.CorrelatedAlert, domain.CorrelatedAlert, error)
	IngestTelemetry(p domain.TelemetryIngestPayload, allowedFarms map[string]bool) (*domain.ActiveTag, domain.ActiveTag, error)
	ListActivity(allowedFarms map[string]bool, farmID, query string) ([]domain.AnimalActivity, []domain.GroupActivitySummary)
	ListHerd(allowedFarms map[string]bool, farmID, query, reproStatus string) ([]domain.Animal, map[string]int)
	GetAnimalProfile(allowedFarms map[string]bool, vid string) (domain.AnimalProfileResponse, error)
	GetAnimalProfileWithWindow(allowedFarms map[string]bool, vid string, rangeDays int, endDate time.Time) (domain.AnimalProfileResponse, error)
	ListEvents(allowedFarms map[string]bool, farmID string) []domain.AnimalEvent
	CreateAnimalEvent(actorID string, req domain.CreateEventRequest, allowedFarms map[string]bool) (domain.AnimalEvent, error)
}
