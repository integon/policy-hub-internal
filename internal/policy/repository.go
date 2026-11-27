package policy

// Repository abstracts where policies are stored. The HTTP API does not know
// whether policies originate from ConfigMaps, a local directory, or another source.
type Repository interface {
	List() ([]Metadata, error)
	Get(name, version string) (Metadata, error)
	GetDefinition(name, version string) ([]byte, error)
}
