package domain

import (
	"reflect"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
)

func TestFolderPaths(t *testing.T) {
	for _, path := range []string{"", "1", ".0", ".01", ".1..2", ".1.", ".%", "._", ".2147483648"} {
		if _, err := FolderID(&path); err != InvalidPath {
			t.Errorf("%q: %v", path, err)
		}
	}
	if _, err := FolderID(nil); err != InvalidPath {
		t.Fatal(err)
	}
	path := ".7.12"
	if id, err := FolderID(&path); err != nil || id != 12 {
		t.Fatal(id, err)
	}
	for _, n := range []*Node{nil, {ID: 12, Type: 1}, {ID: 12, Path: ".7"}, {ID: 1, Type: 1, Path: ".7"}} {
		if err := CheckFolder(n, path); err != StaleFolder {
			t.Errorf("%+v: %v", n, err)
		}
	}
	if err := CheckFolder(&Node{ID: 12, Type: 1, Path: ".7"}, path); err != nil {
		t.Fatal(err)
	}
}

func TestMoveRules(t *testing.T) {
	n := Node{ID: 2, Path: ".1", Type: 1}
	m := Move{BookmarkID: n.ID}
	if m.CheckSource(&n) != StaleNode {
		t.Fatal("missing source")
	}
	m.SourcePath = new(string)
	if m.CheckSource(&n) != StaleNode || m.CheckSource(nil) != StaleNode {
		t.Fatal("accepted stale source")
	}
	m.SourcePath = &n.Path
	if err := m.CheckSource(&n); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		sort   int32
		want   MovePlan
		err    error
	}{
		{".1.2", 0, MovePlan{}, apperr.Rule("不能移动到自身或子目录")},
		{".1.2.3", -1, MovePlan{}, apperr.Rule("不能移动到自身或子目录")},
		{"", -2, MovePlan{}, apperr.Rule("排序位置无效")},
		{".1", 0, MovePlan{Source: ".1.2", Destination: ".1.2"}, nil},
		{".1", 12, MovePlan{Source: ".1.2", Destination: ".1.2", Sort: 12}, nil},
		{".1.20", -1, MovePlan{Source: ".1.2", Destination: ".1.20.2", MoveSubtree: true, PathChanged: true, Append: true, Sort: -1}, nil},
		{"", 3, MovePlan{Source: ".1.2", Destination: ".2", MoveSubtree: true, PathChanged: true, Sort: 3}, nil},
	} {
		m.TargetPath, m.Sort = &tc.target, tc.sort
		if got, err := m.Plan(n); got != tc.want || err != tc.err {
			t.Errorf("%+v: %+v %v", tc, got, err)
		}
	}
	n.Type = 0
	if got, err := m.Plan(n); err != nil || got.MoveSubtree || !got.PathChanged {
		t.Fatal(got, err)
	}
}

func TestEdit(t *testing.T) {
	n := Node{ID: 1, Name: "old", URL: "u", Icon: "icon"}
	in := Input{BookmarkID: 1, Type: &n.Type}
	if e, err := in.Apply(&n); err != nil || e.Icon != "icon" || e.URL != "u" {
		t.Fatal(e, err)
	}
	in.URL = new(string)
	if e, err := in.Apply(&n); err != nil || e.URL != "" || e.Icon != "" {
		t.Fatal(e, err)
	}
	tooLong := strings.Repeat("测", 2001)
	in.Name = &tooLong
	if _, err := in.Apply(&n); err != InvalidRequest {
		t.Fatal(err)
	}
	if _, err := in.Apply(nil); err != StaleNode {
		t.Fatal(err)
	}
}

func TestOrphanChains(t *testing.T) {
	c := PathCheck{Problems: map[int64][]string{}}
	c.Visit(1, Node{ID: 1, Type: 1})
	c.Visit(1, Node{Path: ".1", ID: 2})
	c.Visit(1, Node{Path: ".1.2", ID: 3, Type: 1})
	c.Visit(1, Node{Path: ".1.2", ID: 4})
	c.Visit(1, Node{Path: ".1.2.3", ID: 5})
	c.Visit(2, Node{Path: ".1", ID: 6})
	if !reflect.DeepEqual(c.Problems, map[int64][]string{1: {".1.2", ".1.2.3"}, 2: {".1"}}) {
		t.Fatal(c.Problems)
	}
}

func TestImportOccurrences(t *testing.T) {
	key := ImportKey{Name: "n", URL: "u"}
	html, one := NewMatches(false), NewMatches(true)
	for _, m := range []Matches{html, one} {
		m.Remember(key, 1)
		m.Remember(key, 2)
	}
	for _, want := range []int64{1, 2, 0} {
		if id, ok := html.Take(key); id != want || ok != (want != 0) {
			t.Fatal(id, ok)
		}
		if id, ok := one.Take(ImportKey{Name: "n", URL: "changed"}); id != 1 || !ok {
			t.Fatal(id, ok)
		}
	}
}

func TestPinRules(t *testing.T) {
	for state, want := range map[PinState]error{
		{}: apperr.Rule("书签不存在或无法固定"),
		{Valid: true, Duplicate: true, Count: 20}: apperr.Rule("书签已固定"),
		{Valid: true, Count: 20}:                  apperr.Rule("最多固定20个书签"),
		{Valid: true, Count: 19}:                  nil,
	} {
		if err := state.Check(); err != want {
			t.Errorf("%+v: %v", state, err)
		}
	}
}
