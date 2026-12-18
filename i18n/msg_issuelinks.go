package i18n

// External links on issues (docs/SPEC-PROJECTS.md §3.4, registry 1.12.0,
// LUMI-345): the CLI verbs `lumi issue link add|remove` and the links
// section of the issue panel. URLs, op names and reasons are never
// translated.

const (
	CliIssueLinkUsage   Key = "cli.issuelink.usage"
	CliIssueLinkAdded   Key = "cli.issuelink.added"
	CliIssueLinkSame    Key = "cli.issuelink.unchanged"
	CliIssueLinkRetitle Key = "cli.issuelink.retitled"
	CliIssueLinkRemoved Key = "cli.issuelink.removed"
	CliIssueLinkNone    Key = "cli.issuelink.none"
	CliIssueLinkNoKey   Key = "cli.issuelink.no_key"

	LinkErrScheme      Key = "issuelink.err.url_scheme"
	LinkErrCredentials Key = "issuelink.err.url_credentials"
	LinkErrMalformed   Key = "issuelink.err.url_malformed"
	LinkErrTooLong     Key = "issuelink.err.url_too_long"
	LinkErrTitle       Key = "issuelink.err.title_invalid"
	LinkErrTooMany     Key = "issuelink.err.too_many"
	LinkErrTooLarge    Key = "issuelink.err.too_large"
	LinkErrNotIssue    Key = "issuelink.err.not_issue"
	LinkErrUnreadable  Key = "issuelink.err.links_unreadable"

	LinkSection      Key = "issuelink.section"
	LinkAddRow       Key = "issuelink.add_row"
	LinkPromptAdd    Key = "issuelink.prompt_add"
	LinkPromptTitle  Key = "issuelink.prompt_title"
	LinkAdded        Key = "issuelink.added"
	LinkRetitled     Key = "issuelink.retitled"
	LinkRemovedToast Key = "issuelink.removed"
	LinkCopied       Key = "issuelink.copied"
	LinkInert        Key = "issuelink.inert"
	LinkNoIssue      Key = "issuelink.no_issue"
	PalIssueLinkAdd  Key = "palette.issue_link_add"
)

func init() {
	def(map[Key][2]string{
		CliIssueLinkUsage: {"uso: lumi issue link add <livro>/<chave> <url> [--title T] [--json]\n     lumi issue link remove <livro>/<chave> <url> [--json]",
			"usage: lumi issue link add <book>/<key> <url> [--title T] [--json]\n       lumi issue link remove <book>/<key> <url> [--json]"},
		CliIssueLinkAdded:   {"%s: link adicionado: %s\n", "%s: link added: %s\n"},
		CliIssueLinkSame:    {"%s: o link já estava lá: %s\n", "%s: the link was already there: %s\n"},
		CliIssueLinkRetitle: {"%s: título do link atualizado: %s\n", "%s: link title updated: %s\n"},
		CliIssueLinkRemoved: {"%s: link removido (%d restantes)\n", "%s: link removed (%d left)\n"},
		CliIssueLinkNone:    {"%s: nenhum link com essa URL\n", "%s: no link with that URL\n"},
		CliIssueLinkNoKey:   {"nenhuma issue %s em %s", "no issue %s in %s"},

		LinkErrScheme:      {"Só links https", "Only https links"},
		LinkErrCredentials: {"Links com senha ou token não são salvos", "Links with a password or token are not saved"},
		LinkErrMalformed:   {"Link inválido", "Invalid link"},
		LinkErrTooLong:     {"Link longo demais (até 1024 caracteres)", "Link too long (up to 1024 characters)"},
		LinkErrTitle:       {"Título inválido (1 a 120 caracteres, sem controle)", "Invalid title (1 to 120 characters, no control characters)"},
		LinkErrTooMany:     {"Uma issue guarda até 32 links", "An issue holds up to 32 links"},
		LinkErrTooLarge:    {"Os links desta issue passariam de 4 KB", "This issue's links would exceed 4 KB"},
		LinkErrNotIssue:    {"Só issues têm links externos", "Only issues hold external links"},
		LinkErrUnreadable:  {"O campo links desta nota não é uma lista; corrija-o no arquivo", "This note's links field is not a list; fix it in the file"},

		LinkSection:      {"Links", "Links"},
		LinkAddRow:       {"+ link", "+ link"},
		LinkPromptAdd:    {"Link (https) e título opcional: ", "Link (https) and optional title: "},
		LinkPromptTitle:  {"Título do link (vazio limpa): ", "Link title (empty clears): "},
		LinkAdded:        {"Link adicionado", "Link added"},
		LinkRetitled:     {"Título do link atualizado", "Link title updated"},
		LinkRemovedToast: {"Link removido", "Link removed"},
		LinkCopied:       {"URL copiada: %s", "URL copied: %s"},
		LinkInert:        {"Link inválido no arquivo: não abre", "Invalid link in the file: it does not open"},
		LinkNoIssue:      {"Abra uma issue no painel para vincular um link", "Open an issue in the panel to attach a link"},
		PalIssueLinkAdd:  {"Issue: vincular link externo", "Issue: attach external link"},
	})
}

// LinkReasonKeys maps a refusal reason of issue.link.* (details.reason)
// to its message.
var LinkReasonKeys = map[string]Key{
	"url_scheme":       LinkErrScheme,
	"url_credentials":  LinkErrCredentials,
	"url_malformed":    LinkErrMalformed,
	"url_too_long":     LinkErrTooLong,
	"title_invalid":    LinkErrTitle,
	"too_many":         LinkErrTooMany,
	"too_large":        LinkErrTooLarge,
	"not_issue":        LinkErrNotIssue,
	"links_unreadable": LinkErrUnreadable,
}
