package cmd

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync GitHub commits and update task statuses",
	RunE: func(cmd *cobra.Command, args []string) error {
		projectID, err := requireActiveProject()
		if err != nil {
			return err
		}

		p, err := db.GetProject(projectID)
		if err != nil {
			return err
		}

		if p.Repo == "" {
			return fmt.Errorf("no repo linked. Run: pmai project link <owner/repo>")
		}

		return syncRepo(projectID, p.Repo)
	},
}

type ghCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name string `json:"name"`
			Date string `json:"date"`
		} `json:"author"`
	} `json:"commit"`
}

func syncRepo(projectID int64, repo string) error {
	color.Cyan("Syncing commits from %s...", repo)

	out, err := exec.Command("gh", "api",
		fmt.Sprintf("repos/%s/commits?per_page=30", repo),
	).Output()
	if err != nil {
		return fmt.Errorf("failed to fetch commits: %w", err)
	}

	var commits []ghCommit
	if err := json.Unmarshal(out, &commits); err != nil {
		return fmt.Errorf("failed to parse commits: %w", err)
	}

	newCount := 0
	taskRefRegex := regexp.MustCompile(`#(\d+)`)
	doneRegex := regexp.MustCompile(`(?i)(fix(es|ed)?|close[sd]?|resolve[sd]?|complete[sd]?)\s+#(\d+)`)
	progressRegex := regexp.MustCompile(`(?i)(feat|wip|start|work|impl)`)

	for _, c := range commits {
		if db.CommitExists(c.SHA) {
			continue
		}

		ts, _ := time.Parse(time.RFC3339, c.Commit.Author.Date)
		if err := db.SaveCommit(projectID, c.SHA, c.Commit.Author.Name, c.Commit.Message, ts); err != nil {
			continue
		}
		newCount++

		firstLine := strings.Split(c.Commit.Message, "\n")[0]
		fmt.Printf("  + %s: %s\n", color.YellowString(c.Commit.Author.Name), firstLine)

		// Check for task completion keywords
		doneMatches := doneRegex.FindAllStringSubmatch(c.Commit.Message, -1)
		for _, match := range doneMatches {
			taskID, _ := strconv.ParseInt(match[3], 10, 64)
			if t, err := db.GetTask(taskID); err == nil {
				if t.Status != "done" {
					db.UpdateTaskStatus(taskID, "done")
					color.Green("    -> Task #%d %q marked done", taskID, t.Title)
				}
			}
		}

		// Check for task references (move to in_progress if in backlog/todo)
		if doneMatches == nil {
			refs := taskRefRegex.FindAllStringSubmatch(c.Commit.Message, -1)
			for _, ref := range refs {
				taskID, _ := strconv.ParseInt(ref[1], 10, 64)
				if t, err := db.GetTask(taskID); err == nil {
					if (t.Status == "backlog" || t.Status == "todo") && progressRegex.MatchString(c.Commit.Message) {
						db.UpdateTaskStatus(taskID, "in_progress")
						color.Yellow("    -> Task #%d %q moved to in_progress", taskID, t.Title)
					}
				}
			}
		}
	}

	if newCount == 0 {
		fmt.Println("  No new commits found.")
	} else {
		color.Green("  Synced %d new commits.", newCount)
	}

	return nil
}

func init() {
	rootCmd.AddCommand(syncCmd)
}
