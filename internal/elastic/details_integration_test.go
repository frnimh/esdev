//go:build integration && go1.27

package elastic

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/frnimh/esdev/internal/config"
)

func TestDetails(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name      string
		denyNodes bool
	}{{"all", false}, {"limited permissions", true}} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/_cluster/health":
					io.WriteString(w, `{"cluster_name":"test","status":"yellow","number_of_nodes":3,"unassigned_shards":2}`)
				case "/_cat/nodes":
					if test.denyNodes {
						w.WriteHeader(403)
						return
					}
					io.WriteString(w, `[{"name":"node1","master":"*","heap.percent":"30","cpu":"12","ram.percent":"10","node.role":"m"}]`)
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
				}
			}))
			c, err := New(config.Connection{Name: "test", Host: "example.com", Port: 9200, ReadOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			c.http.Transport = srv.Client().Transport
			defer c.Close()
			d := c.Details(t.Context())
			if d.HealthErr != nil || d.Health.Status != "yellow" || d.Health.Nodes != 3 || d.Health.Unassigned != 2 {
				t.Fatalf("health: %+v", d)
			}
			if test.denyNodes != (d.NodesErr != nil) {
				t.Fatalf("nodes error %v", d.NodesErr)
			}
			if !test.denyNodes && (len(d.Nodes) != 1 || d.Nodes[0].Heap != "30") {
				t.Fatalf("nodes: %+v", d.Nodes)
			}
		})
	}
}
