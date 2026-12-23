package kernel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScheduleSetModemID(t *testing.T) {
	old := schedStoreInst
	t.Cleanup(func() { schedStoreInst = old })
	mgr, _ := newTestManagerWithCells()
	target := &Modem{ID: 1, ATPort: testPortName(4)}
	mgr.modems[target.ID] = target

	for _, actions := range []string{
		`"start_actions":[{"kind":"airplane_off"}]`,
		`"start_action":{"kind":"airplane_off"}`,
	} {
		schedStoreInst = NewSchedStore()
		body := `{"id":"task1","modem_id":1,"start_time":"08:00",` + actions + `}`
		req := httptest.NewRequest(http.MethodPost, "/api/schedule/set", strings.NewReader(body))
		rec := httptest.NewRecorder()
		apiScheduleSet(mgr)(rec, req)
		tasks := schedSnapshot()
		if len(tasks) != 1 || tasks[0].ModemKey != quotaKey(target) || tasks[0].Port != target.ATPort {
			t.Fatalf("expected task on modem 1, got %s", rec.Body.String())
		}
	}
}
