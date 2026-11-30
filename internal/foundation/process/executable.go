package process

// ExecutableMemory is available only while the target is stopped. Allocations
// belong to the target process and survive the callback, until Free or exit.
type ExecutableMemory interface {
	MemoryFile
	Allocate(size int) (int64, error)
	Free(address int64, size int) error
}
