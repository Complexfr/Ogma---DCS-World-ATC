package mission

type mizTables struct {
	Maps   map[string]*mizMap
	Planes []*mizPlane
	Clouds [][5]any
}

func (t *mizTables) Plane(id string) *mizPlane {
	for _, p := range t.Planes {
		if p.ID == id {
			return p
		}
	}
	return nil
}
