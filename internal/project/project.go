package project

// Project is a found root with its loaded config.
type Project struct {
	// Root is the absolute, symlink-free project root.
	Root   string
	Config *Config
}

// Open finds the project root from start, or takes override (the
// --project-root flag), and loads its config. See FindRoot and LoadConfig
// for the refusals.
func Open(start, override string) (*Project, error) {
	root, err := FindRoot(start, override)
	if err != nil {
		return nil, err
	}
	cfg, err := LoadConfig(root)
	if err != nil {
		return nil, err
	}
	return &Project{Root: root, Config: cfg}, nil
}
