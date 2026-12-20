package records

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"transactions/internal/domain"
	"transactions/internal/repository"
)

// failingRepository answers the page's whole data seam: the methods this page
// reads and writes, not the workspace's wider contract.
type failingRepository struct {
	recordsErr error
}

func (r failingRepository) Records(context.Context, repository.RecordQuery) ([]repository.RecordEntry, error) {
	return nil, r.recordsErr
}

func (r failingRepository) Labels(context.Context, string) (repository.LabelSnapshot, error) {
	return repository.LabelSnapshot{}, nil
}

func (r failingRepository) Templates(context.Context, string) ([]domain.TransactionTemplate, error) {
	return nil, nil
}

func (r failingRepository) CreateRecord(context.Context, domain.TransactionRecord, []string) (string, error) {
	return "", nil
}

func (r failingRepository) UpdateRecord(context.Context, domain.TransactionRecord, []string) error {
	return nil
}

func (r failingRepository) DeleteRecord(context.Context, string) error { return nil }

func (r failingRepository) SyncRecord(context.Context, string, string) error { return nil }

func (r failingRepository) CreateTemplate(context.Context, domain.TransactionTemplate) (string, error) {
	return "", nil
}

// TestRecordsPagePaintsAReadFailure drives the page through its own seam: a
// repository that answers the record read with an error, and the notice the
// user reads in the footer.
func TestRecordsPagePaintsAReadFailure(t *testing.T) {
	m := New()
	m.ledgers.Reset([]domain.Ledger{{ID: "home", Name: "家庭账本"}})
	m.SetDataSource(failingRepository{recordsErr: errors.New("磁盘坏了")}, nil)

	theme := ui.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: m.View, Theme: &theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1200, Height: 800}), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)

	for _, label := range driver.Snapshot().Labels {
		if strings.Contains(label.Value, "读取记录失败") {
			return
		}
	}
	t.Fatalf("the page did not paint the read failure; labels: %+v", driver.Snapshot().Labels)
}
