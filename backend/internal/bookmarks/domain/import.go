package domain

type ImportKey struct {
	Kind      int
	Name, URL string
}

// HTML consumes each existing occurrence once. OneEnv matches by name and
// also deduplicates new links within the upload.
type Matches struct {
	oneEnv bool
	ids    map[ImportKey][]int64
}

func NewMatches(oneEnv bool) Matches {
	return Matches{oneEnv: oneEnv, ids: make(map[ImportKey][]int64)}
}

func (m Matches) Remember(key ImportKey, id int64) {
	if m.oneEnv {
		key.URL = ""
	}
	m.ids[key] = append(m.ids[key], id)
}

func (m Matches) Take(key ImportKey) (int64, bool) {
	if m.oneEnv {
		key.URL = ""
	}
	ids := m.ids[key]
	if len(ids) == 0 {
		return 0, false
	}
	if !m.oneEnv {
		m.ids[key] = ids[1:]
	}
	return ids[0], true
}
