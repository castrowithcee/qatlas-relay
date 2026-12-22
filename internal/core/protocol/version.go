package protocol

import "fmt"

// Version is a protocol version. It is independent of the release number of qrelay.
type Version uint16

// Range is an inclusive range of protocol versions.
type Range struct {
	Min, Max Version
}

// Supported is the range this build speaks.
var Supported = Range{Min: 1, Max: 2}

// KeepFrom is the oldest version of Supported that stays in the range. A release raises it before a later one drops
// the versions below, so that clients learn in time that they need an update.
const KeepFrom Version = 1

// firstRelease names the first release that speaks a version, so a rejected side learns what to install.
// Every new version adds its release here.
var firstRelease = map[Version]string{1: "0.1.0", 2: "0.1.0"}

// FirstRelease returns the first release that speaks v, or "" when this build does not know it.
func FirstRelease(v Version) string { return firstRelease[v] }

func (r Range) valid() bool { return r.Min > 0 && r.Min <= r.Max }

// VersionError reports that two ranges do not overlap.
type VersionError struct {
	Local, Remote Range
}

func (e *VersionError) Error() string {
	side := "this side"
	if e.RemoteTooOld() {
		side = "the other side"
	}
	return fmt.Sprintf("no common protocol version: this side speaks %d to %d, the other side %d to %d; %s needs an update",
		e.Local.Min, e.Local.Max, e.Remote.Min, e.Remote.Max, side)
}

// RemoteTooOld tells which side has to update: the other one, or this one when it returns false.
func (e *VersionError) RemoteTooOld() bool { return e.Remote.Max < e.Local.Min }

// Negotiate returns the highest version both ranges contain, or a *VersionError when there is none.
func Negotiate(local, remote Range) (Version, error) {
	if !local.valid() || !remote.valid() {
		return 0, fmt.Errorf("%w: version range", ErrMalformed)
	}
	v := min(local.Max, remote.Max)
	if v < local.Min || v < remote.Min {
		return 0, &VersionError{Local: local, Remote: remote}
	}
	return v, nil
}

// RejectVersion builds the answer to a peer whose range does not overlap with local.
func RejectVersion(local Range, e *VersionError) *Reject {
	r := &Reject{Code: CodeVersion, Versions: local}
	if e.RemoteTooOld() {
		r.NeededRelease = FirstRelease(local.Min)
	}
	return r
}
