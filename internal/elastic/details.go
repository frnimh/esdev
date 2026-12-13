package elastic

import (
	"context"
	"encoding/json"
	"fmt"
)

type Health struct {
	Name       string `json:"cluster_name"`
	Status     string `json:"status"`
	Nodes      int    `json:"number_of_nodes"`
	DataNodes  int    `json:"number_of_data_nodes"`
	Active     int    `json:"active_shards"`
	Unassigned int    `json:"unassigned_shards"`
	Relocating int    `json:"relocating_shards"`
	Pending    int    `json:"number_of_pending_tasks"`
}

type Node struct {
	Name   string `json:"name"`
	Role   string `json:"node.role"`
	Master string `json:"master"`
	CPU    string `json:"cpu"`
	Heap   string `json:"heap.percent"`
	RAM    string `json:"ram.percent"`
}

type Details struct {
	Health              Health
	Nodes               []Node
	HealthErr, NodesErr error
}

func (c *Client) Details(ctx context.Context) Details {
	var d Details
	get := func(path string, dst any) error {
		res := c.Run(ctx, Request{Method: "GET", Path: path})
		if res.Err != nil {
			return res.Err
		}
		if res.Code != 200 {
			return fmt.Errorf("HTTP %s", res.Status)
		}
		if res.Truncated {
			return fmt.Errorf("response exceeds 1 MiB")
		}
		return json.Unmarshal(res.Data, dst)
	}
	d.HealthErr = get("/_cluster/health", &d.Health)
	d.NodesErr = get("/_cat/nodes?format=json&h=name,node.role,master,cpu,heap.percent,ram.percent&s=name", &d.Nodes)
	return d
}
