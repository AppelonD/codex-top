package ledger

import (
	"bytes"
	"testing"
)

func TestMergeRetainsMetadataAndOrdersDeterministically(t *testing.T) {
	a := dataset("local", obs("s", epoch, 1, 1))
	b := dataset("local", obs("s", epoch.Add(1), 2, 1))
	first, e := Merge(a, b)
	if e != nil {
		t.Fatal(e)
	}
	second, e := Merge(b, a)
	if e != nil {
		t.Fatal(e)
	}
	if len(first.Observations) != 2 || first.Observations[0].ID != second.Observations[0].ID || !first.ExportedAt.Equal(second.ExportedAt) {
		t.Fatal("nondeterministic merge")
	}
	third, e := Merge(first, a)
	if e != nil || len(third.Observations) != 2 {
		t.Fatal("duplicate retained observation")
	}
	b.Source = "other"
	if _, e = Merge(a, b); e == nil {
		t.Fatal("merged different sources")
	}
	var buf bytes.Buffer
	w := boundedWriter{w: &buf, remaining: 2}
	if _, e = w.Write([]byte("123")); e == nil || buf.Len() != 0 {
		t.Fatal("metadata limit not enforced")
	}
}
