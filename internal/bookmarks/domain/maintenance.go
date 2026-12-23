package domain

// PathCheck consumes rows in owner and path order. A folder becomes a
// valid parent only when its own parent chain was already validated.
type PathCheck struct {
	Problems map[int64][]string
	owner    int64
	folders  map[string]bool
}

func (c *PathCheck) Visit(owner int64, n Node) {
	if c.owner != owner || c.folders == nil {
		c.owner = owner
		c.folders = map[string]bool{"": true}
	}
	if !c.folders[n.Path] {
		paths := c.Problems[owner]
		if len(paths) == 0 || paths[len(paths)-1] != n.Path {
			c.Problems[owner] = append(paths, n.Path)
		}
	} else if n.Type == 1 {
		c.folders[n.FullPath()] = true
	}
}
