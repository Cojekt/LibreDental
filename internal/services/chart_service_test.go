package services_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/LibreDental/libredental/internal/domain"
	"github.com/LibreDental/libredental/internal/services"
	"github.com/LibreDental/libredental/internal/storage/sqlite"
)

func TestChartService(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_chart_service.db")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open sqlite db: %v", err)
	}
	defer db.Close()

	auditDbPath := filepath.Join(tempDir, "test_audit_service.db")
	auditDb, err := sqlite.OpenAudit(auditDbPath)
	if err != nil {
		t.Fatalf("Failed to open sqlite audit db: %v", err)
	}
	defer auditDb.Close()

	auditRepo := sqlite.NewAuditRepository(auditDb)
	configRepo := sqlite.NewPracticeConfigRepository(db)
	if err := configRepo.SaveProvider(context.Background(), &domain.Provider{ID: "test_user", Name: "Test User", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	auditService := services.NewAuditService(auditRepo, configRepo)
	token, err := auditService.CreateSession("test_user", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	patientRepo := sqlite.NewPatientRepository(db)
	patientService := services.NewPatientService(patientRepo, auditService)

	chartRepo := sqlite.NewChartRepository(db)
	chartService := services.NewChartService(chartRepo, auditService)

	pat, err := patientService.CreatePatient(token, &domain.Patient{
		ID:        "pat_svc_1",
		FirstName: "Bob",
		LastName:  "Builder",
	})
	if err != nil {
		t.Fatalf("Failed to create patient: %v", err)
	}

	cond, err := chartService.SaveToothCondition(token, &domain.SaveToothConditionPayload{
		PatientID:   pat.ID,
		ToothNumber: 14,
		Surfaces:    []domain.ToothSurface{domain.SurfaceOcclusal},
		ADACode:     "D2391",
		Description: "1-Surface Posterior Composite",
		Status:      domain.ToothStatusTreatmentPlanned,
		Fee:         12000,
	})
	if err != nil {
		t.Fatalf("Failed to save condition: %v", err)
	}
	if cond.ID == "" {
		t.Errorf("Expected auto-generated ID for tooth condition")
	}

	chart, err := chartService.GetPatientChart(token, pat.ID)
	if err != nil {
		t.Fatalf("Failed to get chart: %v", err)
	}
	if len(chart.Conditions) != 1 {
		t.Fatalf("Expected 1 condition, got %d", len(chart.Conditions))
	}

	err = chartService.DeleteToothCondition(token, cond.ID)
	if err != nil {
		t.Fatalf("Failed to delete condition: %v", err)
	}

	emptyChart, err := chartService.GetPatientChart(token, pat.ID)
	if err != nil {
		t.Fatalf("Failed to get empty chart: %v", err)
	}
	if len(emptyChart.Conditions) != 0 {
		t.Errorf("Expected 0 conditions after deletion, got %d", len(emptyChart.Conditions))
	}

	if err := chartService.DeleteToothCondition(token, cond.ID); err == nil {
		t.Errorf("Expected error deleting an already-deleted/unknown condition ID")
	}

	if err := chartService.DeleteToothCondition("bogus-token", cond.ID); err != services.ErrUnauthorized {
		t.Fatalf("Expected ErrUnauthorized for DeleteToothCondition without a session, got %v", err)
	}
}

func TestChartService_AuditResourceIDs(t *testing.T) {
	tempDir := t.TempDir()
	db, err := sqlite.Open(filepath.Join(tempDir, "svc.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	auditDb, err := sqlite.OpenAudit(filepath.Join(tempDir, "audit.db"))
	if err != nil {
		t.Fatalf("open audit db: %v", err)
	}
	defer auditDb.Close()

	configRepo := sqlite.NewPracticeConfigRepository(db)
	if err := configRepo.SaveProvider(context.Background(), &domain.Provider{ID: "test_user", Name: "Test User", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	auditService := services.NewAuditService(sqlite.NewAuditRepository(auditDb), configRepo)
	token, err := auditService.CreateSession("test_user", "1234")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	patientService := services.NewPatientService(sqlite.NewPatientRepository(db), auditService)
	pat, err := patientService.CreatePatient(token, &domain.Patient{ID: "pat_chart_1", FirstName: "Bob", LastName: "Builder"})
	if err != nil {
		t.Fatalf("create patient: %v", err)
	}
	chartService := services.NewChartService(sqlite.NewChartRepository(db), auditService)

	cond, err := chartService.SaveToothCondition(token, &domain.SaveToothConditionPayload{
		PatientID: pat.ID, ToothNumber: 14,
		Surfaces: []domain.ToothSurface{domain.SurfaceOcclusal}, ADACode: "D2391",
		Status: domain.ToothStatusExisting,
	})
	if err != nil {
		t.Fatalf("save (create) condition: %v", err)
	}
	// Saving again with the same ID is an update, not an insert.
	if _, err := chartService.SaveToothCondition(token, &domain.SaveToothConditionPayload{
		ID: cond.ID, PatientID: pat.ID, ToothNumber: 14,
		Surfaces: []domain.ToothSurface{domain.SurfaceOcclusal}, ADACode: "D2392",
		Status: domain.ToothStatusExisting,
	}); err != nil {
		t.Fatalf("save (update) condition: %v", err)
	}
	if err := chartService.DeleteToothCondition(token, cond.ID); err != nil {
		t.Fatalf("delete condition: %v", err)
	}

	entries, err := auditService.GetAuditLogs(token, pat.ID, 100, "")
	if err != nil {
		t.Fatalf("get audit logs: %v", err)
	}
	for _, action := range []domain.AuditAction{domain.AuditActionCreate, domain.AuditActionUpdate, domain.AuditActionDelete} {
		var found *domain.AuditLogEntry
		for _, e := range entries {
			if e.Resource == "dental_chart" && e.Action == action {
				found = e
				break
			}
		}
		if found == nil {
			t.Fatalf("no dental_chart audit entry for action %s", action)
		}
		if found.ResourceID != cond.ID {
			t.Errorf("dental_chart %s audit resource_id = %q, want %q", action, found.ResourceID, cond.ID)
		}
	}
}
