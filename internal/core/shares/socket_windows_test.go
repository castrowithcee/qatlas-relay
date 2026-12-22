package shares

import "testing"

func TestSocketsCannotBeSharedUnderWindows(t *testing.T) {
	_, err := Add(t.Context(), newStore(t), Share{Name: "s", Target: `C:\run\s.sock`})
	wantInvalid(t, err, NoSockets)
}
