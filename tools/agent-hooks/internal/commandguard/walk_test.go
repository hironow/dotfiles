package commandguard

import (
	"slices"
	"testing"
)

func TestWalkKeepsCommandAndArgumentsAfterRTKRun(t *testing.T) {
	w := commandWalk{atStart: true}
	for _, token := range []string{"rtk", "run", "sample", "item"} {
		w.step(token)
	}
	if w.name != "sample" || !slices.Equal(w.args, []string{"item"}) {
		t.Errorf("walked command = %q, args = %q; want sample with argument item", w.name, w.args)
	}
}
