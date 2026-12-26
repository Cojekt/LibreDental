package services

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/LibreDental/libredental/internal/domain"
	"github.com/LibreDental/libredental/internal/storage"
	"github.com/LibreDental/libredental/internal/storage/sqlite"
)

func init() {
	keyring.MockInit()
}

func TestBillingService_ProcedureCodesAndChartClaim(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_billing_service.db")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	defer db.Close()

	auditDb, err := sqlite.OpenAudit(filepath.Join(tmpDir, "test_billing_audit.db"))
	if err != nil {
		t.Fatalf("Failed to open audit db: %v", err)
	}
	defer auditDb.Close()

	ctx := context.Background()
	patientRepo := sqlite.NewPatientRepository(db)
	chartRepo := sqlite.NewChartRepository(db)
	claimRepo := sqlite.NewClaimRepository(db)

	auditRepo := sqlite.NewAuditRepository(auditDb)
	configRepo := sqlite.NewPracticeConfigRepository(db)
	err = configRepo.SaveProvider(ctx, &domain.Provider{ID: "prov_1", Name: "Test Prov", Pin: "1234", IsActive: true})
	if err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	auditSvc := NewAuditService(auditRepo, configRepo)
	token, err := auditSvc.CreateSession("prov_1", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	paymentRepo := sqlite.NewPaymentRepository(db)
	bundleRepo := sqlite.NewBundleRepository(db)
	procRepo := sqlite.NewProcedureRepository(db)

	secretsSvc := NewSecretsService()
	billingSvc := NewBillingService(claimRepo, paymentRepo, bundleRepo, procRepo, procRepo, chartRepo, patientRepo, sqlite.NewPracticeConfigRepository(db), secretsSvc, auditSvc)

	// Create test patient
	patient := &domain.Patient{
		ID:          "pat_test_1",
		FirstName:   "Jane",
		LastName:    "Doe",
		DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Sex:         domain.SexFemale,
		Status:      domain.StatusActive,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := patientRepo.Create(ctx, patient); err != nil {
		t.Fatalf("Failed to create patient: %v", err)
	}

	// 1. Test ListProcedureCodes for US
	codes, err := billingSvc.ListProcedureCodes("US", "")
	if err != nil {
		t.Fatalf("Failed to list procedure codes: %v", err)
	}
	if len(codes) == 0 {
		t.Fatalf("Expected seeded procedure codes for US")
	}

	// 2. Add tooth condition to chart for patient
	cond := &domain.ToothCondition{
		ID:          "cond_test_1",
		PatientID:   "pat_test_1",
		ToothNumber: 14,
		Surfaces:    []domain.ToothSurface{domain.SurfaceMesial, domain.SurfaceOcclusal},
		ADACode:     "D2392",
		Description: "2-Surface Composite Resin",
		Status:      domain.ToothStatusTreatmentPlanned,
		Fee:         18500,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if _, err := chartRepo.SaveCondition(ctx, cond); err != nil {
		t.Fatalf("Failed to save tooth condition: %v", err)
	}

	// 3. Test CreateClaimFromChartConditions
	claim, err := billingSvc.CreateClaimFromChartConditions(token, "pat_test_1", "prov_1", []string{"cond_test_1"})
	if err != nil {
		t.Fatalf("Failed to create claim from chart condition: %v", err)
	}

	if claim == nil || len(claim.LineItems) != 1 {
		t.Fatalf("Expected 1 line item in generated claim")
	}
	if claim.LineItems[0].ADACode != "D2392" || claim.LineItems[0].Fee != 18500 {
		t.Errorf("Unexpected line item values: %+v", claim.LineItems[0])
	}

	// Verify chart condition status was updated to completed
	chart, err := chartRepo.GetChart(ctx, "pat_test_1")
	if err != nil {
		t.Fatalf("Failed to get updated chart: %v", err)
	}
	if len(chart.Conditions) == 0 || chart.Conditions[0].Status != domain.ToothStatusCompleted {
		t.Errorf("Expected condition status to be completed, got %s", chart.Conditions[0].Status)
	}

	logs, err := auditRepo.Query(ctx, "pat_test_1", 50, "")
	if err != nil {
		t.Fatalf("Failed to query audit logs: %v", err)
	}
	foundChartUpdate := false
	for _, l := range logs {
		if l.Resource == "dental_chart" && l.Action == domain.AuditActionUpdate {
			foundChartUpdate = true
		}
	}
	if !foundChartUpdate {
		t.Errorf("Expected an audit entry for the chart condition being marked completed")
	}

	// 4. Billing the same condition again must not produce a duplicate claim
	if _, err := billingSvc.CreateClaimFromChartConditions(token, "pat_test_1", "prov_1", []string{"cond_test_1"}); !errors.Is(err, storage.ErrInvalidInput) {
		t.Errorf("Expected ErrInvalidInput when re-billing an already billed condition, got %v", err)
	}

	// A mix of billed and unbilled conditions only bills the new one
	cond2 := &domain.ToothCondition{
		ID:          "cond_test_2",
		PatientID:   "pat_test_1",
		ToothNumber: 3,
		ADACode:     "D2391",
		Description: "1-Surface Composite Resin",
		Status:      domain.ToothStatusTreatmentPlanned,
		Fee:         14000,
	}
	if _, err := chartRepo.SaveCondition(ctx, cond2); err != nil {
		t.Fatalf("Failed to save second tooth condition: %v", err)
	}
	claim2, err := billingSvc.CreateClaimFromChartConditions(token, "pat_test_1", "prov_1", []string{"cond_test_1", "cond_test_2"})
	if err != nil {
		t.Fatalf("Failed to create claim for unbilled condition: %v", err)
	}
	if len(claim2.LineItems) != 1 || claim2.LineItems[0].ToothConditionID != "cond_test_2" {
		t.Errorf("Expected only cond_test_2 to be billed, got %+v", claim2.LineItems)
	}

	claims, err := claimRepo.List(ctx, "pat_test_1")
	if err != nil {
		t.Fatalf("Failed to list claims: %v", err)
	}
	if len(claims) != 2 {
		t.Errorf("Expected 2 claims total, got %d", len(claims))
	}
}

func TestBillingService_CreateClaimStampsPatientInsurance(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_billing_service_insurance.db")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	defer db.Close()

	auditDb, err := sqlite.OpenAudit(filepath.Join(tmpDir, "test_billing_service_insurance_audit.db"))
	if err != nil {
		t.Fatalf("Failed to open audit db: %v", err)
	}
	defer auditDb.Close()

	ctx := context.Background()
	patientRepo := sqlite.NewPatientRepository(db)
	chartRepo := sqlite.NewChartRepository(db)
	claimRepo := sqlite.NewClaimRepository(db)
	paymentRepo := sqlite.NewPaymentRepository(db)
	bundleRepo := sqlite.NewBundleRepository(db)
	procRepo := sqlite.NewProcedureRepository(db)
	auditRepo := sqlite.NewAuditRepository(auditDb)
	configRepo := sqlite.NewPracticeConfigRepository(db)

	if err := configRepo.SaveProvider(ctx, &domain.Provider{ID: "prov_1", Name: "Test Prov", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	auditSvc := NewAuditService(auditRepo, configRepo)
	token, err := auditSvc.CreateSession("prov_1", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	secretsSvc := NewSecretsService()
	billingSvc := NewBillingService(claimRepo, paymentRepo, bundleRepo, procRepo, procRepo, chartRepo, patientRepo, sqlite.NewPracticeConfigRepository(db), secretsSvc, auditSvc)

	insuredPatient := &domain.Patient{
		ID:                    "pat_insured",
		FirstName:             "Insured",
		LastName:              "Patient",
		DateOfBirth:           time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Sex:                   domain.SexFemale,
		Status:                domain.StatusActive,
		InsuranceCarrier:      "Delta Dental",
		InsurancePolicyNumber: "POL-123",
		InsuranceGroupNumber:  "GRP-456",
		CreatedAt:             time.Now().UTC(),
		UpdatedAt:             time.Now().UTC(),
	}
	if err := patientRepo.Create(ctx, insuredPatient); err != nil {
		t.Fatalf("Failed to create insured patient: %v", err)
	}

	uninsuredPatient := &domain.Patient{
		ID:          "pat_uninsured",
		FirstName:   "Uninsured",
		LastName:    "Patient",
		DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Sex:         domain.SexMale,
		Status:      domain.StatusActive,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := patientRepo.Create(ctx, uninsuredPatient); err != nil {
		t.Fatalf("Failed to create uninsured patient: %v", err)
	}

	// A claim for an insured patient with no insurance fields set should be
	// stamped with the patient's on-file insurance, and that stamping should
	// be persisted, not just reflected in the returned object.
	claim, err := billingSvc.CreateClaim(token, &domain.Claim{
		PatientID:     "pat_insured",
		ProviderID:    "prov_1",
		DateOfService: "2026-01-01",
	})
	if err != nil {
		t.Fatalf("Failed to create claim: %v", err)
	}
	if claim.InsuranceCarrier != "Delta Dental" || claim.PolicyNumber != "POL-123" || claim.GroupNumber != "GRP-456" {
		t.Errorf("Expected claim to be stamped with patient insurance, got %+v", claim)
	}
	persistedClaim, err := claimRepo.GetByID(ctx, claim.ID)
	if err != nil {
		t.Fatalf("Failed to fetch persisted claim: %v", err)
	}
	if persistedClaim.InsuranceCarrier != "Delta Dental" || persistedClaim.PolicyNumber != "POL-123" || persistedClaim.GroupNumber != "GRP-456" {
		t.Errorf("Expected persisted claim to be stamped with patient insurance, got %+v", persistedClaim)
	}

	// A claim with insurance fields already supplied by the caller should not
	// be overwritten by the patient's on-file insurance.
	explicitClaim, err := billingSvc.CreateClaim(token, &domain.Claim{
		PatientID:        "pat_insured",
		ProviderID:       "prov_1",
		DateOfService:    "2026-01-01",
		InsuranceCarrier: "Cigna",
	})
	if err != nil {
		t.Fatalf("Failed to create claim with explicit insurance: %v", err)
	}
	if explicitClaim.InsuranceCarrier != "Cigna" || explicitClaim.PolicyNumber != "" {
		t.Errorf("Expected caller-supplied insurance to be preserved, got %+v", explicitClaim)
	}

	// A claim for a patient with no insurance on file should be left blank.
	uninsuredClaim, err := billingSvc.CreateClaim(token, &domain.Claim{
		PatientID:     "pat_uninsured",
		ProviderID:    "prov_1",
		DateOfService: "2026-01-01",
	})
	if err != nil {
		t.Fatalf("Failed to create claim for uninsured patient: %v", err)
	}
	if uninsuredClaim.InsuranceCarrier != "" {
		t.Errorf("Expected no insurance to be stamped, got %+v", uninsuredClaim)
	}

	// A claim for an insured patient with insurance fields deliberately
	// cleared (InsuranceDirty set) should not be re-stamped.
	clearedClaim, err := billingSvc.CreateClaim(token, &domain.Claim{
		PatientID:      "pat_insured",
		ProviderID:     "prov_1",
		DateOfService:  "2026-01-01",
		InsuranceDirty: true,
	})
	if err != nil {
		t.Fatalf("Failed to create claim with cleared insurance: %v", err)
	}
	if clearedClaim.InsuranceCarrier != "" || clearedClaim.PolicyNumber != "" || clearedClaim.GroupNumber != "" {
		t.Errorf("Expected deliberately cleared insurance to be preserved, got %+v", clearedClaim)
	}
	persistedClearedClaim, err := claimRepo.GetByID(ctx, clearedClaim.ID)
	if err != nil {
		t.Fatalf("Failed to fetch persisted cleared claim: %v", err)
	}
	if persistedClearedClaim.InsuranceCarrier != "" || persistedClearedClaim.PolicyNumber != "" || persistedClearedClaim.GroupNumber != "" {
		t.Errorf("Expected persisted cleared claim to have no insurance, got %+v", persistedClearedClaim)
	}
}

func TestBillingService_BundlesAndFeeSchedulesRequireAuth(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_billing_service_bundles.db")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	patientRepo := sqlite.NewPatientRepository(db)
	chartRepo := sqlite.NewChartRepository(db)
	claimRepo := sqlite.NewClaimRepository(db)
	paymentRepo := sqlite.NewPaymentRepository(db)
	bundleRepo := sqlite.NewBundleRepository(db)
	procRepo := sqlite.NewProcedureRepository(db)
	auditRepo := sqlite.NewAuditRepository(db)
	configRepo := sqlite.NewPracticeConfigRepository(db)

	if err := configRepo.SaveProvider(ctx, &domain.Provider{ID: "prov_1", Name: "Test Prov", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	auditSvc := NewAuditService(auditRepo, configRepo)
	token, err := auditSvc.CreateSession("prov_1", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	secretsSvc := NewSecretsService()
	billingSvc := NewBillingService(claimRepo, paymentRepo, bundleRepo, procRepo, procRepo, chartRepo, patientRepo, sqlite.NewPracticeConfigRepository(db), secretsSvc, auditSvc)

	bundle := &domain.TreatmentBundle{
		Shortname: "crwn",
		Name:      "Crown",
		Items: []domain.BundleItemTemplate{
			{ADACode: "D2740", Description: "Crown - porcelain", DefaultFee: 120000},
		},
	}

	// Unauthenticated calls must be rejected, not silently allowed.
	if _, err := billingSvc.CreateBundle("bogus-token", bundle); err != ErrUnauthorized {
		t.Fatalf("Expected ErrUnauthorized for CreateBundle without a session, got %v", err)
	}
	if _, err := billingSvc.UpdateBundle("bogus-token", bundle); err != ErrUnauthorized {
		t.Fatalf("Expected ErrUnauthorized for UpdateBundle without a session, got %v", err)
	}
	if err := billingSvc.DeleteBundle("bogus-token", "bundle_1"); err != ErrUnauthorized {
		t.Fatalf("Expected ErrUnauthorized for DeleteBundle without a session, got %v", err)
	}
	fee := &domain.FeeSchedule{Code: "D2740", CustomFee: 130000}
	if _, err := billingSvc.SaveFeeSchedule("bogus-token", fee); err != ErrUnauthorized {
		t.Fatalf("Expected ErrUnauthorized for SaveFeeSchedule without a session, got %v", err)
	}
	if err := billingSvc.DeleteFeeSchedule("bogus-token", "fee_1"); err != ErrUnauthorized {
		t.Fatalf("Expected ErrUnauthorized for DeleteFeeSchedule without a session, got %v", err)
	}

	// Authenticated calls should succeed and be reflected in storage.
	created, err := billingSvc.CreateBundle(token, bundle)
	if err != nil {
		t.Fatalf("Failed to create bundle with valid session: %v", err)
	}
	if created.ID == "" {
		t.Errorf("Expected generated bundle ID")
	}

	created.Name = "Crown (Updated)"
	if _, err := billingSvc.UpdateBundle(token, created); err != nil {
		t.Fatalf("Failed to update bundle with valid session: %v", err)
	}

	if err := billingSvc.DeleteBundle(token, created.ID); err != nil {
		t.Fatalf("Failed to delete bundle with valid session: %v", err)
	}

	savedFee, err := billingSvc.SaveFeeSchedule(token, fee)
	if err != nil {
		t.Fatalf("Failed to save fee schedule with valid session: %v", err)
	}
	if savedFee.ID == "" {
		t.Errorf("Expected generated fee schedule ID")
	}

	if err := billingSvc.DeleteFeeSchedule(token, savedFee.ID); err != nil {
		t.Fatalf("Failed to delete fee schedule with valid session: %v", err)
	}
}

func TestBillingService_SubmitClaimToProvider(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_billing_service_submit.db")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	claimRepo := sqlite.NewClaimRepository(db)
	patientRepo := sqlite.NewPatientRepository(db)

	auditRepo := sqlite.NewAuditRepository(db)
	configRepo := sqlite.NewPracticeConfigRepository(db)
	err = configRepo.SaveProvider(ctx, &domain.Provider{ID: "prov_1", Name: "Test Prov", Pin: "1234", IsActive: true})
	if err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	if err := configRepo.Save(ctx, &domain.PracticeConfig{ClinicName: "Test Clinic", CountryCode: domain.CountryUS, Currency: "USD"}); err != nil {
		t.Fatalf("Failed to save practice config: %v", err)
	}
	auditSvc := NewAuditService(auditRepo, configRepo)
	token, err := auditSvc.CreateSession("prov_1", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	secretsSvc := NewSecretsService()
	billingSvc := NewBillingService(
		claimRepo,
		sqlite.NewPaymentRepository(db),
		sqlite.NewBundleRepository(db),
		sqlite.NewProcedureRepository(db),
		sqlite.NewProcedureRepository(db),
		sqlite.NewChartRepository(db),
		patientRepo,
		sqlite.NewPracticeConfigRepository(db),
		secretsSvc,
		auditSvc,
	)

	// Register the test provider
	testProv := &dummyTestProvider{}
	billingSvc.registerProvider(testProv)
	if avail, err := billingSvc.ListAvailableProviders(); err != nil || !slices.Equal(avail, []string{"test_mock"}) {
		t.Errorf("Expected test_mock available for US, got %v (err: %v)", avail, err)
	}

	patient := &domain.Patient{
		ID:          "pat_test_1",
		FirstName:   "Jane",
		LastName:    "Doe",
		DateOfBirth: time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC),
		Sex:         domain.SexFemale,
		Status:      domain.StatusActive,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),

		InsuranceCarrier: "Delta Dental",
		InsurancePayerID: "CDCA1",
	}
	if err := patientRepo.Create(ctx, patient); err != nil {
		t.Fatalf("Failed to create patient: %v", err)
	}

	// Create a claim
	claim := &domain.Claim{
		ID:            "claim_test_1",
		PatientID:     "pat_test_1",
		Status:        domain.ClaimStatusDraft,
		DateOfService: "2026-08-23",
	}
	if err := claimRepo.Create(ctx, claim); err != nil {
		t.Fatalf("Failed to create claim: %v", err)
	}

	// Test 1: Successful submission
	result, err := billingSvc.SubmitClaimToProvider(token, "claim_test_1", "test_mock")
	if err != nil {
		t.Fatalf("SubmitClaimToProvider failed: %v", err)
	}
	if result.Status != domain.ClaimStatusSubmitted {
		t.Errorf("Expected status %v, got %v", domain.ClaimStatusSubmitted, result.Status)
	}
	sub := testProv.lastSubmission
	if sub == nil || sub.Claim.ID != "claim_test_1" || sub.Patient.ID != "pat_test_1" || sub.Practice.ClinicName != "Test Clinic" {
		t.Fatalf("Provider did not receive the claim's patient and practice records: %+v", sub)
	}

	// Verify the claim status in the database was updated
	updatedClaim, err := claimRepo.GetByID(ctx, "claim_test_1")
	if err != nil {
		t.Fatalf("Failed to get updated claim: %v", err)
	}
	if updatedClaim.Status != domain.ClaimStatusSubmitted {
		t.Errorf("Expected claim status in DB to be submitted, got %v", updatedClaim.Status)
	}

	// Test 2: Idempotency check - should fail because it's already submitted
	_, err = billingSvc.SubmitClaimToProvider(token, "claim_test_1", "test_mock")
	if err == nil {
		t.Fatalf("Expected error when submitting an already submitted claim")
	}

	// Test 3: Nil check handling
	claim2 := &domain.Claim{
		ID:            "claim_test_2",
		PatientID:     "pat_test_1",
		Status:        domain.ClaimStatusDraft,
		DateOfService: "2026-08-23",
	}
	if err := claimRepo.Create(ctx, claim2); err != nil {
		t.Fatalf("Failed to create claim2: %v", err)
	}
	testProv.submitFunc = func() (*domain.ClaimSubmissionResult, error) {
		return nil, nil // Return nil intentionally
	}
	_, err = billingSvc.SubmitClaimToProvider(token, "claim_test_2", "test_mock")
	if err == nil || err.Error() != `provider "test_mock" returned nil result` {
		t.Fatalf("Expected nil result error, got %v", err)
	}
	testProv.submitFunc = nil

	// Test 4: A claim without a payer ID uses the patient's, but only for the same carrier.
	for _, tc := range []struct{ id, carrier, wantPayer string }{
		{"claim_same_carrier", " delta dental ", "CDCA1"},
		{"claim_other_carrier", "Aetna", ""},
	} {
		c := &domain.Claim{ID: tc.id, PatientID: "pat_test_1", InsuranceCarrier: tc.carrier,
			Status: domain.ClaimStatusDraft, DateOfService: "2026-08-23"}
		if err := claimRepo.Create(ctx, c); err != nil {
			t.Fatalf("Failed to create %s: %v", tc.id, err)
		}
		if _, err := billingSvc.SubmitClaimToProvider(token, tc.id, "test_mock"); err != nil {
			t.Fatalf("Submit %s: %v", tc.id, err)
		}
		if got := testProv.lastSubmission.Claim.PayerID; got != tc.wantPayer {
			t.Errorf("%s: payer ID = %q, want %q", tc.id, got, tc.wantPayer)
		}
		stored, _ := claimRepo.GetByID(ctx, tc.id)
		if stored.PayerID != "" {
			t.Errorf("%s: the fallback must not rewrite the stored claim, got %q", tc.id, stored.PayerID)
		}
	}

	// Test 5: Providers refuse practices outside their supported countries before any call.
	if err := configRepo.Save(ctx, &domain.PracticeConfig{ClinicName: "Test Clinic", CountryCode: domain.CountryCA, Currency: "CAD"}); err != nil {
		t.Fatalf("Failed to switch practice country: %v", err)
	}
	if avail, err := billingSvc.ListAvailableProviders(); err != nil || len(avail) != 0 {
		t.Errorf("Expected no available providers for CA, got %v (err: %v)", avail, err)
	}
	claim3 := &domain.Claim{ID: "claim_test_3", PatientID: "pat_test_1", Status: domain.ClaimStatusDraft, DateOfService: "2026-08-23"}
	if err := claimRepo.Create(ctx, claim3); err != nil {
		t.Fatalf("Failed to create claim3: %v", err)
	}
	testProv.lastSubmission = nil
	if _, err := billingSvc.SubmitClaimToProvider(token, "claim_test_3", "test_mock"); !errors.Is(err, storage.ErrInvalidInput) {
		t.Errorf("Expected unsupported-country error, got %v", err)
	}
	if testProv.lastSubmission != nil {
		t.Error("Provider must not be called for an unsupported country")
	}
}

func TestBillingService_GetAllPatientBalances(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_billing_service_balances.db")

	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	claimRepo := sqlite.NewClaimRepository(db)
	paymentRepo := sqlite.NewPaymentRepository(db)
	chartRepo := sqlite.NewChartRepository(db)
	bundleRepo := sqlite.NewBundleRepository(db)
	procRepo := sqlite.NewProcedureRepository(db)
	patientRepo := sqlite.NewPatientRepository(db)

	auditRepo := sqlite.NewAuditRepository(db)
	configRepo := sqlite.NewPracticeConfigRepository(db)
	if err := configRepo.SaveProvider(ctx, &domain.Provider{ID: "prov_1", Name: "Test Prov", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	auditSvc := NewAuditService(auditRepo, configRepo)
	token, err := auditSvc.CreateSession("prov_1", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	secretsSvc := NewSecretsService()
	billingSvc := NewBillingService(claimRepo, paymentRepo, bundleRepo, procRepo, procRepo, chartRepo, patientRepo, sqlite.NewPracticeConfigRepository(db), secretsSvc, auditSvc)

	if _, err := billingSvc.GetAllPatientBalances("bogus-token"); err != ErrUnauthorized {
		t.Fatalf("Expected ErrUnauthorized without a session, got %v", err)
	}

	patientA := &domain.Patient{ID: "pat_bal_a", FirstName: "Alice", LastName: "A"}
	patientB := &domain.Patient{ID: "pat_bal_b", FirstName: "Bob", LastName: "B"}
	if err := patientRepo.Create(ctx, patientA); err != nil {
		t.Fatalf("Failed to create patient A: %v", err)
	}
	if err := patientRepo.Create(ctx, patientB); err != nil {
		t.Fatalf("Failed to create patient B: %v", err)
	}

	// Patient A: billed 10000, paid 4000 -> outstanding 6000
	if err := claimRepo.Create(ctx, &domain.Claim{
		ID:            "claim_bal_a",
		PatientID:     "pat_bal_a",
		DateOfService: "2026-08-15",
		Status:        domain.ClaimStatusDraft,
		LineItems:     []domain.ClaimLineItem{{ID: "li_a", ADACode: "D0120", Fee: 10000}},
	}); err != nil {
		t.Fatalf("Failed to create claim for patient A: %v", err)
	}
	if _, err := billingSvc.RecordPayment(token, &domain.Payment{
		ID: "pay_bal_a", PatientID: "pat_bal_a", Amount: 4000, Method: domain.PaymentMethodCash, Date: "2026-08-16",
	}); err != nil {
		t.Fatalf("Failed to record payment for patient A: %v", err)
	}

	// Patient B: billed 2000, paid 2000 -> outstanding 0
	if err := claimRepo.Create(ctx, &domain.Claim{
		ID:            "claim_bal_b",
		PatientID:     "pat_bal_b",
		DateOfService: "2026-08-15",
		Status:        domain.ClaimStatusDraft,
		LineItems:     []domain.ClaimLineItem{{ID: "li_b", ADACode: "D0120", Fee: 2000}},
	}); err != nil {
		t.Fatalf("Failed to create claim for patient B: %v", err)
	}
	if _, err := billingSvc.RecordPayment(token, &domain.Payment{
		ID: "pay_bal_b", PatientID: "pat_bal_b", Amount: 2000, Method: domain.PaymentMethodCash, Date: "2026-08-16",
	}); err != nil {
		t.Fatalf("Failed to record payment for patient B: %v", err)
	}

	// Patient C: a payment recorded with no linked claim (e.g. a prepayment or credit),
	// so billed=0, paid=3000 -> outstanding must clamp to 0, not go negative.
	patientC := &domain.Patient{ID: "pat_bal_c", FirstName: "Cass", LastName: "C"}
	if err := patientRepo.Create(ctx, patientC); err != nil {
		t.Fatalf("Failed to create patient C: %v", err)
	}
	if _, err := billingSvc.RecordPayment(token, &domain.Payment{
		ID: "pay_bal_c", PatientID: "pat_bal_c", Amount: 3000, Method: domain.PaymentMethodCash, Date: "2026-08-16",
	}); err != nil {
		t.Fatalf("Failed to record payment for patient C: %v", err)
	}

	balances, err := billingSvc.GetAllPatientBalances(token)
	if err != nil {
		t.Fatalf("Failed to get all patient balances: %v", err)
	}
	if len(balances) != 3 {
		t.Fatalf("Expected 3 patient balances, got %d", len(balances))
	}
	// Sorted by outstanding descending, so patient A (6000) comes first.
	if balances[0].PatientID != "pat_bal_a" || balances[0].Outstanding != 6000 {
		t.Errorf("Expected patient A first with outstanding 6000, got %+v", balances[0])
	}

	var patientCBalance *domain.PatientBalance
	var outstandingSum int64
	for _, b := range balances {
		outstandingSum += b.Outstanding
		if b.PatientID == "pat_bal_c" {
			patientCBalance = b
		}
	}
	if patientCBalance == nil {
		t.Fatalf("Expected patient C to be present in balances")
	}
	if patientCBalance.Outstanding != 0 {
		t.Errorf("Expected patient C's overpayment to clamp outstanding to 0, got %d", patientCBalance.Outstanding)
	}
	if patientCBalance.TotalPaid != 3000 {
		t.Errorf("Expected patient C total paid 3000, got %d", patientCBalance.TotalPaid)
	}
	// The aggregate total must equal the sum of the (clamped) per-patient rows, so the
	// header and the "outstanding by patient" list the frontend derives from it agree.
	if outstandingSum != 6000 {
		t.Errorf("Expected sum of outstanding balances to be 6000, got %d", outstandingSum)
	}
}

type dummyTestProvider struct {
	submitFunc     func() (*domain.ClaimSubmissionResult, error)
	lastSubmission *domain.ClaimSubmission
}

func (p *dummyTestProvider) Name() string { return "test_mock" }
func (p *dummyTestProvider) SupportedCountries() []domain.CountryCode {
	return []domain.CountryCode{domain.CountryUS}
}
func (p *dummyTestProvider) SubmitClaim(ctx context.Context, sub *domain.ClaimSubmission, config map[string]string) (*domain.ClaimSubmissionResult, error) {
	p.lastSubmission = sub
	if p.submitFunc != nil {
		return p.submitFunc()
	}
	return &domain.ClaimSubmissionResult{Status: domain.ClaimStatusSubmitted}, nil
}

// failingChartRepo fails SaveCondition once `failOn` saves have succeeded.
type failingChartRepo struct {
	storage.ChartRepository
	saves  int
	failOn int
}

func (r *failingChartRepo) SaveCondition(ctx context.Context, c *domain.ToothCondition) (bool, error) {
	if r.saves == r.failOn {
		r.saves++
		return false, errors.New("simulated chart write failure")
	}
	r.saves++
	return r.ChartRepository.SaveCondition(ctx, c)
}

func setupChartBillingTest(t *testing.T, chartRepo storage.ChartRepository) (*BillingService, string, *sqlite.ClaimRepository, *sqlite.ChartRepository) {
	t.Helper()
	tmpDir := t.TempDir()
	db, err := sqlite.Open(filepath.Join(tmpDir, "billing.db"))
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	auditDb, err := sqlite.OpenAudit(filepath.Join(tmpDir, "audit.db"))
	if err != nil {
		t.Fatalf("Failed to open audit db: %v", err)
	}
	t.Cleanup(func() { auditDb.Close() })

	ctx := context.Background()
	configRepo := sqlite.NewPracticeConfigRepository(db)
	if err := configRepo.SaveProvider(ctx, &domain.Provider{ID: "prov_1", Name: "Test Prov", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("Failed to save provider: %v", err)
	}
	auditSvc := NewAuditService(sqlite.NewAuditRepository(auditDb), configRepo)
	token, err := auditSvc.CreateSession("prov_1", "1234")
	if err != nil {
		t.Fatalf("Failed to create session: %v", err)
	}

	patientRepo := sqlite.NewPatientRepository(db)
	if err := patientRepo.Create(ctx, &domain.Patient{ID: "pat_1", FirstName: "Jane", LastName: "Doe", Status: domain.StatusActive}); err != nil {
		t.Fatalf("Failed to create patient: %v", err)
	}

	realChart := sqlite.NewChartRepository(db)
	for i, id := range []string{"cond_a", "cond_b"} {
		c := &domain.ToothCondition{ID: id, PatientID: "pat_1", ToothNumber: 3 + i, ADACode: "D2391", Description: "Composite", Status: domain.ToothStatusTreatmentPlanned, Fee: 14000}
		if _, err := realChart.SaveCondition(ctx, c); err != nil {
			t.Fatalf("Failed to save condition: %v", err)
		}
	}
	if chartRepo == nil {
		chartRepo = realChart
	} else if f, ok := chartRepo.(*failingChartRepo); ok {
		f.ChartRepository = realChart
	}

	claimRepo := sqlite.NewClaimRepository(db)
	procRepo := sqlite.NewProcedureRepository(db)
	svc := NewBillingService(claimRepo, sqlite.NewPaymentRepository(db), sqlite.NewBundleRepository(db), procRepo, procRepo, chartRepo, patientRepo, sqlite.NewPracticeConfigRepository(db), NewSecretsService(), auditSvc)
	return svc, token, claimRepo, realChart
}

func TestBillingService_ChartClaimRollsBackOnConditionUpdateFailure(t *testing.T) {
	// The first condition update succeeds, the second fails.
	svc, token, claimRepo, chartRepo := setupChartBillingTest(t, &failingChartRepo{failOn: 1})
	ctx := context.Background()

	if _, err := svc.CreateClaimFromChartConditions(token, "pat_1", "prov_1", []string{"cond_a", "cond_b"}); err == nil {
		t.Fatal("Expected an error when a condition update fails")
	}

	claims, err := claimRepo.List(ctx, "pat_1")
	if err != nil {
		t.Fatalf("Failed to list claims: %v", err)
	}
	if len(claims) != 0 {
		t.Errorf("Expected the claim to be rolled back, found %d claims", len(claims))
	}
	chart, err := chartRepo.GetChart(ctx, "pat_1")
	if err != nil {
		t.Fatalf("Failed to get chart: %v", err)
	}
	for _, c := range chart.Conditions {
		if c.Status != domain.ToothStatusTreatmentPlanned {
			t.Errorf("Expected condition %s restored to treatment_planned, got %s", c.ID, c.Status)
		}
	}
}

func TestBillingService_ChartClaimIgnoresDuplicateConditionIDs(t *testing.T) {
	svc, token, _, _ := setupChartBillingTest(t, nil)
	claim, err := svc.CreateClaimFromChartConditions(token, "pat_1", "prov_1", []string{"cond_a", "cond_a"})
	if err != nil {
		t.Fatalf("Failed to create claim: %v", err)
	}
	if len(claim.LineItems) != 1 {
		t.Errorf("Expected one line item for a repeated condition ID, got %d", len(claim.LineItems))
	}
}

func TestBillingService_ChartClaimConcurrentRequestsBillOnce(t *testing.T) {
	svc, token, claimRepo, _ := setupChartBillingTest(t, nil)

	const workers = 8
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = svc.CreateClaimFromChartConditions(token, "pat_1", "prov_1", []string{"cond_a", "cond_b"})
		}()
	}
	wg.Wait()

	claims, err := claimRepo.List(context.Background(), "pat_1")
	if err != nil {
		t.Fatalf("Failed to list claims: %v", err)
	}
	if len(claims) != 1 {
		t.Errorf("Expected exactly one claim from concurrent billing, got %d", len(claims))
	}
}

func TestBillingService_ProviderConfigRequiresSessionAndAudits(t *testing.T) {
	svc, token, _, _ := setupChartBillingTest(t, nil)
	const provider = "test_claim_provider_auth"

	if err := svc.SetProviderConfig("bad_token", provider, map[string]string{"api_key": "secret"}); err != ErrUnauthorized {
		t.Errorf("Expected ErrUnauthorized setting config with invalid token, got: %v", err)
	}
	if _, err := svc.GetProviderConfig("bad_token", provider); err != ErrUnauthorized {
		t.Errorf("Expected ErrUnauthorized getting config with invalid token, got: %v", err)
	}

	if err := svc.SetProviderConfig(token, provider, map[string]string{"api_key": "secret"}); err != nil {
		t.Fatalf("Failed to set provider config: %v", err)
	}
	cfg, err := svc.GetProviderConfig(token, provider)
	if err != nil {
		t.Fatalf("Failed to get provider config: %v", err)
	}
	if cfg["api_key"] == "" || cfg["api_key"] == "secret" {
		t.Errorf("Expected redacted api_key, got %q", cfg["api_key"])
	}

	logs, err := svc.auditService.GetAuditLogs(token, "", 50, "")
	if err != nil {
		t.Fatalf("Failed to read audit logs: %v", err)
	}
	found := false
	for _, l := range logs {
		if l.Resource == "claim_provider_config" {
			found = true
		}
	}
	if !found {
		t.Error("Expected an audit entry for the claim provider config change")
	}
}

// Windows' clock advances in ~0.5 ms steps, so IDs must not be derived from time.Now().
func TestBillingService_GeneratedIDsAreUniqueWhenCreatedBackToBack(t *testing.T) {
	svc, token, claimRepo, _ := setupChartBillingTest(t, nil)
	ctx := context.Background()

	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		claim, err := svc.CreateClaim(token, &domain.Claim{
			PatientID:     "pat_1",
			ProviderID:    "prov_1",
			DateOfService: "2026-01-01",
			LineItems: []domain.ClaimLineItem{
				{ADACode: "D0120", Fee: 1000},
				{ADACode: "D0120", Fee: 1000},
			},
		})
		if err != nil {
			t.Fatalf("CreateClaim #%d failed: %v", i, err)
		}
		ids := []string{claim.ID}
		for _, li := range claim.LineItems {
			ids = append(ids, li.ID)
		}
		for _, id := range ids {
			if seen[id] {
				t.Fatalf("Duplicate generated ID %q on claim #%d", id, i)
			}
			seen[id] = true
		}
		if _, err := claimRepo.GetByID(ctx, claim.ID); err != nil {
			t.Fatalf("Failed to fetch claim #%d: %v", i, err)
		}
	}
}

func TestBillingService_AuditResourceIDs(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := sqlite.Open(filepath.Join(tmpDir, "billing.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	auditDb, err := sqlite.OpenAudit(filepath.Join(tmpDir, "audit.db"))
	if err != nil {
		t.Fatalf("open audit db: %v", err)
	}
	defer auditDb.Close()

	ctx := context.Background()
	configRepo := sqlite.NewPracticeConfigRepository(db)
	if err := configRepo.SaveProvider(ctx, &domain.Provider{ID: "prov_1", Name: "Test Prov", Pin: "1234", IsActive: true}); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	auditSvc := NewAuditService(sqlite.NewAuditRepository(auditDb), configRepo)
	token, err := auditSvc.CreateSession("prov_1", "1234")
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	patientRepo := sqlite.NewPatientRepository(db)
	for _, id := range []string{"pat_1", "pat_2", "pat_3"} {
		if err := patientRepo.Create(ctx, &domain.Patient{ID: id, FirstName: "P", LastName: id, Status: domain.StatusActive}); err != nil {
			t.Fatalf("create patient %s: %v", id, err)
		}
	}
	claimRepo := sqlite.NewClaimRepository(db)
	procRepo := sqlite.NewProcedureRepository(db)
	svc := NewBillingService(claimRepo, sqlite.NewPaymentRepository(db), sqlite.NewBundleRepository(db), procRepo, procRepo, sqlite.NewChartRepository(db), patientRepo, configRepo, NewSecretsService(), auditSvc)

	claim, err := svc.CreateClaim(token, &domain.Claim{PatientID: "pat_1", ProviderID: "prov_1", DateOfService: "2026-01-01"})
	if err != nil {
		t.Fatalf("create claim: %v", err)
	}
	if _, err := svc.UpdateClaim(token, claim); err != nil {
		t.Fatalf("update claim: %v", err)
	}
	// Reassign to another patient: both the new and original attributions must carry the ID.
	claim.PatientID = "pat_2"
	if _, err := svc.UpdateClaim(token, claim); err != nil {
		t.Fatalf("reassign claim: %v", err)
	}
	pay, err := svc.RecordPayment(token, &domain.Payment{PatientID: "pat_1", Amount: 1000, Method: domain.PaymentMethodCash, Date: "2026-01-02"})
	if err != nil {
		t.Fatalf("record payment: %v", err)
	}
	if err := svc.DeletePayment(token, pay.ID); err != nil {
		t.Fatalf("delete payment: %v", err)
	}
	if err := svc.DeleteClaim(token, claim.ID); err != nil {
		t.Fatalf("delete claim: %v", err)
	}

	// Chart-to-claim creation is a separate claim-create path; its audit entry must
	// name the claim too. A distinct patient keeps it clear of the assertions above.
	chartRepo := sqlite.NewChartRepository(db)
	cond := &domain.ToothCondition{
		ID: "cond_1", PatientID: "pat_3", ToothNumber: 3,
		ADACode: "D2392", Description: "composite", Status: domain.ToothStatusCompleted, Fee: 10000,
	}
	if _, err := chartRepo.SaveCondition(ctx, cond); err != nil {
		t.Fatalf("save condition: %v", err)
	}
	chartClaim, err := svc.CreateClaimFromChartConditions(token, "pat_3", "prov_1", []string{cond.ID})
	if err != nil {
		t.Fatalf("create claim from chart: %v", err)
	}
	chartEntries, err := auditSvc.GetAuditLogs(token, "pat_3", 200, "")
	if err != nil {
		t.Fatalf("get audit logs pat_3: %v", err)
	}
	sawChartClaim := false
	for _, e := range chartEntries {
		if e.Resource == "claim" && e.Action == domain.AuditActionCreate {
			sawChartClaim = true
			if e.ResourceID != chartClaim.ID {
				t.Errorf("chart-to-claim create resource_id = %q, want %q", e.ResourceID, chartClaim.ID)
			}
		}
	}
	if !sawChartClaim {
		t.Error("expected a claim create audit entry for the chart-to-claim path")
	}

	var all []*domain.AuditLogEntry
	for _, pid := range []string{"pat_1", "pat_2"} {
		entries, err := auditSvc.GetAuditLogs(token, pid, 200, "")
		if err != nil {
			t.Fatalf("get audit logs %s: %v", pid, err)
		}
		all = append(all, entries...)
	}
	// Every claim and payment mutation entry must name its record, and each expected
	// action must be present so a mutation that logged nothing fails instead of passing.
	seen := make(map[string]bool)
	sawReassign := false
	for _, e := range all {
		switch e.Resource {
		case "claim":
			seen["claim/"+string(e.Action)] = true
			if e.ResourceID != claim.ID {
				t.Errorf("claim %s (%q) resource_id = %q, want %q", e.Action, e.Details, e.ResourceID, claim.ID)
			}
			if e.Details == "Reassigned claim to another patient" {
				sawReassign = true
				if e.PatientID != "pat_1" {
					t.Errorf("reassign entry attributed to %q, want pat_1", e.PatientID)
				}
			}
		case "payment":
			seen["payment/"+string(e.Action)] = true
			if e.ResourceID != pay.ID {
				t.Errorf("payment %s resource_id = %q, want %q", e.Action, e.ResourceID, pay.ID)
			}
		}
	}
	for _, want := range []string{"claim/CREATE", "claim/UPDATE", "claim/DELETE", "payment/CREATE", "payment/DELETE"} {
		if !seen[want] {
			t.Errorf("missing audit entry for %s", want)
		}
	}
	if !sawReassign {
		t.Error("expected a reassign audit entry attributed to the original patient")
	}
}
