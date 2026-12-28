package services_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LibreDental/libredental/internal/domain"
	"github.com/LibreDental/libredental/internal/services"
	"github.com/LibreDental/libredental/internal/storage"
	"github.com/LibreDental/libredental/internal/storage/sqlite"
)

func TestTimecardService_ValidationAndErrors(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_timecard_svc.db")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open sqlite db: %v", err)
	}
	defer db.Close()

	configRepo := sqlite.NewPracticeConfigRepository(db)
	timecardRepo := sqlite.NewTimecardRepository(db)
	service := services.NewTimecardService(timecardRepo, configRepo, nil)
	ctx := context.Background()

	prov := &domain.Provider{
		ID:         "prov_svc_1",
		Name:       "Dr. Service",
		Role:       domain.RoleDentist,
		HourlyRate: 75,
		IsActive:   true,
	}
	if err := configRepo.SaveProvider(ctx, prov); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}

	t.Run("ClockIn duplicate active check", func(t *testing.T) {
		tc1, err := service.ClockIn("", "prov_svc_1")
		if err != nil {
			t.Fatalf("ClockIn failed: %v", err)
		}
		if tc1 == nil {
			t.Fatalf("Expected timecard on ClockIn, got nil")
		}

		// Second clock in should fail
		_, err = service.ClockIn("", "prov_svc_1")
		if err == nil {
			t.Fatalf("Expected error when clocking in twice, got nil")
		}

		// Clock out
		_, err = service.ClockOut("", "prov_svc_1")
		if err != nil {
			t.Fatalf("ClockOut failed: %v", err)
		}
	})

	t.Run("ListTimecards invalid date parsing", func(t *testing.T) {
		readService, readToken := newSessionTimecardService(t, db, timecardRepo)
		_, err := readService.ListTimecards(readToken, "prov_svc_1", "invalid-date", "")
		if err == nil {
			t.Errorf("Expected error for invalid start date, got nil")
		}

		_, err = readService.ListTimecards(readToken, "prov_svc_1", "", "invalid-date")
		if err == nil {
			t.Errorf("Expected error for invalid end date, got nil")
		}

		validDate := time.Now().Format(time.RFC3339)
		list, err := readService.ListTimecards(readToken, "prov_svc_1", validDate, validDate)
		if err != nil {
			t.Errorf("Expected success for valid dates, got %v", err)
		}
		if list == nil {
			t.Errorf("Expected non-nil slice from ListTimecards")
		}
	})

	t.Run("CreateManualTimecard validation", func(t *testing.T) {
		validDate := time.Now().Format(time.RFC3339)

		// Non-positive minutes
		err := service.CreateManualTimecard("", "prov_svc_1", 0, validDate)
		if err == nil {
			t.Errorf("Expected error for 0 minutes in CreateManualTimecard, got nil")
		}

		err = service.CreateManualTimecard("", "prov_svc_1", -30, validDate)
		if err == nil {
			t.Errorf("Expected error for negative minutes in CreateManualTimecard, got nil")
		}

		// Invalid date format
		err = service.CreateManualTimecard("", "prov_svc_1", 60, "not-a-date")
		if err == nil {
			t.Errorf("Expected error for invalid date format in CreateManualTimecard, got nil")
		}

		// Valid manual timecard
		err = service.CreateManualTimecard("", "prov_svc_1", 60, validDate)
		if err != nil {
			t.Errorf("Expected success for valid manual timecard, got %v", err)
		}
	})
}

// newSessionTimecardService wires the timecard service to a real audit service with a
// logged-in provider, so the session-gated reads can be exercised.
func newSessionTimecardService(t *testing.T, db *sqlite.DB, timecardRepo storage.TimecardRepository) (*services.TimecardService, string) {
	t.Helper()
	auditDb, err := sqlite.OpenAudit(filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatalf("Failed to open audit sqlite db: %v", err)
	}
	t.Cleanup(func() { auditDb.Close() })

	configRepo := sqlite.NewPracticeConfigRepository(db)
	if err := configRepo.SaveProvider(context.Background(), &domain.Provider{ID: "test_user", Name: "Test User", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	auditService := services.NewAuditService(sqlite.NewAuditRepository(auditDb), configRepo)
	token, err := auditService.CreateSession("test_user", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}
	return services.NewTimecardService(timecardRepo, configRepo, auditService), token
}

func TestTimecardService_ClockRequiresSession(t *testing.T) {
	tempDir := t.TempDir()

	db, err := sqlite.Open(filepath.Join(tempDir, "main.db"))
	if err != nil {
		t.Fatalf("Failed to open sqlite db: %v", err)
	}
	defer db.Close()

	auditDb, err := sqlite.OpenAudit(filepath.Join(tempDir, "audit.db"))
	if err != nil {
		t.Fatalf("Failed to open audit sqlite db: %v", err)
	}
	defer auditDb.Close()

	configRepo := sqlite.NewPracticeConfigRepository(db)
	auditService := services.NewAuditService(sqlite.NewAuditRepository(auditDb), configRepo)
	service := services.NewTimecardService(sqlite.NewTimecardRepository(db), configRepo, auditService)

	if err := configRepo.SaveProvider(context.Background(), &domain.Provider{
		ID: "prov_clock", Name: "Dr. Clock", Role: domain.RoleDentist, Pin: "1234", IsActive: true,
	}); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}

	if _, err := service.ClockIn("", "prov_clock"); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected ClockIn without session to be unauthorized, got %v", err)
	}
	if _, err := service.ClockOut("", "prov_clock"); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected ClockOut without session to be unauthorized, got %v", err)
	}
	if _, err := service.ClockIn("unknown-token", "prov_clock"); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected ClockIn with unknown token to be unauthorized, got %v", err)
	}
	if _, err := service.ClockOut("unknown-token", "prov_clock"); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected ClockOut with unknown token to be unauthorized, got %v", err)
	}

	token, err := auditService.CreateSession("prov_clock", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}
	if _, err := service.ClockIn(token, "prov_clock"); err != nil {
		t.Fatalf("Expected ClockIn with session to succeed, got %v", err)
	}
	if _, err := service.ClockOut(token, "prov_clock"); err != nil {
		t.Fatalf("Expected ClockOut with session to succeed, got %v", err)
	}
}

