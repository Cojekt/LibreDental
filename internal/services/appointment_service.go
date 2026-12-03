package services

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/LibreDental/libredental/internal/domain"
	"github.com/LibreDental/libredental/internal/storage"
)

type AppointmentService struct {
	repo         storage.AppointmentRepository
	auditService *AuditService
}

func NewAppointmentService(repo storage.AppointmentRepository, auditService *AuditService) *AppointmentService {
	return &AppointmentService{repo: repo, auditService: auditService}
}

func validAppointmentStatus(status domain.AppointmentStatus) bool {
	switch status {
	case domain.AppointmentStatusScheduled, domain.AppointmentStatusConfirmed,
		domain.AppointmentStatusArrived, domain.AppointmentStatusInChair,
		domain.AppointmentStatusComplete, domain.AppointmentStatusCancelled,
		domain.AppointmentStatusNoShow:
		return true
	}
	return false
}

// validateAppointment rejects appointments with a missing or inverted time range, or an
// unknown status. An empty status is accepted on create (the repository defaults it to
// scheduled); on update, keptStatus is the stored status, which is accepted unchanged so
// a legacy row with a blank or unrecognised status can still be edited.
func validateAppointment(a *domain.Appointment, isCreate bool, keptStatus domain.AppointmentStatus) error {
	if a.StartTime.IsZero() || a.EndTime.IsZero() {
		return fmt.Errorf("%w: appointment start and end times are required", storage.ErrInvalidInput)
	}
	if !a.EndTime.After(a.StartTime) {
		return fmt.Errorf("%w: appointment end time must be after its start time", storage.ErrInvalidInput)
	}
	if (isCreate && a.Status == "") || (!isCreate && a.Status == keptStatus) {
		return nil
	}
	if !validAppointmentStatus(a.Status) {
		return fmt.Errorf("%w: unknown appointment status %q", storage.ErrInvalidInput, a.Status)
	}
	return nil
}

func (s *AppointmentService) ListAppointments(token string, filter domain.AppointmentFilter) ([]*domain.Appointment, error) {
	if s.auditService.GetSessionUser(token) == nil {
		return nil, ErrUnauthorized
	}
	appts, err := s.repo.List(context.Background(), filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list appointments: %w", err)
	}
	if appts == nil {
		appts = []*domain.Appointment{}
	}
	_ = s.auditService.LogAction(token, domain.AuditActionRead, "appointment", "Listed appointments")
	return appts, nil
}

func (s *AppointmentService) GetAppointment(token string, id string) (*domain.Appointment, error) {
	if s.auditService.GetSessionUser(token) == nil {
		return nil, ErrUnauthorized
	}
	appt, err := s.repo.GetByID(context.Background(), id)
	if err != nil {
		return nil, fmt.Errorf("failed to get appointment: %w", err)
	}
	_ = s.auditService.LogPatientAction(token, domain.AuditActionRead, appt.PatientID, "appointment", "Viewed appointment")
	return appt, nil
}

func (s *AppointmentService) CreateAppointment(token string, a *domain.Appointment) (*domain.Appointment, error) {
	if s.auditService.GetSessionUser(token) == nil {
		return nil, ErrUnauthorized
	}
	if a == nil {
		return nil, fmt.Errorf("%w: appointment cannot be nil", storage.ErrInvalidInput)
	}
	if err := validateAppointment(a, true, ""); err != nil {
		return nil, err
	}
	if a.ID == "" {
		a.ID = "appt_" + uuid.NewString()
	}
	err := s.repo.Create(context.Background(), a)
	if err != nil {
		return nil, fmt.Errorf("failed to create appointment: %w", err)
	}
	if err := s.auditService.logPatientResourceAction(token, domain.AuditActionCreate, a.PatientID, "appointment", a.ID, "Created appointment"); err != nil {
		fmt.Printf("Warning: failed to log audit action: %v\n", err)
	}
	return a, nil
}

func (s *AppointmentService) UpdateAppointment(token string, a *domain.Appointment) (*domain.Appointment, error) {
	if s.auditService.GetSessionUser(token) == nil {
		return nil, ErrUnauthorized
	}
	if a == nil {
		return nil, fmt.Errorf("%w: appointment cannot be nil", storage.ErrInvalidInput)
	}
	existing, err := s.repo.GetByID(context.Background(), a.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get appointment: %w", err)
	}
	if err := validateAppointment(a, false, existing.Status); err != nil {
		return nil, err
	}
	return s.update(token, a)
}

func (s *AppointmentService) update(token string, a *domain.Appointment) (*domain.Appointment, error) {
	err := s.repo.Update(context.Background(), a)
	if err != nil {
		return nil, fmt.Errorf("failed to update appointment: %w", err)
	}
	if err := s.auditService.logPatientResourceAction(token, domain.AuditActionUpdate, a.PatientID, "appointment", a.ID, "Updated appointment"); err != nil {
		fmt.Printf("Warning: failed to log audit action: %v\n", err)
	}
	return a, nil
}

func (s *AppointmentService) DeleteAppointment(token string, id string) error {
	if s.auditService.GetSessionUser(token) == nil {
		return ErrUnauthorized
	}
	appt, err := s.repo.GetByID(context.Background(), id)
	if err != nil {
		return fmt.Errorf("failed to get appointment: %w", err)
	}
	err = s.repo.Delete(context.Background(), id)
	if err != nil {
		return fmt.Errorf("failed to delete appointment: %w", err)
	}
	if err := s.auditService.logPatientResourceAction(token, domain.AuditActionDelete, appt.PatientID, "appointment", appt.ID, "Deleted appointment"); err != nil {
		fmt.Printf("Warning: failed to log audit action: %v\n", err)
	}
	return nil
}

func (s *AppointmentService) UpdateAppointmentStatus(token string, id string, status string) (*domain.Appointment, error) {
	if s.auditService.GetSessionUser(token) == nil {
		return nil, ErrUnauthorized
	}
	if !validAppointmentStatus(domain.AppointmentStatus(status)) {
		return nil, fmt.Errorf("%w: unknown appointment status %q", storage.ErrInvalidInput, status)
	}
	appt, err := s.repo.GetByID(context.Background(), id)
	if err != nil {
		return nil, fmt.Errorf("failed to get appointment: %w", err)
	}
	appt.Status = domain.AppointmentStatus(status)
	// Only the status changes here, so skip time validation: a legacy appointment with a
	// bad time range must still be markable as completed/cancelled from the schedule.
	return s.update(token, appt)
}
