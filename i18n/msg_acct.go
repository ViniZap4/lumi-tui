package i18n

// Accounts and servers screen and the sign-in card (ui/accounts.go).

const (
	AcctLinkedApp           Key = "acct.linked_app"
	AcctAwaitingApp         Key = "acct.awaiting_app"
	AcctServerUnreachable   Key = "acct.server_unreachable"
	AcctNotLumiHTTP         Key = "acct.not_lumi_http"
	AcctNotLumiInvalid      Key = "acct.not_lumi_invalid"
	AcctEnterServer         Key = "acct.enter_server"
	AcctInvalidAddress      Key = "acct.invalid_address"
	AcctHTTPOnlyLocal       Key = "acct.http_only_local"
	AcctFileFault           Key = "acct.file_fault"
	AcctInvalidWeb          Key = "acct.invalid_web"
	AcctWebSaved            Key = "acct.web_saved"
	AcctCancelled           Key = "acct.cancelled"
	AcctEnterUser           Key = "acct.enter_user"
	AcctEnterPassword       Key = "acct.enter_password"
	AcctSignedInAs          Key = "acct.signed_in_as"
	AcctLinkDenied          Key = "acct.link_denied"
	AcctLinkNoSession       Key = "acct.link_no_session"
	AcctLinkNoPeer          Key = "acct.link_no_peer"
	AcctLinkExpired         Key = "acct.link_expired"
	AcctBadCredentials      Key = "acct.bad_credentials"
	AcctDisabled            Key = "acct.disabled"
	AcctRateLimitedIn       Key = "acct.rate_limited_in"
	AcctRateLimited         Key = "acct.rate_limited"
	AcctSignedOutTerminal   Key = "acct.signed_out_terminal"
	AcctSignedOutMac        Key = "acct.signed_out_mac"
	AcctUnsentStays         Key = "acct.unsent_stays"
	AcctNotChecked          Key = "acct.not_checked"
	AcctServerRemoved       Key = "acct.server_removed"
	AcctAccountRemoved      Key = "acct.account_removed"
	AcctAppNotOpen          Key = "acct.app_not_open"
	AcctApproveInApp        Key = "acct.approve_in_app"
	AcctLinkCancelled       Key = "acct.link_cancelled"
	AcctAppTimeout          Key = "acct.app_timeout"
	AcctSignedInViaApp      Key = "acct.signed_in_via_app"
	AcctNeedsSignIn         Key = "acct.needs_sign_in"
	AcctSessionExpired      Key = "acct.session_expired"
	AcctLinkUntil           Key = "acct.link_until"
	AcctConnectedLink       Key = "acct.connected_link"
	AcctConnectedUntil      Key = "acct.connected_until"
	AcctConnected           Key = "acct.connected"
	AcctChecking            Key = "acct.checking"
	AcctOnlineMs            Key = "acct.online_ms"
	AcctOffline             Key = "acct.offline"
	AcctTitle               Key = "acct.title"
	AcctNoServers           Key = "acct.no_servers"
	AcctAddServerHint       Key = "acct.add_server_hint"
	AcctHeadServers         Key = "acct.head_servers"
	AcctHeadPath            Key = "acct.head_path"
	AcctNoFolderHere        Key = "acct.no_folder_here"
	AcctNoFolderKeys        Key = "acct.no_folder_keys"
	AcctMoreRows            Key = "acct.more_rows"
	AcctWebPrompt           Key = "acct.web_prompt"
	AcctBtnSave             Key = "acct.btn.save"
	AcctBtnCancel           Key = "acct.btn.cancel"
	AcctEmptyAuto           Key = "acct.empty_auto"
	AcctConfirmSignOut      Key = "acct.confirm.sign_out"
	AcctConfirmSignOutMac   Key = "acct.confirm.sign_out_mac"
	AcctConfirmRemove       Key = "acct.confirm.remove"
	AcctConfirmRemoveServer Key = "acct.confirm.remove_server"
	AcctBtnYes              Key = "acct.btn.yes"
	AcctBtnNo               Key = "acct.btn.no"
	AcctBtnNewAccount       Key = "acct.btn.new_account"
	AcctBtnCheck            Key = "acct.btn.check"
	AcctBtnWeb              Key = "acct.btn.web"
	AcctBtnRemoveServer     Key = "acct.btn.remove_server"
	AcctBtnSignInAgain      Key = "acct.btn.sign_in_again"
	AcctBtnSignIn           Key = "acct.btn.sign_in"
	AcctBtnLinkApp          Key = "acct.btn.link_app"
	AcctBtnSignOutHere      Key = "acct.btn.sign_out_here"
	AcctBtnSignOutMac       Key = "acct.btn.sign_out_mac"
	// Sign-out scope words (SPEC-LIVROS §8.1, owner decision 2026-12-11):
	// "neste Mac" on macOS, "neste computador" elsewhere; the tails name
	// what the scope reaches, only on a Mac (Lumi.app runs only there).
	AcctScopeInMac        Key = "acct.scope.in_mac"
	AcctScopeInComputer   Key = "acct.scope.in_computer"
	AcctScopeFromMac      Key = "acct.scope.from_mac"
	AcctScopeFromComputer Key = "acct.scope.from_computer"
	AcctTailBothClients   Key = "acct.tail.both_clients"
	AcctTailAppStays      Key = "acct.tail.app_stays"
	AcctTailAppStaysNote  Key = "acct.tail.app_stays_note"
	AcctBtnRemoveAccount  Key = "acct.btn.remove_account"
	AcctBtnCloneBook      Key = "acct.btn.clone_book"
	AcctBtnLinkFolder     Key = "acct.btn.link_folder"
	AcctBtnOpenBook       Key = "acct.btn.open_book"
	AcctBtnAddServer      Key = "acct.btn.add_server"
	AcctBtnBooks          Key = "acct.btn.books"
	AcctBtnBack           Key = "acct.btn.back"
	AcctWebUnset          Key = "acct.web_unset"
	AcctServerWeb         Key = "acct.server_web"
	AcctHintApprove       Key = "acct.hint.approve"
	AcctHintAppOpen       Key = "acct.hint.app_open"
	AcctHintLinked        Key = "acct.hint.linked"
	AcctAskNotice         Key = "acct.ask.notice"
	AcctAskQuestion       Key = "acct.ask.question"
	AcctAskAllowed        Key = "acct.ask.allowed"
	AcctAskDenied         Key = "acct.ask.denied"
	AcctBtnAllow          Key = "acct.btn.allow"
	AcctBtnDeny           Key = "acct.btn.deny"
	AcctLoginTitle        Key = "acct.login.title"
	AcctLoginContinue     Key = "acct.login.continue"
	AcctLoginNeedsAccount Key = "acct.login.needs_account"
	AcctFieldServer       Key = "acct.field.server"
	AcctCheckingServer    Key = "acct.checking_server"
	AcctOnline            Key = "acct.online"
	AcctNoTLS             Key = "acct.no_tls"
	AcctFieldUser         Key = "acct.field.user"
	AcctFieldPassword     Key = "acct.field.password"
	AcctSigningIn         Key = "acct.signing_in"
	AcctShowPassword      Key = "acct.show_password"
	AcctHidePassword      Key = "acct.hide_password"
	AcctLoginFoot         Key = "acct.login_foot"
)

