package pocketbase

import (
	"strings"
	"testing"
)

func TestBuildEndpointsEscapeDynamicSegments(t *testing.T) {
	collectionEndpoint := BuildCollectionEndpoint("a/b")
	if strings.Contains(collectionEndpoint, "/a/b") {
		t.Fatalf("collection endpoint should escape slash: %s", collectionEndpoint)
	}
	if !strings.Contains(collectionEndpoint, "a%2Fb") {
		t.Fatalf("collection endpoint missing escaped segment: %s", collectionEndpoint)
	}

	recordsEndpoint := BuildRecordsEndpoint("x y")
	if !strings.Contains(recordsEndpoint, "x%20y") {
		t.Fatalf("records endpoint missing escaped segment: %s", recordsEndpoint)
	}

	recordEndpoint := BuildRecordEndpoint("../posts", "rec/1")
	if strings.Contains(recordEndpoint, "../") || strings.Contains(recordEndpoint, "/rec/1") {
		t.Fatalf("record endpoint should escape traversal and slash: %s", recordEndpoint)
	}
	if !strings.Contains(recordEndpoint, "..%2Fposts") {
		t.Fatalf("record endpoint should contain escaped traversal: %s", recordEndpoint)
	}
	if !strings.Contains(recordEndpoint, "rec%2F1") {
		t.Fatalf("record endpoint should contain escaped id: %s", recordEndpoint)
	}
}
