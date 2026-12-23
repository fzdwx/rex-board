package storage

import (
	"context"
	"database/sql"

	"github.com/fzdwx/rex-board/internal/domain"
)

func fixedColumns() []domain.Column {
	return []domain.Column{{ID: "todo"}, {ID: "in_progress"}, {ID: "in_review"}, {ID: "blocked"}, {ID: "done"}, {ID: "backlog"}, {ID: "cancelled"}}
}

type node struct {
	id, state, reason string
	parent            *node
	children          []*node
	needs             map[*node]bool
}

func loadGraph(ctx context.Context, tx *sql.Tx) (map[string]*node, error) {
	nodes := map[string]*node{}
	rows, err := tx.QueryContext(ctx, "SELECT task_id,column_id,status_reason FROM task_fields")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		n := &node{}
		if err = rows.Scan(&n.id, &n.state, &n.reason); err != nil {
			return nil, err
		}
		nodes[n.id] = n
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	edges, err := tx.QueryContext(ctx, "SELECT source,target,kind,require_done FROM relations WHERE kind <> 'related'")
	if err != nil {
		return nil, err
	}
	defer edges.Close()
	for edges.Next() {
		var from, to, kind string
		var strict bool
		if err = edges.Scan(&from, &to, &kind, &strict); err != nil {
			return nil, err
		}
		a, b := nodes[from], nodes[to]
		if kind == "parent" {
			b.parent = a
			a.children = append(a.children, b)
		} else {
			if b.needs == nil {
				b.needs = map[*node]bool{}
			}
			b.needs[a] = strict
		}
	}
	return nodes, edges.Err()
}

// A leaf inherits all ancestor prerequisites. A prerequisite on a parent
// reaches every leaf under it, including through nested groups.
func cyclic(nodes map[string]*node) bool {
	visiting, done := map[*node]bool{}, map[*node]bool{}
	var visit func(*node) bool
	visit = func(n *node) bool {
		if done[n] {
			return false
		}
		if visiting[n] {
			return true
		}
		visiting[n] = true
		for _, child := range n.children {
			if visit(child) {
				return true
			}
		}
		if len(n.children) == 0 {
			// Map iteration can reach a leaf below a parent cycle before DFS
			// visits the cycle itself. A valid chain visits at most len(nodes).
			remaining := len(nodes)
			for p := n; p != nil; p = p.parent {
				if remaining == 0 {
					return true
				}
				remaining--
				for need := range p.needs {
					if visit(need) {
						return true
					}
				}
			}
		}
		visiting[n] = false
		done[n] = true
		return false
	}
	for _, n := range nodes {
		if visit(n) {
			return true
		}
	}
	return false
}

func (n *node) gate() (waiting, broken bool) {
	for p := n; p != nil; p = p.parent {
		for pre, strict := range p.needs {
			switch pre.state {
			case "done":
			case "in_review":
				waiting = waiting || strict
			case "cancelled":
				broken = true
			default:
				waiting = true
			}
		}
	}
	return
}

func (n *node) derive() (string, string) {
	counts := map[string]int{}
	for _, c := range n.children {
		counts[c.state]++
	}
	live := len(n.children) - counts["cancelled"]
	reviewed := counts["done"] + counts["in_review"]
	switch {
	case live == 0:
		return "blocked", "all_cancelled"
	case counts["done"] == live:
		return "done", ""
	case reviewed == live:
		return "in_review", ""
	case counts["in_progress"] > 0:
		return "in_progress", ""
	case counts["blocked"] > 0:
		return "blocked", ""
	case reviewed > 0:
		return "in_progress", ""
	case counts["todo"] > 0:
		return "todo", ""
	default:
		return "backlog", ""
	}
}

