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
	"github.com/carrerahaus/pmai/internal/models"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var simulateCmd = &cobra.Command{
	Use:   "simulate",
	Short: "Run a full simulation with skills, schedules, dependencies, and async coordination",
	RunE:  runSimulation,
}

func init() {
	rootCmd.AddCommand(simulateCmd)
}

func runSimulation(cmd *cobra.Command, args []string) error {
	bold := color.New(color.Bold)

	bold.Println("\n========================================")
	bold.Println("   PMAI SIMULATION v2")
	bold.Println("   Luna - Mobile Banking App")
	bold.Println("========================================\n")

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

	proj, _ := db.CreateProject("Luna", "Mobile banking app with biometric auth, transfers, and account management")
	cfg.SetActiveProject("Luna")
	color.Green("  Project: Luna (id: %d)", proj.ID)

	// Test repo
	repo := "carrerahaus/luna-test-project"
	if err := setupTestRepo(repo); err != nil {
		color.Yellow("  Repo setup skipped: %v", err)
	} else {
		db.LinkRepo(proj.ID, repo)
		color.Green("  Linked repo: %s", repo)
	}

	// Milestones
	fmt.Println("\nSetting milestones...")
	db.CreateMilestone(proj.ID, "Alpha Release", "Core features working", time.Now().AddDate(0, 0, 14).Format("2006-01-02"))
	db.CreateMilestone(proj.ID, "Beta Release", "Full feature set, testing", time.Now().AddDate(0, 1, 0).Format("2006-01-02"))
	color.Green("  Alpha: %s | Beta: %s", time.Now().AddDate(0, 0, 14).Format("Jan 2"), time.Now().AddDate(0, 1, 0).Format("Jan 2"))

	// Team with SKILL LEVELS and SCHEDULES
	fmt.Println("\nAdding team with skill levels and schedules...")
	type memberDef struct {
		name, email, github, role, skill, pattern, tz, start, end, days string
		hours                                                           int
	}
	team := []memberDef{
		{"Ana Martinez", "ana@luna.dev", "anamartinez", "Frontend Lead", "senior", "fast",
			"America/Mexico_City", "09:00", "18:00", "mon,tue,wed,thu,fri", 40},
		{"Carlos Ruiz", "carlos@luna.dev", "carlosruiz", "Backend Engineer", "senior", "normal",
			"America/Mexico_City", "10:00", "19:00", "mon,tue,wed,thu,fri", 40},
		{"Diego Lopez", "diego@luna.dev", "diegolopez", "DevOps Engineer", "mid", "slow",
			"Europe/Madrid", "08:00", "16:00", "mon,tue,wed,thu,fri", 40},
		{"Maria Santos", "maria@luna.dev", "mariasantos", "UX Designer", "junior", "unresponsive",
			"America/Sao_Paulo", "09:00", "17:00", "mon,tue,wed,thu", 32},
	}
	for _, m := range team {
		tm, _ := db.AddTeamMember(proj.ID, m.name, m.email, m.github, m.role, m.skill, m.pattern)
		db.SetSchedule(tm.ID, m.tz, m.start, m.end, m.days, m.hours)
		fmt.Printf("  + %s (%s, %s) %s %s-%s %dh/wk\n",
			tm.Name, tm.Role, tm.SkillLevel, m.tz, m.start, m.end, m.hours)
	}

	// Sprint
	fmt.Println("\nCreating sprint...")
	baseDate := time.Now().AddDate(0, 0, -5)
	sprint, _ := db.CreateSprint(proj.ID, "Sprint 1 - Core Features",
		"Login, auth API, CI/CD, wireframes",
		baseDate.Format("2006-01-02"),
		baseDate.AddDate(0, 0, 14).Format("2006-01-02"))
	db.UpdateSprintStatus(sprint.ID, "active")

	// Tasks with COMPLEXITY and STORY POINTS
	fmt.Println("\nCreating tasks with complexity and estimates...")
	type taskDef struct {
		title, desc, priority, complexity, assignee string
		estimate                                    int
	}
	tasks := []taskDef{
		{"Login Screen UI", "Login form with biometric option", "high", "moderate", "Ana Martinez", 5},
		{"Auth API Endpoints", "JWT auth with login/register/refresh/logout", "critical", "complex", "Carlos Ruiz", 8},
		{"CI/CD Pipeline", "GitHub Actions build/test/deploy", "high", "moderate", "Diego Lopez", 5},
		{"App Wireframes", "Wireframes for all main flows", "high", "simple", "Maria Santos", 3},
		{"Dashboard UI", "Main dashboard with balance + transactions", "medium", "complex", "Ana Martinez", 8},
		{"Transfer API", "Internal/external transfer endpoints", "medium", "complex", "Carlos Ruiz", 8},
		{"Database Schema", "PostgreSQL schema for users/accounts/transactions", "critical", "expert", "Carlos Ruiz", 13},
		{"Security Audit Prep", "Document security measures for pen test", "low", "simple", "Diego Lopez", 2},
	}

	sprintID := sprint.ID
	for _, t := range tasks {
		task, _ := db.CreateTask(proj.ID, t.title, t.desc, t.priority, t.complexity, t.estimate, "", t.assignee, &sprintID)
		db.UpdateTaskStatus(task.ID, "todo")
		db.UpdateTask(task.ID, map[string]any{"assigned_at": baseDate})
		fmt.Printf("  #%d %-25s [%s, %s, %dpts] -> %s\n",
			task.ID, t.title, t.priority, t.complexity, t.estimate, t.assignee)
	}

	// DEPENDENCIES
	fmt.Println("\nSetting dependencies...")
	t5, _ := findTaskByTitle(proj.ID, "Dashboard UI")
	t4, _ := findTaskByTitle(proj.ID, "App Wireframes")
	t6, _ := findTaskByTitle(proj.ID, "Transfer API")
	t7, _ := findTaskByTitle(proj.ID, "Database Schema")
	if t5 != nil && t4 != nil {
		db.AddDependency(t5.ID, t4.ID, "blocks")
		fmt.Printf("  #%d Dashboard UI blocked by #%d App Wireframes\n", t5.ID, t4.ID)
	}
	if t6 != nil && t7 != nil {
		db.AddDependency(t6.ID, t7.ID, "blocks")
		fmt.Printf("  #%d Transfer API blocked by #%d Database Schema\n", t6.ID, t7.ID)
	}

	// Risks
	db.AddRisk(proj.ID, "Junior designer on critical wireframes", "high", "high", "Pair with Ana on design reviews", "Kevin")
	db.AddRisk(proj.ID, "Cross-timezone coordination delays", "medium", "medium", "Overlap windows for standups", "Kevin")

	// AI assignment messages
	if aiClient != nil {
		fmt.Println("\nAI generating assignment messages...")
		for _, t := range tasks {
			msg, err := aiClient.AssignmentMessage(context.Background(), t.assignee, "", t.title, t.desc, t.priority)
			if err == nil {
				member, _ := db.GetTeamMemberByName(proj.ID, t.assignee)
				task, _ := findTaskByTitle(proj.ID, t.title)
				if member != nil && task != nil {
					db.SaveMessageAt(proj.ID, task.ID, member.ID, member.Name, msg, "assignment", 0, baseDate)
					color.HiBlack("  -> %s: %s", t.assignee, truncateMsg(msg, 80))
				}
			}
		}
	}

	pause()

	// ── DAY 1 ──────────────────────────────────────────────
	day1 := baseDate.Add(24 * time.Hour)
	printDay(1, "First Activity — Skill Levels in Action")

	pushTestCommit(repo, "Ana Martinez", "ana@luna.dev", "feat: implement login form with email/password (#1)")
	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev", "feat: PostgreSQL schema for users and accounts (#7)")

	fmt.Println("  Ana (senior, fast): login form pushed")
	fmt.Println("  Carlos (senior, normal): DB schema started")
	fmt.Println("  Diego (mid, slow): nothing yet — expected for slow+mid")
	fmt.Println("  Maria (junior, unresponsive): nothing yet")

	if proj.Repo != "" {
		syncRepo(proj.ID, proj.Repo)
	}
	updateTaskByTitle(proj.ID, "Login Screen UI", "in_progress")
	updateTaskByTitle(proj.ID, "Database Schema", "in_progress")

	fmt.Println("\nFollow-up check (schedule-aware)...")
	runFollowUps(proj.ID, day1)

	pause()

	// ── DAY 2 ──────────────────────────────────────────────
	day2 := baseDate.Add(48 * time.Hour)
	printDay(2, "Dependencies & Blockers")

	pushTestCommit(repo, "Ana Martinez", "ana@luna.dev", "feat: biometric toggle, complete login. Closes #1")
	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev", "feat: JWT middleware + login endpoint (#2)")

	fmt.Println("  Ana completed login (#1)!")
	fmt.Println("  Carlos: auth API in progress")
	color.Yellow("  Dashboard UI (#5) still BLOCKED by wireframes (#4)")

	if proj.Repo != "" {
		syncRepo(proj.ID, proj.Repo)
	}
	updateTaskByTitle(proj.ID, "Login Screen UI", "done")
	updateTaskByTitle(proj.ID, "Auth API Endpoints", "in_progress")

	fmt.Println("\nFollow-up check...")
	runFollowUps(proj.ID, day2)

	pause()

	// ── DAY 3 ──────────────────────────────────────────────
	day3 := baseDate.Add(72 * time.Hour)
	printDay(3, "Diego Wakes Up, Maria MIA, Decision Needed")

	pushTestCommit(repo, "Ana Martinez", "ana@luna.dev", "feat: scaffold dashboard layout (#5)")
	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev", "feat: complete schema with transactions. Closes #7")
	pushTestCommit(repo, "Diego Lopez", "diego@luna.dev", "ci: GitHub Actions workflow (#3)")

	fmt.Println("  Ana: dashboard scaffolding (still blocked by wireframes)")
	fmt.Println("  Carlos: DB schema complete!")
	fmt.Println("  Diego: finally pushed CI/CD")
	fmt.Println("  Maria: day 3 no activity")

	// Record a decision
	db.AddDecision(proj.ID, "Ana starts dashboard without full wireframes",
		"Maria unresponsive, can't wait any longer", "Ana uses basic layout, wireframes applied later", "Kevin")
	color.Yellow("  Decision recorded: Ana proceeds without wireframes")

	if proj.Repo != "" {
		syncRepo(proj.ID, proj.Repo)
	}
	updateTaskByTitle(proj.ID, "Database Schema", "done")
	updateTaskByTitle(proj.ID, "CI/CD Pipeline", "in_progress")

	fmt.Println("\nFollow-up (Maria escalation expected)...")
	runFollowUps(proj.ID, day3)

	pause()

	// ── DAY 4 ──────────────────────────────────────────────
	day4 := baseDate.Add(96 * time.Hour)
	printDay(4, "Velocity Check & Adaptation")

	pushTestCommit(repo, "Carlos Ruiz", "carlos@luna.dev", "feat: register, refresh, logout. Closes #2")
	pushTestCommit(repo, "Diego Lopez", "diego@luna.dev", "ci: deploy stage + lint. Closes #3")

	fmt.Println("  Carlos: auth API complete!")
	fmt.Println("  Diego: CI/CD complete!")
	fmt.Println("  Transfer API (#6) now UNBLOCKED (DB schema done)")

	if proj.Repo != "" {
		syncRepo(proj.ID, proj.Repo)
	}
	updateTaskByTitle(proj.ID, "Auth API Endpoints", "done")
	updateTaskByTitle(proj.ID, "CI/CD Pipeline", "done")

	fmt.Println("\nFollow-up + check-in scheduling...")
	runFollowUps(proj.ID, day4)

	pause()

	// ── DAY 5 ──────────────────────────────────────────────
	printDay(5, "Resolution & Sprint Review")

	pushTestCommit(repo, "Maria Santos", "maria@luna.dev", "design: wireframes for login and dashboard (#4)")
	fmt.Println("  Maria finally pushed wireframes!")
	color.Green("  Dashboard UI (#5) blocker resolved")

	if proj.Repo != "" {
		syncRepo(proj.ID, proj.Repo)
	}
	updateTaskByTitle(proj.ID, "App Wireframes", "in_progress")
	updateTaskByTitle(proj.ID, "Dashboard UI", "done")

	// Sprint board
	fmt.Println("\nSprint Board:")
	sprintBoardCmd.RunE(cmd, []string{fmt.Sprintf("%d", sprint.ID)})

	// Dashboard
	fmt.Println()
	dashboardCmd.RunE(cmd, nil)

	// AI retro
	if aiClient != nil {
		fmt.Println()
		color.Cyan("━━━━ AI Sprint Retrospective ━━━━")
		fmt.Println()
		projectCtx, _ := db.ProjectSummary(proj.ID)
		msgs, _ := db.MessagesForProject(proj.ID)
		var msgHist string
		for _, m := range msgs {
			msgHist += fmt.Sprintf("[%s] %s->%s (#%d, attempt %d): %s\n",
				m.MsgType, m.SentAt.Format("Jan 2"), m.MemberName, m.TaskID, m.Attempt, truncateMsg(m.Content, 60))
		}
		retro, err := aiClient.SprintRetro(context.Background(), projectCtx, msgHist)
		if err == nil {
			fmt.Println(retro)
		}
	}

	// Summary
	fmt.Println()
	bold.Println("========================================")
	bold.Println("   SIMULATION v2 COMPLETE")
	bold.Println("========================================")
	fmt.Println()
	fmt.Println("New behaviors demonstrated:")
	fmt.Println("  1. Skill levels: junior/mid/senior/lead affect follow-up timing")
	fmt.Println("  2. Schedules: timezone + work hours + part-time (Maria 32h, Thu off)")
	fmt.Println("  3. Story points: 52 total pts, velocity tracked per sprint")
	fmt.Println("  4. Dependencies: Dashboard blocked by wireframes, Transfer by schema")
	fmt.Println("  5. Task complexity: simple/moderate/complex/expert matched to skill")
	fmt.Println("  6. Decision log: recorded when bypassing blockers")
	fmt.Println("  7. Risk register: junior designer risk, timezone risk")
	fmt.Println("  8. Workload balancing: Carlos has 29pts, Maria only 3pts")
	fmt.Println("  9. AI check-in scheduling: suggests meetings when async fails")
	fmt.Println("  10. Milestones: Alpha in 14 days, Beta in 30 days")
	fmt.Println()
	fmt.Println("Interactive features (try manually):")
	fmt.Println("  pmai chat           — multi-turn AI PM conversation")
	fmt.Println("  pmai ai assign <id> — AI-recommended assignee")
	fmt.Println("  pmai ai estimate <id> — AI story point estimation")
	fmt.Println("  pmai ai plan-sprint — AI sprint planning")
	fmt.Println("  pmai daemon -i 4h   — auto-coordination on SSH PC")
	fmt.Println()
	fmt.Printf("Repos: https://github.com/carrerahaus/pmai | https://github.com/%s\n", repo)

	return nil
}

// ── Helpers ──────────────────────────────────────────────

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

func findTaskByTitle(projectID int64, title string) (*models.Task, error) {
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
	if t, err := findTaskByTitle(projectID, title); err == nil {
		db.UpdateTaskStatus(t.ID, status)
	}
}

func cleanSimulation() {
	if p, err := db.GetProjectByName("Luna"); err == nil {
		db.DeleteProject(p.ID)
	}
}

func setupTestRepo(repo string) error {
	home, _ := os.UserHomeDir()
	tmpDir := filepath.Join(home, ".pmai", "tmp-repo")
	os.RemoveAll(tmpDir)
	os.MkdirAll(tmpDir, 0755)

	exec.Command("gh", "repo", "delete", repo, "--yes").Run()

	cmds := [][]string{
		{"git", "init", tmpDir},
		{"git", "-C", tmpDir, "commit", "--allow-empty", "--author=PMAI Bot <pmai@luna.dev>", "-m", "Initial commit: Luna Mobile Banking App"},
	}
	for _, c := range cmds {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %s", c, string(out))
		}
	}

	os.WriteFile(filepath.Join(tmpDir, "README.md"), []byte("# Luna - Mobile Banking App\n\nTest project for PMAI simulation.\n"), 0644)
	exec.Command("git", "-C", tmpDir, "add", "-A").Run()
	exec.Command("git", "-C", tmpDir, "commit", "--author=PMAI Bot <pmai@luna.dev>", "-m", "docs: add README").Run()

	out, err := exec.Command("gh", "repo", "create", repo, "--private", "--source="+tmpDir, "--push", "--description", "PMAI simulation test project").CombinedOutput()
	if err != nil {
		return fmt.Errorf("gh: %s", string(out))
	}
	return nil
}

func pushTestCommit(repo, authorName, authorEmail, message string) {
	home, _ := os.UserHomeDir()
	tmpDir := filepath.Join(home, ".pmai", "tmp-repo")
	if _, err := os.Stat(tmpDir); os.IsNotExist(err) {
		return
	}

	f, _ := os.CreateTemp(tmpDir, "change-*.txt")
	f.WriteString(fmt.Sprintf("Change by %s at %s\n", authorName, time.Now().Format(time.RFC3339)))
	f.Close()

	exec.Command("git", "-C", tmpDir, "add", "-A").Run()
	exec.Command("git", "-C", tmpDir, "commit", fmt.Sprintf("--author=%s <%s>", authorName, authorEmail), "-m", message).Run()
	exec.Command("git", "-C", tmpDir, "push").Run()
}
