package width

import "testing"

func TestAuditBatch4_WidthC1AndRI(t *testing.T) {
	var clusters []Cluster
	for c := range Clusters("\u009b\u0300") {
		clusters = append(clusters, c)
	}
	if len(clusters) != 2 {
		t.Fatalf("F-2: expected 2 clusters for U+009B + U+0300, got %d: %#v", len(clusters), clusters)
	}
	clusters = nil
	for c := range Clusters("\U0001f1ea\U0001f1ec\u0300") {
		clusters = append(clusters, c)
	}
	if len(clusters) != 1 {
		t.Fatalf("F-3: expected 1 cluster for flag pair + U+0300, got %d: %#v", len(clusters), clusters)
	}
}
