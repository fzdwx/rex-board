package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
)

const usage = `rex-board [--provider codex|agy] [--runtime ID] [--thread ID] COMMAND
  context                              show current session and effective policy
  mode [auto|confirm|manual|inherit]     set current session policy
  mode MODE global                      change the default
  mode MODE provider|runtime|session ID  override or inherit
  track KEY TITLE [DESCRIPTION]          submit a development request using policy
  create KEY TITLE [DESCRIPTION]         explicit user request to create a card
  list                                 show tasks and drafts for this session
  confirm|discard DRAFT_ID
  progress|review TASK_ID MESSAGE
  accept TASK_ID`

type client struct {
	base string
	http *http.Client
}

func (c client) request(path string, input, output any) error {
	var resp *http.Response
	var err error
	if input == nil {
		resp, err = c.http.Get(c.base + path)
	} else {
		body, encodeErr := json.Marshal(input)
		if encodeErr != nil {
			return encodeErr
		}
		resp, err = c.http.Post(c.base+path, "application/json", bytes.NewReader(body))
	}
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("%s: %s", resp.Status, body)
	}
	return json.NewDecoder(resp.Body).Decode(output)
}

type sessionContext struct {
	SessionID string        `json:"session_id"`
	RuntimeID string        `json:"runtime_id"`
	Policy    domain.Policy `json:"policy"`
}

func (c client) list(id string) (any, error) {
	var board struct {
		Tasks []struct {
			domain.Task
			Updates []domain.Update  `json:"updates"`
			Runs    []domain.TaskRun `json:"runs"`
		} `json:"tasks"`
		Drafts []domain.Proposal `json:"drafts"`
	}
	if err := c.request("/api/board", nil, &board); err != nil {
		return nil, err
	}
	items := []map[string]string{}
	for _, task := range board.Tasks {
		linked := false
		state := ""
		for _, u := range task.Updates {
			linked = linked || u.SessionID == id
		}
		for _, run := range task.Runs {
			linked = linked || run.SessionID == id
		}
		if !linked {
			continue
		}
		if len(task.Updates) > 0 {
			state = task.Updates[0].State
		}
		items = append(items, map[string]string{"task_id": task.ID, "title": task.Title, "state": state})
	}
	for _, p := range board.Drafts {
		if p.SessionID == id {
			items = append(items, map[string]string{"draft_id": p.ID, "title": p.Title, "state": p.State})
		}
	}
	return items, nil
}

func run(args []string) (any, error) {
	flags := flag.NewFlagSet("rex-board", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	provider := flags.String("provider", os.Getenv("REX_BOARD_PROVIDER"), "agent provider")
	runtimeID := flags.String("runtime", os.Getenv("REX_BOARD_RUNTIME_ID"), "registered runtime ID")
	thread := flags.String("thread", "", "provider conversation ID")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	args = flags.Args()
	if len(args) == 0 {
		return nil, errors.New(usage)
	}
	base := strings.TrimRight(os.Getenv("REX_BOARD_URL"), "/")
	if base == "" {
		base = "http://127.0.0.1:4318"
	}
	c := client{base, &http.Client{Timeout: 5 * time.Second}}
	post := func(path string, body any) (any, error) {
		var value any
		err := c.request(path, body, &value)
		return value, err
	}
	op := args[0]
	switch op {
	case "mode":
		if len(args) == 3 && args[2] == "global" {
			return post("/api/tracking/policy", domain.Policy{Scope: "global", Mode: domain.TrackingMode(args[1])})
		}
		if len(args) == 4 && args[2] != "global" {
			return post("/api/tracking/policy", domain.Policy{Scope: args[2], ID: args[3], Mode: domain.TrackingMode(args[1])})
		}
	case "accept", "confirm", "discard":
		if len(args) != 2 {
			return nil, errors.New(usage)
		}
		id := url.PathEscape(args[1])
		if op == "accept" {
			return post("/api/tasks/"+id+"/updates", domain.Update{State: "done"})
		}
		state := "created"
		if op == "discard" {
			state = "discarded"
		}
		return post("/api/tracking/drafts/"+id, map[string]string{"state": state})
	}
	threads := map[string]string{"codex": os.Getenv("CODEX_THREAD_ID"), "agy": os.Getenv("ANTIGRAVITY_CONVERSATION_ID")}
	if *provider == "" {
		for name, id := range threads {
			if id == "" {
				continue
			}
			if *provider != "" {
				return nil, errors.New("both session IDs are set, specify --provider")
			}
			*provider = name
		}
	}
	if *thread == "" {
		*thread = threads[*provider]
	}
	if *thread == "" || (*provider != "codex" && *provider != "agy") {
		return nil, errors.New("missing session, specify --provider and --thread")
	}
	host, _ := os.Hostname()
	dir, _ := os.Getwd()
	var session sessionContext
	err := c.request("/api/tracking/context", map[string]string{
		"run_id": os.Getenv("REX_BOARD_RUN_ID"), "runtime_id": *runtimeID, "provider": *provider, "provider_session_id": *thread, "host": host, "workspace": dir,
	}, &session)
	if err != nil {
		return nil, err
	}
	switch op {
	case "context", "mode":
		if len(args) == 1 {
			return session, nil
		}
		if op == "mode" && len(args) == 2 {
			return post("/api/tracking/policy", domain.Policy{Scope: "session", ID: session.SessionID, Mode: domain.TrackingMode(args[1])})
		}
	case "list":
		return c.list(session.SessionID)
	case "track", "create":
		if len(args) < 3 || len(args) > 4 {
			return nil, errors.New(usage)
		}
		if task := os.Getenv("REX_BOARD_TASK_ID"); op == "track" && task != "" {
			return map[string]string{"state": "existing", "task_id": task}, nil
		}
		return post("/api/tracking/intake", domain.Intake{SessionID: session.SessionID, RequestID: args[1], Title: args[2], Description: strings.Join(args[3:], " "), Explicit: op == "create"})
	case "progress", "review":
		if len(args) != 3 {
			return nil, errors.New(usage)
		}
		state := "in_progress"
		if op == "review" {
			state = "review"
		}
		return post("/api/tasks/"+url.PathEscape(args[1])+"/updates", domain.Update{SessionID: session.SessionID, State: state, Message: args[2]})
	}
	return nil, errors.New(usage)
}

func main() {
	value, err := run(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
