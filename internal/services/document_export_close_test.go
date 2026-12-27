package services

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/LibreDental/libredental/internal/domain"
	"github.com/LibreDental/libredental/internal/storage/sqlite"
)

type failingCloseFile struct {
	*os.File
}

func (f failingCloseFile) Close() error {
	_ = f.File.Close()
	return errors.New("simulated write-back failure")
}

// A destination that fails on close may hold a truncated file, so the export must
// report the failure instead of treating the copy as successful.
func TestDocumentService_ExportReportsDestinationCloseFailure(t *testing.T) {
	dir := t.TempDir()
	db, err := sqlite.Open(filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	adb, err := sqlite.OpenAudit(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatalf("open audit db: %v", err)
	}
	defer adb.Close()

	cfgRepo := sqlite.NewPracticeConfigRepository(db)
	if err := cfgRepo.SaveProvider(context.Background(), &domain.Provider{ID: "p", Name: "P", Pin: "1357", IsActive: true}); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	audit := NewAuditService(sqlite.NewAuditRepository(adb), cfgRepo)
	token, err := audit.CreateSession("p", "1357")
	if err != nil {
		t.Fatalf("session: %v", err)
	}

	const patientID = "pat_export_close"
	if err := sqlite.NewPatientRepository(db).Create(context.Background(), &domain.Patient{ID: patientID, FirstName: "Test", LastName: patientID}); err != nil {
		t.Fatalf("create patient: %v", err)
	}

	svc := NewDocumentService(sqlite.NewDocumentRepository(db), dir, audit)
	doc, err := svc.SaveDocumentBase64(token, patientID, "notes.txt", "", "other", "text/plain", "aGVsbG8=")
	if err != nil {
		t.Fatalf("save document: %v", err)
	}

	orig := createExportFile
	t.Cleanup(func() { createExportFile = orig })
	createExportFile = func(path string) (io.WriteCloser, error) {
		f, err := os.Create(path)
		if err != nil {
			return nil, err
		}
		return failingCloseFile{f}, nil
	}

	err = svc.ExportDocumentToPath(token, doc.ID, filepath.Join(dir, "exported.txt"))
	if err == nil {
		t.Fatalf("ExportDocumentToPath with failing destination close = nil, want close error")
	}

	logs, err := audit.GetAuditLogs(token, patientID, 100, "")
	if err != nil {
		t.Fatalf("get audit logs: %v", err)
	}
	for _, l := range logs {
		if l.Action == domain.AuditActionExport {
			t.Errorf("export audit entry written despite destination close failure: %+v", l)
		}
	}
}
