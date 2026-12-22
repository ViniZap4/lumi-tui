package i18n

// Themes (docs/SPEC-THEMES.md): the messages of §3.3 with their {fields},
// held to spec/vectors/themes/messages.json, and the theme rows, list and
// commands.

const (
	ThemeErrTooLarge       Key = "theme.err.too_large"
	ThemeErrNotText        Key = "theme.err.not_text"
	ThemeErrUnreadable     Key = "theme.err.unreadable"
	ThemeErrSyntax         Key = "theme.err.syntax"
	ThemeErrVersion        Key = "theme.err.version"
	ThemeErrMissingKey     Key = "theme.err.missing_key"
	ThemeErrDuplicateKey   Key = "theme.err.duplicate_key"
	ThemeErrBadColor       Key = "theme.err.bad_color"
	ThemeErrBadName        Key = "theme.err.bad_name"
	ThemeErrBadId          Key = "theme.err.bad_id"
	ThemeErrBadValue       Key = "theme.err.bad_value"
	ThemeErrExtendsUnknown Key = "theme.err.extends_unknown"
	ThemeErrTextUnreadable Key = "theme.err.text_unreadable"
	ThemeWarnContrast      Key = "theme.warn.contrast"
	ThemeWarnSurface       Key = "theme.warn.surface"
	ThemeWarnUnknownKey    Key = "theme.warn.unknown_key"
	ThemeWarnBadValue      Key = "theme.warn.bad_value"
	ThemeWarnBadColor      Key = "theme.warn.bad_color"
	ThemeWarnLegacyFormat  Key = "theme.warn.legacy_format"
	ThemeNoteShadowed      Key = "theme.note.shadowed"
	ThemeNoteReplaces      Key = "theme.note.replaces"
	ThemeNoteMissing       Key = "theme.note.missing"
	ThemeFamilyYours       Key = "theme.family_yours"
	ThemeDark              Key = "theme.dark"
	ThemeLight             Key = "theme.light"
	ThemeRowPlace          Key = "theme.row_place"
	ThemeRowFind           Key = "theme.row_find"
	ThemeRowUsing          Key = "theme.row_using"
	ThemeFileProblem       Key = "theme.file_problem"
	ThemeFileKept          Key = "theme.file_kept"
	ThemeOldDrawn          Key = "theme.old_drawn"
	ThemeOK                Key = "theme.ok"
	ThemeNotFound          Key = "theme.not_found"
	ThemeNotUsed           Key = "theme.not_used"
	ThemeNotStorable       Key = "theme.not_storable"
	SetThemeCredits        Key = "set.theme_credits"
	SetThemeCreditsDesc    Key = "set.theme_credits_desc"
	CliUsageTheme          Key = "cli.usage.theme"
)

