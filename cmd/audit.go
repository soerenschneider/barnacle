package cmd

import (
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	"github.com/soerenschneider/barnacle/internal/auditbrowser"
	"github.com/soerenschneider/barnacle/internal/config"
)

var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Interactively browse the audit log to see what happened when",
	RunE:  Audit,
}

var auditDir string

func Audit(_ *cobra.Command, _ []string) error {
	var opts auditbrowser.Options

	dir := auditDir
	c, err := config.LoadConfig(configPath)
	if err != nil {
		if dir == "" {
			dir = config.DefaultAuditDir
			log.Warn().Err(err).Str("audit-dir", dir).Msg("Could not load config, falling back to default audit dir")
		}
	} else {
		opts.Dirs = map[string]string{
			"loot":   c.LootDir,
			"movies": c.MoviesBaseDir,
			"shows":  c.TVShowsBaseDir,
			"music":  c.MusicBaseDir,
			"ebooks": c.EbooksBaseDir,
			"trash":  c.TrashDir,
		}
		if dir == "" {
			dir = c.AuditDir
		}
	}

	return auditbrowser.Run(dir, opts)
}

func init() {
	auditCmd.Flags().StringVarP(&auditDir, "dir", "d", "", "Audit directory to browse (defaults to audit_dir from config)")
	rootCmd.AddCommand(auditCmd)
}
