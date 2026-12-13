package sources

import "testing"

// A restart drops a connected network and the next pass connects it again
// with the stored settings; a restart of a network nobody runs only asks for
// a pass.
func TestIRCRestartReconnectsOneNetwork(t *testing.T) {
	x := newIRCFix(t, 0)
	x.start()
	x.ready()
	if !x.rt.IsRunning(x.netID) || x.rt.IsRunning(x.netID+100) {
		t.Fatal("IsRunning does not match the running networks")
	}
	x.rt.Restart(x.netID)
	waitFor(t, "second connection", func() bool { return x.srv.connections() >= 2 })
	x.ready()
	if !x.rt.IsRunning(x.netID) {
		t.Fatal("the network was not started again")
	}
	x.rt.Restart(x.netID + 100)
}
