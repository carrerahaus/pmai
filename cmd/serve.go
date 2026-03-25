package cmd

import (
	"fmt"
	"net/http"

	"github.com/carrerahaus/pmai/internal/web"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the web dashboard",
	RunE: func(cmd *cobra.Command, args []string) error {
		port, _ := cmd.Flags().GetInt("port")
		host, _ := cmd.Flags().GetString("host")

		if cfg.ActiveProject == "" {
			return fmt.Errorf("no active project. Run: pmai project switch <name>")
		}

		handler := web.NewHandler(db, cfg)

		addr := fmt.Sprintf("%s:%d", host, port)
		color.Cyan("PMAI Web Dashboard")
		color.Cyan("Project: %s", cfg.ActiveProject)
		fmt.Printf("Listening on http://%s\n", addr)
		fmt.Println("Press Ctrl+C to stop")

		return http.ListenAndServe(addr, handler.Routes())
	},
}

func init() {
	serveCmd.Flags().IntP("port", "p", 8080, "Port to listen on")
	serveCmd.Flags().String("host", "0.0.0.0", "Host to bind to")
	rootCmd.AddCommand(serveCmd)
}
