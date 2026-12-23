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

const usage = `rex-board [--provider codex|agy|pi|opencode] [--runtime ID] [--thread ID] [--project NAME] COMMAND
  context                         show runtime and session IDs, --block block:UUID to register a Rex pane
  list                            show tasks and drafts for this session
  project TASK_ID NAME            set project, use "" to clear
  create KEY TITLE [DESCRIPTION] [--attach FILE]...  add a task
  draft KEY TITLE [DESCRIPTION]   submit a draft for confirmation
  track KEY TITLE [DESCRIPTION]   reuse the current run's task or create a task
  confirm|discard DRAFT_ID
  progress|review|blocked|comment TASK_ID MESSAGE
  accept TASK_ID
  show TASK_ID                    full task, feedback and history
  comments TASK_ID                comments with their files, newest first
  attachments TASK_ID             all task and comment files
  download TASK_ID FILE_ID PATH   save verified bytes to a new local file
  action TASK_ID JSON              submit a revision-checked task action
  attach TASK_ID FILE              upload a file, use - for PNG on stdin
  show, comments, attachments and download also accept RB-001 style numbers.`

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
	if err := responseError(resp); err != nil {
		return err
	}
	return json.NewDecoder(resp.Body).Decode(output)
}

func responseError(resp *http.Response) error {
	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("%s: %s", resp.Status, body)
	}
	return nil
}

type sessionContext struct {
	SessionID string `json:"session_id"`
	RuntimeID string `json:"runtime_id"`
}

func (c client) list(id string, project *string) (any, error) {
	var board struct {
		Tasks []struct {
			domain.Task
			Links   []domain.Link    `json:"links"`
			Updates []domain.Update  `json:"updates"`
			Runs    []domain.TaskRun `json:"runs"`
		} `json:"tasks"`
		Drafts []domain.Proposal `json:"drafts"`
	}
	path := "/api/board"
	if project != nil {
		path += "?project=" + url.QueryEscape(*project)
	}
	if err := c.request(path, nil, &board); err != nil {
		return nil, err
	}
	items := []map[string]string{}
	for _, task := range board.Tasks {
		linked := false
		state := task.ColumnID
		for _, link := range task.Links {
			linked = linked || link.SessionID == id
		}
		if task.Links == nil {
			for _, u := range task.Updates {
				linked = linked || u.SessionID == id
			}
			for _, run := range task.Runs {
				linked = linked || run.SessionID == id
			}
		}
		if !linked {
			continue
		}
		if state == "" && len(task.Updates) > 0 {
			state = task.Updates[0].State
		}
		items = append(items, map[string]string{"task_id": task.ID, "title": task.Title, "project": task.Project, "state": state})
	}
	for _, p := range board.Drafts {
		if p.SessionID == id {
			items = append(items, map[string]string{"draft_id": p.ID, "title": p.Title, "project": p.Project, "state": p.State})
		}
	}
	return items, nil
}

// A nested agent may inherit a parent session ID. Prefer an explicit provider,
// then a matching shell marker, then a single unambiguous session variable.
func detectProvider(selected string) (string, string, error) {
	provider := domain.RuntimeProvider(strings.ToLower(strings.TrimSpace(selected)))
	if provider != "" {
		if !provider.Valid() {
			return "", "", fmt.Errorf("unsupported runtime provider %q", provider)
		}
		return string(provider), strings.TrimSpace(os.Getenv(domain.SessionEnv[provider])), nil
	}
	marker := os.Getenv("AI_AGENT")
	var thread string
	var count int
	for name, key := range domain.SessionEnv {
		id := strings.TrimSpace(os.Getenv(key))
		if id == "" {
			continue
		}
		if string(name) == marker {
			return marker, id, nil
		}
		provider, thread = name, id
		count++
	}
	if count > 1 {
		return "", "", errors.New("multiple agent session IDs are set, specify --provider")
	}
	if count == 0 {
		return "", "", errors.New("missing session, specify --provider and --thread")
	}
	return string(provider), thread, nil
}

