package segment

// The browser has no machine to describe, so the site's preview shows a made-up one.
func init() {
	hostname = func() (string, error) { return "laptop", nil }
	goos = "linux"
}