func init() {
	defN(map[Key][2][2]string{
		AcctNotChecked: {{"Não deu para conferir se %d nota tem texto não enviado; o texto guardado dela fica neste aparelho", "Não deu para conferir se %d notas têm texto não enviado; os textos guardados delas ficam neste aparelho"},
			{"Could not check whether %d note has unsent text; its stored text stays on this device", "Could not check whether %d notes have unsent text; their stored texts stay on this device"}},
		AcctUnsentStays: {{"%d nota tem texto que ainda não foi enviado; ele fica neste aparelho", "%d notas têm texto que ainda não foi enviado; ele fica neste aparelho"},
			{"%d note has text that was not sent yet; it stays on this device", "%d notes have text that was not sent yet; it stays on this device"}},
	})
	def(map[Key][2]string{
		AcctLinkedApp:           {"vinculada ao app", "linked to the app"},
		AcctAwaitingApp:         {"aguardando aprovação no app", "waiting for approval in the app"},
		AcctServerUnreachable:   {"servidor inacessível", "server unreachable"},
		AcctNotLumiHTTP:         {"não parece um servidor lumi (HTTP %d)", "does not look like a lumi server (HTTP %d)"},
		AcctNotLumiInvalid:      {"não parece um servidor lumi (resposta inválida)", "does not look like a lumi server (invalid response)"},
		AcctEnterServer:         {"informe o endereço do servidor", "enter the server address"},
		AcctInvalidAddress:      {"endereço inválido (ex.: https://lumi.exemplo.com)", "invalid address (e.g. https://lumi.example.com)"},
		AcctHTTPOnlyLocal:       {"http:// só é aceito para localhost, IPs privados e *.local — use https://", "http:// is only accepted for localhost, private IPs and *.local — use https://"},
		AcctFileFault:           {"⚠ arquivo de contas com defeito", "⚠ accounts file problem"},
		AcctInvalidWeb:          {"endereço web inválido (use https://…)", "invalid web address (use https://…)"},
		AcctWebSaved:            {"endereço web salvo", "web address saved"},
		AcctCancelled:           {"cancelado", "cancelled"},
		AcctEnterUser:           {"informe o usuário", "enter the username"},
		AcctEnterPassword:       {"informe a senha", "enter the password"},
		AcctSignedInAs:          {"entrou como %s em %s", "signed in as %s on %s"},
		AcctLinkDenied:          {"o Lumi.app não permitiu (o terminal não vai pedir de novo sozinho; v tenta outra vez)", "Lumi.app did not allow it (the terminal will not ask again on its own; v tries again)"},
		AcctLinkNoSession:       {"o Lumi.app também não está conectado nesta conta", "Lumi.app is not signed in to this account either"},
		AcctLinkNoPeer:          {"o Lumi.app não está aberto", "Lumi.app is not open"},
		AcctLinkExpired:         {"o link expirou — tente de novo", "the link expired — try again"},
		AcctBadCredentials:      {"usuário ou senha inválidos", "invalid username or password"},
		AcctDisabled:            {"conta desativada — fale com o administrador", "account disabled — contact the administrator"},
		AcctRateLimitedIn:       {"muitas tentativas — tente de novo em %s", "too many attempts — try again in %s"},
		AcctRateLimited:         {"muitas tentativas — tente mais tarde", "too many attempts — try again later"},
		AcctSignedOutTerminal:   {"saiu de %s%s", "signed out of %s%s"},
		AcctSignedOutMac:        {"saiu de %s %s%s", "signed out of %s %s%s"},
		AcctServerRemoved:       {"servidor %s removido", "server %s removed"},
		AcctAccountRemoved:      {"conta removida", "account removed"},
		AcctAppNotOpen:          {"o Lumi.app não está aberto — abra o app ou entre com senha (⏎)", "Lumi.app is not open — open the app or sign in with a password (⏎)"},
		AcctApproveInApp:        {"aprove no Lumi.app… (Esc cancela)", "approve in Lumi.app… (Esc cancels)"},
		AcctLinkCancelled:       {"pedido ao Lumi.app cancelado", "request to Lumi.app cancelled"},
		AcctAppTimeout:          {"o Lumi.app não respondeu a tempo", "Lumi.app did not answer in time"},
		AcctSignedInViaApp:      {"entrou como %s em %s pelo Lumi.app", "signed in as %s on %s through Lumi.app"},
		AcctNeedsSignIn:         {"precisa entrar", "sign-in needed"},
		AcctSessionExpired:      {"sessão expirada", "session expired"},
		AcctLinkUntil:           {"%s · até %s", "%s · until %s"},
		AcctConnectedLink:       {"conectada · %s", "signed in · %s"},
		AcctConnectedUntil:      {"conectada · sessão até %s", "signed in · session until %s"},
		AcctConnected:           {"conectada", "signed in"},
		AcctChecking:            {"verificando…", "checking…"},
		AcctOnlineMs:            {"online · %d ms", "online · %d ms"},
		AcctOffline:             {"offline — %s", "offline — %s"},
		AcctTitle:               {"contas e servidores", "accounts and servers"},
		AcctNoServers:           {"Nenhum servidor ainda.", "No servers yet."},
		AcctAddServerHint:       {"Adicione um servidor lumi para sincronizar seus livros.", "Add a lumi server to sync your books."},
		AcctHeadServers:         {"SERVIDORES", "SERVERS"},
		AcctHeadPath:            {"  →  contas  →  livros", "  →  accounts  →  books"},
		AcctNoFolderHere:        {"sem pasta aqui", "no folder here"},
		AcctNoFolderKeys:        {" — c clonar · L ligar pasta", " — c clone · L link folder"},
		AcctMoreRows:            {"   … mais %d", "   … %d more"},
		AcctWebPrompt:           {"endereço web › ", "web address › "},
		AcctBtnSave:             {"salvar", "save"},
		AcctBtnCancel:           {"cancelar", "cancel"},
		AcctEmptyAuto:           {"vazio = automático", "empty = automatic"},
		AcctConfirmSignOut:      {"Sair de %s?%s", "Sign out of %s?%s"},
		AcctConfirmSignOutMac:   {"Sair de %s %s?%s", "Sign out of %s %s?%s"},
		AcctConfirmRemove:       {"Remover %s %s?%s", "Remove %s %s?%s"},
		AcctConfirmRemoveServer: {"Remover o servidor e todas as suas contas?", "Remove the server and all its accounts?"},
		AcctBtnYes:              {"sim", "yes"},
		AcctBtnNo:               {"não", "no"},
		AcctBtnNewAccount:       {"nova conta", "new account"},
		AcctBtnCheck:            {"verificar", "check"},
		AcctBtnWeb:              {"endereço web", "web address"},
		AcctBtnRemoveServer:     {"remover servidor", "remove server"},
		AcctBtnSignInAgain:      {"entrar de novo", "sign in again"},
		AcctBtnSignIn:           {"entrar", "sign in"},
		AcctBtnLinkApp:          {"vincular ao app", "link with the app"},
		AcctBtnSignOutHere:      {"sair", "sign out"},
		AcctBtnSignOutMac:       {"sair %s", "sign out %s"},
		AcctScopeInMac:          {"neste Mac", "on this Mac"},
		AcctScopeInComputer:     {"neste computador", "on this computer"},
		AcctScopeFromMac:        {"deste Mac", "from this Mac"},
		AcctScopeFromComputer:   {"deste computador", "from this computer"},
		AcctTailBothClients:     {" (terminal e Lumi.app)", " (terminal and Lumi.app)"},
		AcctTailAppStays:        {" — o Lumi.app continua conectado", " — Lumi.app stays signed in"},
		AcctTailAppStaysNote:    {" (o Lumi.app continua conectado)", " (Lumi.app stays signed in)"},
		AcctBtnRemoveAccount:    {"remover conta", "remove account"},
		AcctBtnCloneBook:        {"clonar livro", "clone book"},
		AcctBtnLinkFolder:       {"ligar pasta", "link folder"},
		AcctBtnOpenBook:         {"abrir livro", "open book"},
		AcctBtnAddServer:        {"adicionar servidor", "add server"},
		AcctBtnBooks:            {"livros", "books"},
		AcctBtnBack:             {"voltar", "back"},
		AcctWebUnset:            {"não definido (w)", "not set (w)"},
		AcctServerWeb:           {"%s · web: %s", "%s · web: %s"},
		AcctHintApprove:         {"Lumi.app: aprove o pedido no app (ele pergunta antes de entrar)", "Lumi.app: approve the request in the app (it asks before signing in)"},
		AcctHintAppOpen:         {"Lumi.app aberto: v pede a sessão ao app, sem digitar a senha", "Lumi.app is open: v asks the app for the session, no password needed"},
		AcctHintLinked:          {"Lumi.app: sessão vinculada · s sai só aqui · S sai aqui e no app", "Lumi.app: session linked · s signs out here only · S here and in the app"},
		AcctAskNotice:           {"\u201c%s\u201d pede para entrar como %s em %s: responda em contas (ga)", "\u201c%s\u201d asks to sign in as %s on %s: answer in accounts (ga)"},
		AcctAskQuestion:         {"Outro programa neste computador, que se apresenta como \u201c%s\u201d, pede para entrar como %s em %s com a sessão do terminal. Permita só se foi você quem pediu.", "Another program on this computer, calling itself \u201c%s\u201d, asks to sign in as %s on %s with the terminal's session. Allow it only if you asked for it."},
		AcctAskAllowed:          {"\u201c%s\u201d pode entrar como %s", "\u201c%s\u201d can sign in as %s"},
		AcctAskDenied:           {"pedido recusado", "request denied"},
		AcctBtnAllow:            {"permitir", "allow"},
		AcctBtnDeny:             {"recusar", "deny"},
		AcctLoginTitle:          {"entrar num servidor", "sign in to a server"},
		AcctLoginContinue:       {"entrar para continuar", "sign in to continue"},
		AcctLoginNeedsAccount:   {"o livro precisa da sua conta neste servidor", "the book needs your account on this server"},
		AcctFieldServer:         {"servidor", "server"},
		AcctCheckingServer:      {" verificando servidor…", " checking the server…"},
		AcctOnline:              {"online", "online"},
		AcctNoTLS:               {"⚠ conexão sem TLS (http://)", "⚠ connection without TLS (http://)"},
		AcctFieldUser:           {"usuário", "username"},
		AcctFieldPassword:       {"senha", "password"},
		AcctSigningIn:           {" entrando em %s…", " signing in to %s…"},
		AcctShowPassword:        {"mostrar senha", "show password"},
		AcctHidePassword:        {"ocultar senha", "hide password"},
		AcctLoginFoot:           {"Tab / ⇧Tab campo · a senha nunca é salva", "Tab / ⇧Tab field · the password is never saved"},
	})
}
