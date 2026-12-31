// Package port holds what several parts of the domain ask of the outside world.
package port

// Storage keeps one saved document. The data folder implements it (DataFile): the
// rules never open a file themselves.
type Storage interface {
	Load() ([]byte, error)
	Save([]byte) error
}
