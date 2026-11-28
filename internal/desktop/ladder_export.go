package desktop

import (
	"os"

	"github.com/vivaui/viva/app"

	"transactions/internal/domain"
	"transactions/internal/ladderdoc"
)

// openLadderDocument writes the exported 连板天梯 page to a temp file and asks
// the browser to open it. The page builds the document; the shell owns the file
// and the browser, so the window thread never writes it.
func openLadderDocument(ladder domain.StockLimitLadder) (string, error) {
	file, err := os.CreateTemp("", "transactions-ladder-*.html")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if _, err := file.WriteString(ladderdoc.Build(ladder).HTML()); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	if err := app.OpenPathInBrowser(path); err != nil {
		return path, err
	}
	return path, nil
}
