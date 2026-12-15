package control

import "context"

// OpExport asks the server for an export of itself. It takes the password and returns the encrypted file.
const OpExport Operation = "export"

// Export returns the whole server, encrypted with password.
func Export(ctx context.Context, dial Dialer, password string) ([]byte, error) {
	var out []byte
	err := Call(ctx, dial, OpExport, password, &out)
	return out, err
}
