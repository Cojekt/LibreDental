package services

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/LibreDental/libredental/internal/domain"
	"github.com/LibreDental/libredental/internal/storage"
	"github.com/google/uuid"
)

var ErrUnauthorized = errors.New("unauthorized: must be logged in to perform this action")

type AuditRepository interface {
	Query(ctx context.Context, patientID string, limit int, beforeID string) ([]*domain.AuditLogEntry, error)
	Log(ctx context.Context, entry *domain.AuditLogEntry) error
}

type AuditService struct {
	repo         AuditRepository
	providerRepo storage.PracticeConfigRepository
	mu           sync.RWMutex
	sessions     map[string]*domain.Provider
}

func NewAuditService(repo AuditRepository, providerRepo storage.PracticeConfigRepository) *AuditService {
	return &AuditService{
		repo:         repo,
		providerRepo: providerRepo,
		sessions:     make(map[string]*domain.Provider),
	}
}

func (s *AuditService) CreateSession(id string, pin string) (string, error) {
	if id == "" || pin == "" {
		return "", errors.New("id and pin are required")
	}
	if s.providerRepo == nil {
		return "", errors.New("provider repository not configured")
	}

	configService := NewPracticeConfigService(s.providerRepo, nil)
	provider, err := configService.VerifyProviderPin(id, pin)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Re-check the provider under the session lock before inserting. A
	// deactivation that lands between the verification above and here calls
	// destroySessionsForUser, which also takes this lock, so re-verifying here
	// serializes the two: either we still see the provider active and insert
	// before revocation runs (and it then removes this token), or the
	// deactivation's row update is already visible and we refuse.
	if _, err := configService.VerifyProviderPin(id, pin); err != nil {
		return "", err
	}
	token := uuid.NewString()
	s.sessions[token] = provider
	return token, nil
}

func (s *AuditService) DestroySession(token string) {
	if token == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

// destroySessionsForUser revokes every active session belonging to a provider.
// It is called when a provider is deactivated so a removed staff member can't
// keep acting (and keep being attributed in the audit trail) on an already-open
// session, especially in LAN server mode where the session token is all that
// gates the bound service methods.
func (s *AuditService) destroySessionsForUser(userID string) {
	if userID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, provider := range s.sessions {
		if provider != nil && provider.ID == userID {
			delete(s.sessions, token)
		}
	}
}

func (s *AuditService) GetSessionUser(token string) *domain.Provider {
	if token == "" {
		return nil
	}
	s.mu.RLock()
	provider := s.sessions[token]
	s.mu.RUnlock()

	return provider
}

func (s *AuditService) LogAction(token string, action domain.AuditAction, resource string, details string) error {
	return s.logResourceAction(token, action, resource, "", details)
}

// logResourceAction is LogAction with the affected record's ID, for non-patient resources such
// as clinic documents. Unexported for the same reason as logPatientResourceAction: an exported,
// Wails-bound audit writer would let any client in server mode forge entries.
func (s *AuditService) logResourceAction(token string, action domain.AuditAction, resource, resourceID, details string) error {
	user := s.GetSessionUser(token)
	if user == nil {
		return ErrUnauthorized
	}
	return s.repo.Log(context.Background(), &domain.AuditLogEntry{
		ID:         uuid.NewString(),
		Timestamp:  time.Now().UTC(),
		UserID:     user.ID,
		UserName:   user.Name,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Details:    details,
	})
}

func (s *AuditService) LogPatientAction(token string, action domain.AuditAction, patientID string, resource string, details string) error {
	user := s.GetSessionUser(token)
	if user == nil {
		return ErrUnauthorized
	}
	return s.logPatientActionAs(auditActor{id: user.ID, name: user.Name}, action, patientID, resource, "", details)
}

// logPatientResourceAction is LogPatientAction with the affected record's ID, so an entry can
// name which record of a patient changed. Unexported on purpose: Wails binds exported methods,
// and in LAN server mode a bound audit writer would let any client forge entries.
func (s *AuditService) logPatientResourceAction(token string, action domain.AuditAction, patientID, resource, resourceID, details string) error {
	user := s.GetSessionUser(token)
	if user == nil {
		return ErrUnauthorized
	}
	return s.logPatientActionAs(auditActor{id: user.ID, name: user.Name}, action, patientID, resource, resourceID, details)
}

// auditActor is who an audit entry is attributed to: a logged-in staff member, or a system
// actor (see domain.SystemActorPrefix).
type auditActor struct {
	id   string
	name string
}

func (s *AuditService) logPatientActionAs(actor auditActor, action domain.AuditAction, patientID, resource, resourceID, details string) error {
	entry := &domain.AuditLogEntry{
		ID:         uuid.NewString(),
		Timestamp:  time.Now().UTC(),
		UserID:     actor.id,
		UserName:   actor.name,
		PatientID:  patientID,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Details:    details,
	}

	return s.repo.Log(context.Background(), entry)
}

// logSystemPatientAction records an action LibreDental took on its own, with no staff member
// logged in. It is unexported so Wails does not bind it: in LAN server mode any client could
// otherwise write audit entries attributed to the system.
func (s *AuditService) logSystemPatientAction(actorID string, action domain.AuditAction, patientID, resource, resourceID, details string) error {
	if !domain.IsSystemActorID(actorID) {
		return fmt.Errorf("%w: %q is not a system actor ID", storage.ErrInvalidInput, actorID)
	}
	return s.logPatientActionAs(auditActor{id: actorID, name: domain.SystemActorName}, action, patientID, resource, resourceID, details)
}

// GetAuditLogs returns audit entries newest first. To page, pass the ID of the
// last entry of the previous page as beforeID; pass "" for the first page.
func (s *AuditService) GetAuditLogs(token string, patientID string, limit int, beforeID string) ([]*domain.AuditLogEntry, error) {
	if s.GetSessionUser(token) == nil {
		return nil, ErrUnauthorized
	}
	entries, err := s.repo.Query(context.Background(), patientID, limit, beforeID)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		e.SystemActor = domain.IsSystemActorID(e.UserID)
	}
	return entries, nil
}