type wrappedNotFoundTimecardRepo struct {
	storage.TimecardRepository
}

func (wrappedNotFoundTimecardRepo) GetActiveTimecard(context.Context, string) (*domain.Timecard, error) {
	return nil, fmt.Errorf("lookup timecard: %w", storage.ErrNotFound)
}

func TestTimecardService_GetActiveTimecardWrappedNotFound(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatalf("Failed to open sqlite db: %v", err)
	}
	defer db.Close()

	service, token := newSessionTimecardService(t, db, wrappedNotFoundTimecardRepo{})

	tc, err := service.GetActiveTimecard(token, "prov_1")
	if err != nil {
		t.Fatalf("GetActiveTimecard with wrapped ErrNotFound: want nil error, got %v", err)
	}
	if tc != nil {
		t.Fatalf("GetActiveTimecard with wrapped ErrNotFound: want nil timecard, got %+v", tc)
	}
}

type wrappedNotFoundClockInRepo struct {
	storage.TimecardRepository
}

func (wrappedNotFoundClockInRepo) GetActiveTimecard(context.Context, string) (*domain.Timecard, error) {
	return nil, fmt.Errorf("lookup timecard: %w", storage.ErrNotFound)
}

type failingProviderListRepo struct {
	storage.PracticeConfigRepository
}

func (failingProviderListRepo) ListProviders(context.Context) ([]*domain.Provider, error) {
	return nil, errors.New("providers unavailable")
}

func TestTimecardService_ClockInWrappedNotFound(t *testing.T) {
	service := services.NewTimecardService(wrappedNotFoundClockInRepo{}, failingProviderListRepo{}, nil)

	_, err := service.ClockIn("", "prov_1")
	if err == nil || !strings.Contains(err.Error(), "failed to fetch providers") {
		t.Fatalf("ClockIn with wrapped ErrNotFound: want to reach provider lookup, got %v", err)
	}
}

func TestTimecardService_ReadsRequireSession(t *testing.T) {
	tempDir := t.TempDir()

	db, err := sqlite.Open(filepath.Join(tempDir, "main.db"))
	if err != nil {
		t.Fatalf("Failed to open sqlite db: %v", err)
	}
	defer db.Close()

	auditDb, err := sqlite.OpenAudit(filepath.Join(tempDir, "audit.db"))
	if err != nil {
		t.Fatalf("Failed to open audit sqlite db: %v", err)
	}
	defer auditDb.Close()

	configRepo := sqlite.NewPracticeConfigRepository(db)
	auditService := services.NewAuditService(sqlite.NewAuditRepository(auditDb), configRepo)
	service := services.NewTimecardService(sqlite.NewTimecardRepository(db), configRepo, auditService)

	if _, err := service.GetActiveTimecard("", "prov_read"); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected GetActiveTimecard without session to be unauthorized, got %v", err)
	}
	if _, err := service.ListTimecards("unknown-token", "prov_read", "", ""); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected ListTimecards with unknown token to be unauthorized, got %v", err)
	}
	if _, err := service.GetTotalOwed("", "prov_read"); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected GetTotalOwed without session to be unauthorized, got %v", err)
	}

	unwired := services.NewTimecardService(sqlite.NewTimecardRepository(db), configRepo, nil)
	if _, err := unwired.GetActiveTimecard("", "prov_read"); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("Expected GetActiveTimecard without an audit service to be unauthorized, got %v", err)
	}
}

func TestTimecardService_GetTotalOwedWithSession(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatalf("Failed to open sqlite db: %v", err)
	}
	defer db.Close()

	service, token := newSessionTimecardService(t, db, sqlite.NewTimecardRepository(db))
	total, err := service.GetTotalOwed(token, "prov_read")
	if err != nil {
		t.Fatalf("GetTotalOwed with a valid session: want no error, got %v", err)
	}
	if total != 0 {
		t.Fatalf("GetTotalOwed with no timecards: want 0, got %d", total)
	}
}
