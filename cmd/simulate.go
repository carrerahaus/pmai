package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/carrerahaus/pmai/internal/ai"
	internalmodels "github.com/carrerahaus/pmai/internal/models"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var simulateCmd = &cobra.Command{
	Use:   "simulate",
	Short: "Run a full simulation with fake project, team, and async coordination",
	RunE:  runSimulation,
}

func init() {
	rootCmd.AddCommand(simulateCmd)
}

func runSimulation(cmd *cobra.Command, args []string) error {
	bold := color.New(color.Bold)

	bold.Println("\n========================================")
	bold.Println("   PMAI SIMULATION")
	bold.Println("   Luna - Mobile Banking App")
	bold.Println("========================================\n")

	// Clean previous simulation data
	cleanSimulation()

	apiKey := os.Getenv("GEMINI_API_KEY")
	var aiClient *ai.Client
	if apiKey != "" {
		var err error
		aiClient, err = ai.NewClient(context.Background(), apiKey)
		if err == nil {
			defer aiClient.Close()
		}
	}

	// ── DAY 0: Setup ──────────────────────────────────────
	printDay(0, "Project Setup")

	fmt.Println("Creating project...")
	proj, err := db.CreateProject("Luna", "Mobile banking app with biometric auth, transfers, and account management")
	if err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	cfg.SetActiveProject("Luna")
	color.Green("  Project: Luna (id: %d)\n", proj.ID)

	// Create test GitHub repo
	fmt.Println("\nSetting up test GitHub repo...")
	repo := "carrerahaus/luna-test-project"
	if err := setupTestRepo(repo); err != nil {
		color.Yellow("  Repo setup skipped: %v", err)
		color.Yellow("  (Continuing without GitHub sync)")
	} else {
		db.LinkRepo(proj.ID, repo)
		color.Green("  Linked repo: %s", repo)
	}

	// Add team
	fmt.Println("\nAdding team members...")
	type member struct {
		name, email, github, role, pattern string
	}
	team := []member{
		{"Ana Martinez", "ana@luna.dev", "anamartinez", "Frontend Lead", "fast"},
		{"Carlos Ruiz", "carlos@luna.dev", "carlosruiz", "Backend Engineer", "normal"},
		{"Diego Lopez", "diego@luna.dev", "diegolopez", "DevOps Engineer", "slow"},
		{"Maria Santos", "maria@luna.dev", "mariasantos", "UX Designer", "unresponsive"},
	}
	for _, m := range team {
		tm, _ := db.AddTeamMember(proj.ID, m.name, m.email, m.github, m.role, m.pattern)
		fmt.Printf("  + %s (%s) — %s responder\n", tm.Name, tm.Role, tm.ResponsePattern)
	}

	// Create sprint
	fmt.Println("\nCreating sprint...")
	baseDate := time.Now().AddDate(0, 0, -5) // Sprint started 5 days ago
	sprint, _ := db.CreateSprint(proj.ID, "Sprint 1 - Core Features",
		"Deliver login, auth API, CI/CD, and wireframes",
		baseDate.Format("2006-01-02"),
		baseDate.AddDate(0, 0, 14).Format("2006-01-02"))
	db.UpdateSprintStatus(sprint.ID, "active")
	color.Green("  Sprint: %s (active)\n", sprint.Name)

	// Create tasks and assign
	fmt.Println("\nCreating and assigning tasks...")
	type taskDef struct {
		title, desc, priority, assignee string
	}
	tasks := []taskDef{
		{"Login Screen UI", "Implement login form with email/password and biometric option", "high", "Ana Martinez"},
		{"Auth API Endpoints", "JWT-based auth with login, register, refresh, logout", "critical", "Carlos Ruiz"},
		{"CI/CD Pipeline", "GitHub Actions with build, test, lint, deploy stages", "high", "Diego Lopez"},
		{"App Wireframes", "Complete wireframes for all main flows: login, dashboard, transfer, settings", "high", "Maria Santos"},
		{"Dashboard UI", "Main dashboard with account balance, recent transactions, quick actions", "medium", "Ana Martinez"},
		{"Transfer API", "Internal and external transfer endpoints with validation", "medium", "Carlos Ruiz"},
		{"Database Schema", "Design and implement PostgreSQL schema for users, accounts, transactions", "critical", "Carlos Ruiz"},
		{"Security Audit Prep", "Document security measures, prepare for pen test", "low", "Diego Lopez"},
	}

	sprintID := sprint.ID
	assignedTime := baseDate
	for _, t := range tasks {
		task, _ := db.CreateTask(proj.ID, t.title, t.desc, t.priority, "", t.assignee, &sprintID)
		db.UpdateTaskStatus(task.ID, "todo")
		// Set assigned_at to simulated past time
		db.UpdateTask(task.ID, map[string]any{"assigned_at": assignedTime})
		fmt.Printf("  #%d %-25s -> %s [%s]\n", task.ID, t.title, t.assignee, t.priority)
	}

	// Generate assignment messages
	if aiClient != nil {
		fmt.Println("\nAI generating assignment messages...")
		for _, t := range tasks {
			msg, err := aiClient.AssignmentMessage(
				context.Background(),
				t.assignee, "", t.title, t.desc, t.priority,
			)
			if err == nil {
				member, _ := db.GetTeamMemberByName(proj.ID, t.assignee)
				task, _ := findTaskByTitle(proj.ID, t.title)
				if member != nil && task != nil {
					db.SaveMessageAt(proj.ID, task.ID, member.ID, member.Name, msg, "assignment", 0, assignedTime)
					color.HiBlack("  -> %s: %s", t.assignee, truncateMsg(msg, 80))
				}
			}
		}
	}

	pause()

	// ── DAY 1: First activity ──────────────────────────────
	day1 := baseDate.Add(24 * time.Hour)
	printDay(1, "First Activity Check")

	fmt.Println("Simulating GitHub activity...")

	// Ana pushes commit for task #1
	pushTestCommit(repo, "Ana Martinez", "ana@luna.dev",
		"feat: implement login form with email/password fields (#1)")
	// Carlos pushes commit for task #7 (DB schema)
	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev",
		"feat: add PostgreSQL schema for users and accounts (#7)")

	fmt.Println("  Ana pushed: login form implementation (#1)")
	fmt.Println("  Carlos pushed: database schema (#7)")
	fmt.Println("  Diego: no activity")
	fmt.Println("  Maria: no activity")

	// Sync commits
	if proj.Repo != "" {
		fmt.Println("\nSyncing GitHub...")
		syncRepo(proj.ID, proj.Repo)
	}

	// Update task statuses to simulate progress
	updateTaskByTitle(proj.ID, "Login Screen UI", "in_progress")
	updateTaskByTitle(proj.ID, "Database Schema", "in_progress")

	fmt.Println("\nRunning follow-up check...")
	runFollowUps(proj.ID, day1)

	pause()

	// ── DAY 2: Mixed progress ──────────────────────────────
	day2 := baseDate.Add(48 * time.Hour)
	printDay(2, "Mixed Progress")

	fmt.Println("Simulating GitHub activity...")

	// Ana completes task #1
	pushTestCommit(repo, "Ana Martinez", "ana@luna.dev",
		"feat: add biometric auth toggle, complete login screen. Closes #1")
	// Carlos pushes on auth API
	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev",
		"feat: implement JWT auth middleware and login endpoint (#2)")

	fmt.Println("  Ana pushed: completed login screen (closes #1)")
	fmt.Println("  Carlos pushed: auth middleware + login endpoint (#2)")
	fmt.Println("  Diego: still no activity")
	fmt.Println("  Maria: still no activity")

	if proj.Repo != "" {
		fmt.Println("\nSyncing GitHub...")
		syncRepo(proj.ID, proj.Repo)
	}

	updateTaskByTitle(proj.ID, "Login Screen UI", "done")
	updateTaskByTitle(proj.ID, "Auth API Endpoints", "in_progress")

	fmt.Println("\nRunning follow-up check...")
	runFollowUps(proj.ID, day2)

	pause()

	// ── DAY 3: Diego responds, Maria still silent ──────────
	day3 := baseDate.Add(72 * time.Hour)
	printDay(3, "Diego Wakes Up, Maria MIA")

	fmt.Println("Simulating GitHub activity...")

	// Ana starts dashboard
	pushTestCommit(repo, "Ana Martinez", "ana@luna.dev",
		"feat: scaffold dashboard layout with balance widget (#5)")
	// Carlos completes DB schema
	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev",
		"feat: complete schema with transactions table. Closes #7")
	// Diego finally pushes
	pushTestCommit(repo, "Diego Lopez", "diego@luna.dev",
		"ci: add GitHub Actions workflow for build and test (#3)")

	fmt.Println("  Ana pushed: dashboard scaffolding (#5)")
	fmt.Println("  Carlos pushed: completed DB schema (closes #7)")
	fmt.Println("  Diego pushed: CI/CD workflow (#3) — finally!")
	fmt.Println("  Maria: STILL no activity (day 3)")

	if proj.Repo != "" {
		fmt.Println("\nSyncing GitHub...")
		syncRepo(proj.ID, proj.Repo)
	}

	updateTaskByTitle(proj.ID, "Dashboard UI", "in_progress")
	updateTaskByTitle(proj.ID, "Database Schema", "done")
	updateTaskByTitle(proj.ID, "CI/CD Pipeline", "in_progress")

	fmt.Println("\nRunning follow-up check...")
	runFollowUps(proj.ID, day3)

	pause()

	// ── DAY 4: Escalation ──────────────────────────────────
	day4 := baseDate.Add(96 * time.Hour)
	printDay(4, "Escalation & Adaptation")

	fmt.Println("Simulating GitHub activity...")

	// Carlos completes auth
	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev",
		"feat: register, refresh, logout endpoints. Closes #2")
	// Diego completes CI/CD
	pushTestCommit(repo, "Diego Lopez", "diego@luna.dev",
		"ci: add deploy stage and lint checks. Closes #3")

	fmt.Println("  Carlos pushed: completed auth API (closes #2)")
	fmt.Println("  Diego pushed: completed CI/CD (closes #3)")
	fmt.Println("  Maria: day 4 with no response")

	if proj.Repo != "" {
		fmt.Println("\nSyncing GitHub...")
		syncRepo(proj.ID, proj.Repo)
	}

	updateTaskByTitle(proj.ID, "Auth API Endpoints", "done")
	updateTaskByTitle(proj.ID, "CI/CD Pipeline", "done")

	fmt.Println("\nRunning follow-up check (Maria escalation expected)...")
	runFollowUps(proj.ID, day4)

	pause()

	// ── DAY 5: Resolution ──────────────────────────────────
	_ = baseDate.Add(120 * time.Hour)
	printDay(5, "Resolution & Sprint Review")

	fmt.Println("Maria finally responds!")
	pushTestCommit(repo, "Maria Santos", "maria@luna.dev",
		"design: add wireframes for login and dashboard flows (#4)")

	fmt.Println("  Maria pushed: wireframes for login and dashboard (#4)")
	color.Green("  Maria is back! Acknowledging and adjusting expectations.")

	if proj.Repo != "" {
		fmt.Println("\nSyncing GitHub...")
		syncRepo(proj.ID, proj.Repo)
	}

	updateTaskByTitle(proj.ID, "App Wireframes", "in_progress")

	// Ana finishes dashboard
	updateTaskByTitle(proj.ID, "Dashboard UI", "done")

	// Sprint board
	fmt.Println("\nSprint Board:")
	sprintBoardCmd.RunE(cmd, []string{fmt.Sprintf("%d", sprint.ID)})

	// AI sprint report
	if aiClient != nil {
		fmt.Println()
		color.Cyan("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		color.Cyan("  AI Sprint Retrospective")
		color.Cyan("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		fmt.Println()

		projectCtx, _ := db.ProjectSummary(proj.ID)
		msgs, _ := db.MessagesForProject(proj.ID)
		var msgHistory string
		for _, m := range msgs {
			msgHistory += fmt.Sprintf("[%s] %s -> %s (task #%d, attempt %d): %s\n",
				m.MsgType, m.SentAt.Format("Jan 2"), m.MemberName, m.TaskID, m.Attempt,
				truncateMsg(m.Content, 80))
		}

		retro, err := aiClient.SprintRetro(context.Background(), projectCtx, msgHistory)
		if err == nil {
			fmt.Println(retro)
		} else {
			color.Red("  Retro generation failed: %v", err)
		}
	}

	// Final dashboard
	fmt.Println()
	bold.Println("========================================")
	bold.Println("   SIMULATION COMPLETE")
	bold.Println("========================================")
	fmt.Println()
	fmt.Println("Key behaviors demonstrated:")
	fmt.Println("  1. AI adapts follow-up frequency to each person's pattern")
	fmt.Println("  2. Fast responders (Ana) get no unnecessary messages")
	fmt.Println("  3. Slow responders (Diego) get more patience before follow-up")
	fmt.Println("  4. Unresponsive members (Maria) get escalating messages")
	fmt.Println("  5. Max 3 follow-ups — insistent but never harassing")
	fmt.Println("  6. GitHub commits auto-update task statuses")
	fmt.Println("  7. AI generates contextual, human-sounding messages")
	fmt.Println("  8. Sprint board and retro adapt to async reality")
	fmt.Println()
	fmt.Printf("Test repo: https://github.com/%s\n", repo)
	fmt.Println("Run 'pmai dashboard' to see the final project state.")

	return nil
}

// --- Helpers ---

func printDay(n int, title string) {
	color.New(color.Bold, color.FgCyan).Printf("\n── Day %d: %s ", n, title)
	fmt.Println("──────────────────────────────────")
	fmt.Println()
}

func pause() {
	time.Sleep(1 * time.Second)
}

func truncateMsg(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func findTaskByTitle(projectID int64, title string) (*internalmodels.Task, error) {
	tasks, err := db.AllTasksForProject(projectID)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		if t.Title == title {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("task %q not found", title)
}

func updateTaskByTitle(projectID int64, title, status string) {
	t, err := findTaskByTitle(projectID, title)
	if err == nil {
		db.UpdateTaskStatus(t.ID, status)
	}
}

func cleanSimulation() {
	// Remove old simulation project
	if p, err := db.GetProjectByName("Luna"); err == nil {
		db.DeleteProject(p.ID)
	}
}

func setupTestRepo(repo string) error {
	home, _ := os.UserHomeDir()
	tmpDir := filepath.Join(home, ".pmai", "tmp-repo")
	os.RemoveAll(tmpDir)
	os.MkdirAll(tmpDir, 0755)

	// Create repo via gh
	exec.Command("gh", "repo", "delete", repo, "--yes").Run() // clean up if exists

	cmds := [][]string{
		{"git", "init", tmpDir},
		{"git", "-C", tmpDir, "commit", "--allow-empty",
			"--author=PMAI Bot <pmai@luna.dev>",
			"-m", "Initial commit: Luna Mobile Banking App"},
	}

	for _, c := range cmds {
		out, err := exec.Command(c[0], c[1:]...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %s", c, string(out))
		}
	}

	// Write a README
	readme := filepath.Join(tmpDir, "README.md")
	os.WriteFile(readme, []byte("# Luna - Mobile Banking App\n\nTest project for PMAI simulation.\n"), 0644)

	exec.Command("git", "-C", tmpDir, "add", "-A").Run()
	exec.Command("git", "-C", tmpDir, "commit",
		"--author=PMAI Bot <pmai@luna.dev>",
		"-m", "docs: add README").Run()

	// Create GitHub repo and push
	out, err := exec.Command("gh", "repo", "create", repo,
		"--private", "--source="+tmpDir, "--push",
		"--description", "Test project for PMAI simulation").CombinedOutput()
	if err != nil {
		return fmt.Errorf("gh repo create: %s", string(out))
	}

	return nil
}

func pushTestCommit(repo, authorName, authorEmail, message string) {
	home, _ := os.UserHomeDir()
	tmpDir := filepath.Join(home, ".pmai", "tmp-repo")

	if _, err := os.Stat(tmpDir); os.IsNotExist(err) {
		return
	}

	author := fmt.Sprintf("%s <%s>", authorName, authorEmail)

	// Create a dummy file change
	f, _ := os.CreateTemp(tmpDir, "change-*.txt")
	f.WriteString(fmt.Sprintf("Change by %s at %s\n", authorName, time.Now().Format(time.RFC3339)))
	f.Close()

	exec.Command("git", "-C", tmpDir, "add", "-A").Run()
	exec.Command("git", "-C", tmpDir, "commit",
		"--author="+author,
		"-m", message).Run()
	exec.Command("git", "-C", tmpDir, "push").Run()
}