func setDerived(ctx context.Context, tx *sql.Tx, id, state, reason string) error {
	now := nowStamp()
	_, err := tx.ExecContext(ctx, `UPDATE task_fields SET revision=revision+1,column_id=?,status_reason=?,position=0,active_run='' WHERE task_id=?;
 UPDATE tasks SET updated_at=? WHERE id=?;
 INSERT INTO activity(id,task_id,kind,body,created_at,actor) VALUES(?,?,?,?,?,'system')`, state, reason, id, now, id, newID("event"), id, "status", state, now)
	return err
}

func reconcile(ctx context.Context, tx *sql.Tx, validate bool) error {
	nodes, err := loadGraph(ctx, tx)
	if err != nil {
		return err
	}
	if validate && cyclic(nodes) {
		return ErrConflict
	}
	// Cancellation is explicit, so dependency gates can be evaluated before
	// rolling child statuses up the tree. Archived tasks remain in the graph.
	var settle func(*node) error
	settle = func(n *node) error {
		for _, child := range n.children {
			if err := settle(child); err != nil {
				return err
			}
		}
		if n.state == "cancelled" {
			return nil
		}
		state, reason := n.state, n.reason
		if len(n.children) > 0 {
			state, reason = n.derive()
		} else {
			_, broken := n.gate()
			switch {
			case broken && (state == "todo" || state == "in_progress" || state == "in_review"):
				state, reason = "blocked", "dependency_cancelled"
			case !broken && reason == "dependency_cancelled":
				state, reason = "todo", ""
			case reason == "all_cancelled":
				reason = ""
			}
		}
		if state == n.state && reason == n.reason {
			return nil
		}
		n.state, n.reason = state, reason
		return setDerived(ctx, tx, n.id, state, reason)
	}
	for _, n := range nodes {
		if n.parent == nil {
			if err := settle(n); err != nil {
				return err
			}
		}
	}
	return nil
}

const descendants = `WITH RECURSIVE tree(id) AS (
 SELECT target FROM relations WHERE source=? AND kind='parent'
 UNION SELECT r.target FROM relations r JOIN tree ON r.source=tree.id WHERE r.kind='parent'
) `

func checkTransition(ctx context.Context, tx *sql.Tx, id, from, to string) error {
	if from == to || from == "cancelled" {
		return nil
	}
	var parent bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM relations WHERE source=? AND kind='parent')", id).Scan(&parent); err != nil {
		return err
	}
	if !parent {
		return nil
	}
	if to != "cancelled" {
		return ErrConflict
	}
	rows, err := tx.QueryContext(ctx, descendants+`SELECT task_id FROM task_fields WHERE task_id IN tree AND column_id NOT IN ('done','cancelled')`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var child string
		if err = rows.Scan(&child); err != nil {
			return err
		}
		ids = append(ids, child)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, child := range ids {
		if err = setDerived(ctx, tx, child, "cancelled", ""); err != nil {
			return err
		}
	}
	return nil
}

func archiveTree(ctx context.Context, tx *sql.Tx, id string, archive bool) error {
	_, err := tx.ExecContext(ctx, descendants+`UPDATE task_fields SET archived=?,revision=revision+1
 WHERE (task_id=? OR task_id IN tree) AND archived<>?`, id, archive, id, archive)
	return err
}

// An explicit change or a newer execution severs the association with an old run.
func runTransition(ctx context.Context, tx *sql.Tx, runID, state, reason string, finished bool) error {
	var id string
	err := tx.QueryRowContext(ctx, `UPDATE task_fields SET revision=revision+1,column_id=?,status_reason=?,position=0,
 active_run=CASE WHEN ? THEN '' ELSE active_run END WHERE active_run=?
 RETURNING task_id`, state, reason, finished, runID).Scan(&id)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	now := nowStamp()
	_, err = tx.ExecContext(ctx, `UPDATE tasks SET updated_at=? WHERE id=?;
 INSERT INTO activity(id,task_id,kind,body,created_at,actor,session_id)
 SELECT ?,task_id,'status',?,?,'system',session_id FROM task_runs WHERE id=?`, now, id, newID("event"), state, now, runID)
	if err != nil {
		return err
	}
	return reconcile(ctx, tx, false)
}
