package platform

import "testing"

func TestSingleEngine(t *testing.T) {
	t.Setenv("FLUX_DATA_DIR", t.TempDir())
	unlock, e := Lock()
	if e != nil {
		t.Fatal(e)
	}
	if second, e := Lock(); e == nil {
		second()
		unlock()
		t.Fatal("second engine admitted")
	}
	unlock()
	again, e := Lock()
	if e != nil {
		t.Fatal("released lock not reusable", e)
	}
	again()
}
