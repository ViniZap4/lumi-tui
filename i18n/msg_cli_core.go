package i18n

// CLI copy shared by every subcommand.

const (
	CliErrLine Key = "cli.err_line"
)

func init() {
	def(map[Key][2]string{
		CliErrLine: {"erro (%s): %s", "error (%s): %s"},
	})
}
