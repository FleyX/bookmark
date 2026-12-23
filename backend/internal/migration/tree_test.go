package migration

import "testing"

func fixture(nodes map[int64]*node) *transfer {
	return &transfer{nodes: nodes, owners: map[int64]bool{1: true, 2: true}, next: map[string]int64{"bookmark": 100}}
}

func TestRecoverTree(t *testing.T) {
	tr := fixture(map[int64]*node{
		1: {owner: 1, path: ".150.8.7"},
		2: {owner: 1, path: ".150.8"},
		3: {owner: 1, path: ".151"},
		4: {owner: 2, path: ".152"},
		5: {owner: 1, folder: true},
		6: {owner: 1, path: ".5"},
		7: {owner: 1, path: ".150.8", folder: true},
		8: {owner: 1, path: ".150", folder: true},
		9: {owner: 1, path: ".160.5"},
	})
	if !tr.reference(1, 200) {
		t.Fatal("deleted historical node")
	}
	folders, err := tr.planTree()
	if err != nil || len(folders) != 2 || folders[1] != 201 || folders[2] != 202 || tr.next["bookmark"] != 203 {
		t.Fatal(folders, err)
	}
	for id, want := range map[int64]string{1: ".201.8.7", 2: ".201.8", 3: ".201", 4: ".202", 5: "", 6: ".5", 7: ".201.8", 8: ".201", 9: ".201"} {
		if got := tr.nodes[id].resolved; got != want {
			t.Errorf("id %d got %s want %s", id, got, want)
		}
	}
}

func TestInvalidTree(t *testing.T) {
	for _, path := range []string{".2.999", ".2", ".1", ".3", ".0", ".100.100", "bad", ".1a"} {
		tr := fixture(map[int64]*node{1: {owner: 1, path: path, folder: true}, 2: {owner: 2, folder: true}, 3: {owner: 1, path: ".1", folder: true}})
		if _, err := tr.planTree(); err == nil {
			t.Errorf("accepted %s", path)
		}
		if tr.reference(2, 1) || tr.reference(3, 200) {
			t.Fatal("invalid owner")
		}
	}
}
