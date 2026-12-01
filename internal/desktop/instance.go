package desktop

// instanceName is the session-wide name of the application's one window. The
// development configuration gets a name of its own: `go run . -dev` reads
// ~/.transactions.dev.json and may point at another workspace, so it must not
// take the window of the installed application.
func instanceName(development bool) string {
	if development {
		return "Transactions-Viva-dev"
	}
	return "Transactions-Viva"
}