func init() {
	def(map[Key][2]string{
		ThemeErrTooLarge:       {"O arquivo passa de 8 KB.", "The file is larger than 8 KB."},
		ThemeErrNotText:        {"O arquivo não é texto UTF-8.", "The file is not UTF-8 text."},
		ThemeErrUnreadable:     {"Não foi possível ler o arquivo.", "The file could not be read."},
		ThemeErrSyntax:         {"Linha {line}: o lumi não conseguiu ler esta linha.", "Line {line}: lumi could not read this line."},
		ThemeErrVersion:        {"Este tema precisa de um lumi mais novo (formato {value}).", "This theme needs a newer lumi (format {value})."},
		ThemeErrMissingKey:     {`Falta "{key}".`, `"{key}" is missing.`},
		ThemeErrDuplicateKey:   {`Linha {line}: "{key}" aparece duas vezes.`, `Line {line}: "{key}" appears twice.`},
		ThemeErrBadColor:       {`Linha {line}: "{value}" não é uma cor para {key}. Use #rrggbb.`, `Line {line}: "{value}" is not a colour for {key}. Use #rrggbb.`},
		ThemeErrBadName:        {"Linha {line}: o nome precisa ter de 1 a 40 caracteres, sem caracteres de controle.", "Line {line}: the name must have 1 to 40 characters, with no control characters."},
		ThemeErrBadId:          {`Linha {line}: o id só aceita a a z, 0 a 9 e "-", até 40 caracteres.`, `Line {line}: the id takes only a to z, 0 to 9 and "-", up to 40 characters.`},
		ThemeErrBadValue:       {`Linha {line}: "{value}" não serve para {key}.`, `Line {line}: "{value}" does not work for {key}.`},
		ThemeErrExtendsUnknown: {`Linha {line}: este lumi não tem o tema "{value}".`, `Line {line}: this lumi has no built-in theme "{value}".`},
		ThemeErrTextUnreadable: {"Não dá para ler o texto sobre este fundo ({ratio}:1).", "The text cannot be read on this background ({ratio}:1)."},
		ThemeWarnContrast:      {"{key} tinha pouco contraste ({ratio}:1). O lumi usa {to} no lugar de {value}.", "{key} was too faint ({ratio}:1). lumi draws {to} instead of {value}."},
		ThemeWarnSurface:       {"{key} deixava as cores sobre ele difíceis de ler. O lumi usa {to} no lugar de {value}.", "{key} made the colours on it hard to read. lumi draws {to} instead of {value}."},
		ThemeWarnUnknownKey:    {`Linha {line}: o lumi não conhece "{key}" e pulou.`, `Line {line}: lumi does not know "{key}" and skipped it.`},
		ThemeWarnBadValue:      {`Linha {line}: "{value}" não serve para {key}. O lumi pulou.`, `Line {line}: "{value}" does not work for {key}. lumi skipped it.`},
		ThemeWarnBadColor:      {`Linha {line}: "{value}" não serve para {key}. O lumi pulou.`, `Line {line}: "{value}" does not work for {key}. lumi skipped it.`},
		ThemeWarnLegacyFormat:  {"Este arquivo usa o formato antigo do terminal. Ele continua funcionando.", "This file uses the older terminal format. It still works."},
		ThemeNoteShadowed:      {"{file} tem o mesmo id e é usado no lugar deste.", "{file} has the same id and is used instead."},
		ThemeNoteReplaces:      {"Substitui o {name} do lumi.", "Replaces lumi's {name}."},
		ThemeNoteMissing:       {"{id} não está neste aparelho.", "{id} is not on this device."},
		ThemeFamilyYours:       {"Seus temas", "Your themes"},
		ThemeDark:              {"escuro", "dark"},
		ThemeLight:             {"claro", "light"},
		ThemeRowPlace:          {"%s · %d de %d", "%s · %d of %d"},
		ThemeRowFind:           {"`Espaço Espaço` `:tema` lista e filtra todos.", "`Space Space` `:theme` lists and filters them all."},
		ThemeRowUsing:          {"Em uso: %s.", "In use: %s."},
		ThemeFileProblem:       {"%s: %s", "%s: %s"},
		ThemeFileKept:          {"A última versão boa continua em uso.", "The last good version stays in use."},
		ThemeOldDrawn:          {"Neste terminal, as cores escritas num arquivo antigo aparecem como estão; os outros apps do lumi usam as corrigidas.", "This terminal draws the colours of an older file as written; the other lumi apps use the corrected ones."},
		ThemeOK:                {"%s: ok, tema “%s” (%s)", "%s: ok, theme “%s” (%s)"},
		ThemeNotFound:          {"Nenhum tema tem o id “%s”. Veja: lumi theme list", "No theme has the id “%s”. See: lumi theme list"},
		ThemeNotUsed:           {"não usado", "not used"},
		ThemeNotStorable:       {"o id deste tema tem caracteres que as configurações não aceitam", "this theme's id has characters the settings do not accept"},
		SetThemeCredits:        {"Créditos dos temas", "Theme credits"},
		SetThemeCreditsDesc:    {"Quem fez cada paleta e cada bandeira, com as licenças.", "Who made each palette and each flag, with the licences."},
		CliUsageTheme: {`lumi theme — temas do catálogo e temas em arquivo

Uso:
  lumi theme list              lista os temas e o estado dos arquivos
  lumi theme check <arquivo>   confere um arquivo de tema (sai com 1 se houver erro)
  lumi theme export <id>       escreve o tema na saída, no formato lumi-theme/1
  lumi theme credits           mostra os autores e as licenças das paletas

Seus temas ficam em ~/.config/lumi/themes/*.yaml. O menor tema:

  lumi-theme: 1
  name: Pitanga
  colors:
    background: "#1b1416"
    text: "#f0e4e1"
    primary: "#ff7a6b"

Salvar o arquivo muda a tela em um segundo. Escolha em Ajustes → Aparência.
`, `lumi theme — themes of the catalogue and themes by file

Usage:
  lumi theme list              lists the themes and the state of your files
  lumi theme check <file>      checks a theme file (exits with 1 on an error)
  lumi theme export <id>       prints the theme in the lumi-theme/1 format
  lumi theme credits           shows the authors and licences of the palettes

Your themes live in ~/.config/lumi/themes/*.yaml. The smallest theme:

  lumi-theme: 1
  name: Pitanga
  colors:
    background: "#1b1416"
    text: "#f0e4e1"
    primary: "#ff7a6b"

Saving the file changes the screen within a second. Choose it in Settings → Appearance.
`},
	})
}
