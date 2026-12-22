package api_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/liftedkilt/openchore/internal/model"
)

func TestAdministratorCanStopParticipating(t *testing.T) {
	t.Chdir(t.TempDir())
	env := setupTest(t)
	env.createAdmin(t)
	task := env.createScheduledChore(t, "Parent task", 1, map[string]any{"points_value": 4})
	complete := fmt.Sprintf("/api/schedules/%d/complete", task)
	if _, err := env.db.Exec("INSERT INTO point_transactions (user_id, amount, reason) VALUES (1, 7, 'admin_adjust')"); err != nil {
		t.Fatal(err)
	}

	env.expectStatus(t, "PUT", "/api/users/1", map[string]bool{"admin_only": true}, adminHeaders(), http.StatusOK).Body.Close()
	env.expectStatus(t, "POST", complete, map[string]string{"completion_date": time.Now().Format(model.DateFormat)}, adminHeaders(), http.StatusForbidden).Body.Close()
	env.expectStatus(t, "GET", "/api/users/1/streak", nil, adminHeaders(), http.StatusNotFound).Body.Close()
	var tasks []model.ScheduledChore
	decodeBody(t, env.expectStatus(t, "GET", "/api/users/1/chores", nil, nil, http.StatusOK), &tasks)
	if len(tasks) != 0 {
		t.Fatalf("disabled administrator still has tasks: %v", tasks)
	}
	var balances []map[string]any
	decodeBody(t, env.expectStatus(t, "GET", "/api/points/balances", nil, adminHeaders(), http.StatusOK), &balances)
	if len(balances) != 0 {
		t.Fatalf("disabled administrator still appears in balances: %v", balances)
	}
	if balance, err := env.store.GetPointBalance(t.Context(), 1); balance != 7 || err != nil {
		t.Fatalf("historical balance changed: %d (%v)", balance, err)
	}

	env.expectStatus(t, "PUT", "/api/users/1", map[string]bool{"admin_only": false}, adminHeaders(), http.StatusOK).Body.Close()
	decodeBody(t, env.expectStatus(t, "GET", "/api/users/1/chores", nil, nil, http.StatusOK), &tasks)
	if len(tasks) != 1 {
		t.Fatalf("existing task did not return after reactivation: %v", tasks)
	}
}
