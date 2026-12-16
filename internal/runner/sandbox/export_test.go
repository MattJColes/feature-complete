package sandbox

// OwnerOf is ownerOf for the external tests: the owner label a sandbox made
// by process pid carries.
func OwnerOf(pid int) (string, error) { return ownerOf(pid) }
