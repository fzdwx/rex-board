package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
)

type boardSnapshot struct {
	GeneratedAt time.Time               `json:"generated_at"`
	Tasks       []boardTask             `json:"tasks"`
	Runtimes    []domain.AgentRuntime   `json:"runtimes"`
	Sessions    []domain.RuntimeSession `json:"sessions"`
}

type boardTask struct {
	domain.Task
	Runs []domain.TaskRun `json:"runs"`
}

type boardClient struct {
	httpClient *http.Client
	baseURL    string
}

func (client boardClient) snapshot(ctx context.Context) (boardSnapshot, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(client.baseURL, "/")+"/api/board", nil)
	if err != nil {
		return boardSnapshot{}, err
	}
	response, err := client.httpClient.Do(request)
	if err != nil {
		return boardSnapshot{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 8*1024))
		return boardSnapshot{}, fmt.Errorf("board API returned %s: %s", response.Status, strings.TrimSpace(string(body)))
	}
	var snapshot boardSnapshot
	if err := json.NewDecoder(response.Body).Decode(&snapshot); err != nil {
		return boardSnapshot{}, err
	}
	return snapshot, nil
}

func main() {
	apiURL := flag.String("api-url", "http://127.0.0.1:4318", "rex-boardd HTTP URL")
	interval := flag.Duration("interval", time.Second, "board refresh interval")
	flag.Parse()
	if *interval <= 0 {
		*interval = time.Second
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client := boardClient{httpClient: &http.Client{Timeout: 5 * time.Second}, baseURL: *apiURL}
	defer showCursor()
	hideCursor()

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	for {
		if err := renderOnce(ctx, client); err != nil {
			renderError(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func renderOnce(ctx context.Context, client boardClient) error {
	snapshot, err := client.snapshot(ctx)
	if err != nil {
		return err
	}
	clearScreen()
	fmt.Println("Rex Board")
	fmt.Println("=========")
	fmt.Println()
	fmt.Printf("Runtimes: %d   Sessions: %d\n", len(snapshot.Runtimes), len(snapshot.Sessions))
	fmt.Println()
	fmt.Println("Tasks")
	fmt.Println("-----")
	if len(snapshot.Tasks) == 0 {
		fmt.Println("No tasks yet.")
		return nil
	}

	runtimeNames := make(map[string]string, len(snapshot.Runtimes))
	for _, runtime := range snapshot.Runtimes {
		runtimeNames[runtime.ID] = firstNonEmpty(runtime.Name, runtime.ID, "unassigned")
	}
	sessionNames := make(map[string]string, len(snapshot.Sessions))
	for _, session := range snapshot.Sessions {
		sessionNames[session.ID] = firstNonEmpty(session.ProviderSessionID, session.ID, "")
	}

	for _, task := range snapshot.Tasks {
		status, runtimeName, sessionID := taskDetails(task, runtimeNames, sessionNames)
		fmt.Printf("[%s] %s\n", status, firstNonEmpty(task.Title, "Untitled task"))
		fmt.Printf("  runtime: %s\n", runtimeName)
		if sessionID != "" {
			fmt.Printf("  session: %s\n", sessionID)
		}
		fmt.Println()
	}
	return nil
}

func taskDetails(task boardTask, runtimeNames, sessionNames map[string]string) (string, string, string) {
	if len(task.Runs) == 0 {
		return firstNonEmpty(task.ColumnID, "pending"), "unassigned", ""
	}
	run := task.Runs[0]
	runtimeName := firstNonEmpty(runtimeNames[run.RuntimeID], run.RuntimeID, "unassigned")
	sessionID := firstNonEmpty(sessionNames[run.SessionID], run.SessionID, "")
	return firstNonEmpty(task.ColumnID, string(run.Status), string(domain.RunStatusQueued)), runtimeName, sessionID
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func renderError(err error) {
	clearScreen()
	fmt.Println("Rex Board")
	fmt.Println("=========")
	fmt.Println()
	if errors.Is(err, context.Canceled) {
		return
	}
	fmt.Printf("Board API error: %v\n", err)
}

func clearScreen() {
	fmt.Print("\x1b[2J\x1b[H")
}

func hideCursor() {
	fmt.Print("\x1b[?25l")
}

func showCursor() {
	fmt.Print("\x1b[?25h")
}
