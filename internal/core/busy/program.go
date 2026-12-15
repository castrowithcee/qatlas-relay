package busy

// LockProgram takes the lock on the file at path, which it makes, for whoever replaces a program. It returns false
// while another process holds the lock. Whoever can open the file could keep the lock for good, so where admins is set
// only administrators can open it.
func LockProgram(path string, admins bool) (release func(), ok bool, err error) {
	f, err := openPrivate(path, admins)
	if err != nil {
		return nil, false, err
	}
	if ok, err = tryLock(f); !ok || err != nil {
		_ = f.Close()
		return nil, false, err
	}
	return func() { _ = f.Close() }, true, nil
}