func run(args []string) (any, error) {
	flags := flag.NewFlagSet("rex-board", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	provider := flags.String("provider", os.Getenv("REX_BOARD_PROVIDER"), "agent provider")
	runtimeID := flags.String("runtime", os.Getenv("REX_BOARD_RUNTIME_ID"), "registered runtime ID")
	var explicitBlock *string
	flags.Func("block", "Rex block ID", func(value string) error {
		explicitBlock = &value
		return nil
	})
	thread := flags.String("thread", "", "provider conversation ID")
	var project *string
	flags.Func("project", "project for create, draft, track or list", func(value string) error {
		project = &value
		return nil
	})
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
	var attachments []string
	if op == "create" && len(args) >= 4 {
		start := 3
		if args[start] != "--attach" {
			start++
		}
		for i := start; i < len(args); i += 2 {
			if args[i] != "--attach" || i+1 == len(args) || args[i+1] == "" || args[i+1] == "--attach" {
				return nil, errors.New(usage)
			}
			attachments = append(attachments, args[i+1])
		}
		args = args[:start]
	}
	if project != nil && op != "create" && op != "draft" && op != "track" && op != "list" {
		return nil, errors.New("--project applies to create, draft, track or list")
	}
	switch op {
	case "preview-window":
		if len(args) != 4 {
			return nil, errors.New("preview-window TASK FILE LOCALE")
		}
		path := "/api/tasks/" + url.PathEscape(args[1]) + "/attachments/" + url.PathEscape(args[2]) + "/preview-link"
		var link map[string]string
		if err := c.request(path, map[string]string{"locale": args[3]}, &link); err != nil {
			return nil, err
		}
		if strings.HasPrefix(link["url"], "/preview/") {
			link["url"] = c.base + link["url"]
		}
		return link, nil
	case "show", "comments", "attachments", "download":
		return c.readTask(args)
	case "action", "attach":
		if len(args) < 2 {
			return nil, errors.New(usage)
		}
		path := "/api/tasks/" + url.PathEscape(args[1])
		if op == "action" && len(args) == 3 {
			var a domain.Action
			if err := json.Unmarshal([]byte(args[2]), &a); err != nil {
				return nil, err
			}
			return post(path+"/actions", a)
		}
		if op == "attach" && len(args) == 3 {
			c.http.Timeout = 30 * time.Second
			return c.attach(path, args[2])
		}
		return nil, errors.New(usage)
	case "project":
		if len(args) != 3 {
			return nil, errors.New(usage)
		}
		return post("/api/tasks/"+url.PathEscape(args[1])+"/project", map[string]string{"project": args[2]})
	case "context", "list":
		if len(args) != 1 {
			return nil, errors.New(usage)
		}
	case "progress", "review", "blocked", "comment":
		if len(args) != 3 {
			return nil, errors.New(usage)
		}
	case "track", "create", "draft":
		if len(args) < 3 || len(args) > 4 {
			return nil, errors.New(usage)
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
	default:
		return nil, errors.New(usage)
	}
	providerID, currentThread, err := detectProvider(*provider)
	if err != nil {
		return nil, err
	}
	if *thread == "" {
		*thread = currentThread
	}
	if strings.TrimSpace(*thread) == "" {
		return nil, errors.New("missing session, specify --provider and --thread")
	}
	host, _ := os.Hostname()
	dir, _ := os.Getwd()
	var block string
	if explicitBlock != nil {
		block = *explicitBlock
	} else {
		block = terminalBlock(providerID, *thread, currentThread, os.Getenv("REX_BLOCK"))
	}
	if !strings.HasPrefix(block, "block:") || len(block) != 42 {
		block = ""
	}
	var session sessionContext
	err = c.request("/api/tracking/context", map[string]string{
		"block_id": block, "run_id": os.Getenv("REX_BOARD_RUN_ID"), "runtime_id": *runtimeID, "provider": providerID, "provider_session_id": *thread, "host": host, "workspace": dir,
	}, &session)
	if err != nil {
		return nil, err
	}
	switch op {
	case "context":
		return session, nil
	case "list":
		return c.list(session.SessionID, project)
	case "track", "create", "draft":
		if task := os.Getenv("REX_BOARD_TASK_ID"); op == "track" && task != "" {
			return map[string]string{"state": "existing", "task_id": task}, nil
		}
		input := domain.Intake{
			SessionID: session.SessionID, RequestID: args[1], Title: args[2],
			Description: strings.Join(args[3:], " "), Draft: op == "draft",
		}
		if project != nil {
			input.Project = *project
		}
		if len(attachments) > 0 {
			c.http.Timeout = 30 * time.Second
			defer func() {
				if len(input.StagedFiles) > 0 {
					_, _ = post("/api/tasks/staged-files/discard", map[string][]string{"ids": input.StagedFiles})
				}
			}()
			for _, path := range attachments {
				file, err := c.upload("/api/tasks/staged-files?", path)
				if err != nil {
					return nil, fmt.Errorf("attach %s: %w", path, err)
				}
				input.StagedFiles = append(input.StagedFiles, file.ID)
			}
		}
		return post("/api/tracking/intake", input)
	case "progress", "review", "blocked", "comment":
		if op == "comment" {
			path := "/api/tasks/" + url.PathEscape(args[1])
			var task domain.Task
			if err := c.request(path, nil, &task); err != nil {
				return nil, err
			}
			return post(path+"/actions", domain.Action{Action: "comment", Revision: task.Revision, SessionID: session.SessionID, Value: args[2]})
		}
		state := "in_progress"
		if op == "blocked" {
			state = "blocked"
		}
		if op == "review" {
			state = "in_review"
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
	if value == nil {
		return
	}
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
