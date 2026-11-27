package app

// textosEN devolve as frases em inglês. Toda tradução preserva os verbos de
// formato (%v, %s…) e as quebras de linha do português correspondente.
func textosEN() Textos {
	return Textos{
		GuiLead:               "Open Claude Code on any machine — no install, no trace left behind.",
		GuiUsarAgora:          "Use now on this machine",
		GuiUsarAgoraDesc:      "Opens Claude Code right away, from this program.",
		GuiSalvarPendrive:     "Save to a pendrive",
		GuiSalvarPendriveDesc: "Copies Andarilho ready to use onto a pendrive.",
		GuiGerarZip:           "Make a ZIP",
		GuiGerarZipDesc:       "Packs it into a .zip to carry or send.",
		GuiRedeBloqueada:      "Prepare for a blocked network",
		GuiRedeBloqueadaDesc:  "Downloads Claude now, includes Tor and leaves you already logged in on this free network.",
		GuiStatusPronto:       "Ready. Tor included.",
		GuiAjuda:              "Help",
		GuiSair:               "Quit",
		GuiIdioma:             "Language",
		GuiEmBreveTitulo:      "Coming soon",
		GuiEmBreveTexto:       "Saving to a pendrive and making a ZIP arrive in the next step of Andarilho.",
		GuiJaAberta:           "Andarilho is already open on this machine.",
		GuiPreparando:         "Preparing on this machine… do not close the window.",
		GuiErroPreparar:       "Could not download Claude Code on this network. Prepare on a network without blocking and try again.",
		GuiAbrindo:            "Opening Claude Code…",
		GuiTituloPendrive:     "Choose the pendrive or destination folder",
		GuiTituloZip:          "Save the ZIP as…",
		GuiCopiando:           "Copying to the pendrive…",
		GuiZipando:            "Making the ZIP…",
		GuiExportBaixando:     "Downloading Claude Code for the package…",
		GuiExportOk:           "Done! Saved to:",
		GuiExportErro:         "Could not export. Check that there is space at the destination and try again.",
		MsgSeguranca: `What Andarilho protects: the path to Anthropic (tunnel, DNS) and,
with a password, whatever is saved on the pendrive or disk.
What it does not protect: a machine with a keylogger, screen capture or
HTTPS interception. In that case, if the place allows it, boot the computer
from your own system on a pendrive (for example, Tails).`,

		MsgJaAberto:  "Andarilho is already open on this machine.",
		MsgErroTrava: "Could not prepare the Andarilho-dados folder: %v",

		MsgDentroDoPerfil: "You are running Andarilho from inside this machine's user folder (e.g. Downloads). Settings left by other people may be loaded by Claude Code. I recommend moving andarilho.exe to the root of the pendrive.",
		PromptContinuar:   "Continue anyway? [y/N] ",
		MsgMoverParaRaiz:  "Move andarilho.exe to the root of the pendrive (or to a folder outside your user folder) and open it again.",

		MsgConfigIlegivel:      "Warning: the preferences were unreadable; I saved the file as %s and will ask again.",
		MsgCofreForcaProtegido: "There is a password-protected vault in this folder; I will use it (the preferences said otherwise).",
		MsgErroRestos:          "Warning: could not delete leftovers from an interrupted session: %v",
		MsgCofreDanificado:     "The vault file is damaged or is not an Andarilho vault: %s\nNothing was deleted. Keep a copy of that file before doing anything else.",
		MsgLimpezaIncompleta:   "Data saved. Some files could not be deleted yet; they will be deleted next time.",
		MsgPastaAindaAberta:    "Attention: your data was saved in the vault, but the folder %s still has open files (some program is using them). Do not remove the pendrive: close other programs and run Andarilho again to finish the cleanup.",
		MsgPastaAindaAbertaPC:  "Attention: your data was saved in the vault, but the folder %s still has open files (some program is using them). Close other programs and run Andarilho again to finish the cleanup before you leave.",
		MsgConfigSumiuCofre:    "The preferences are gone, but there is a password-protected vault; I will ask for its password.",
		MsgErroGravarConfig:    "Could not save the preferences: %v",
		MsgPastaAbertaIncerta:  "Warning: could not check the profile folder (%v); I will treat it as open.",

		MsgNoPendrive:     "I am on a pendrive.",
		MsgNoDisco:        "I am on this machine's disk.",
		MsgPerguntaSenha:  "Protect your data with a password? [y/N] ",
		MsgSemRecuperacao: "Attention: without the password there is no way to recover your data. Keep it safe.",
		MsgModoSessao:     "No password on another machine's disk: when you leave, I delete login, history and choices (next time you sign in again).",
		MsgPendriveAberto: "No password: your Claude login is kept open on this pendrive. Whoever takes the pendrive can use it.",

		PromptSenhaNova:   "Choose the password: ",
		PromptSenhaRepita: "Repeat the password: ",
		PromptSenha:       "Andarilho password: ",
		MsgSenhaVazia:     "The password cannot be empty.",
		MsgSenhasDiferem:  "The passwords do not match. Try again.",
		MsgSenhaErrada:    "Wrong password.",
		MsgSenhaDesisto:   "Wrong password three times. Exiting; your data is still saved.",
		MsgErroLerSenha:   "Could not read the password: %v",

		MsgSessaoCaiu:         "The previous session was not closed properly. Enter the password to save the data again.",
		MsgSessaoCaiuSemCofre: "The previous session was not closed properly and there is no vault yet; choose the password to save the data.",
		MsgFalhaFecharAntes:   "Could not save the data from the previous session: %v",
		MsgSessaoLimpa:        "Cleaning up the previous session's data.",

		MsgCofreAbrir:    "Opening your data…",
		MsgErroAbrir:     "Could not open the vault: %v",
		MsgCofreFechar:   "Saving your data with a password…",
		MsgCofreGuardado: "Data saved.",
		MsgFecharVazio:   "Opening the vault failed this session; nothing was saved and the previous vault is still intact.",
		MsgErroFechar:    "Could not save the data: %v\nThe files are still in %s; next time Andarilho will try to save again.",
		MsgErroLimpar:    "Could not delete everything from the session: %v",
		MsgErroPastas:    "Could not create the Andarilho folders: %v",

		MsgTestandoRede:       "Testing the connection to Anthropic…",
		MsgSemCaminho:         "I could not find a path to Anthropic:",
		MsgMenu:               "1 try again  2 go through Tor (slower; protects the connection on this network)  0 quit: ",
		MsgAbrindoTor:         "Opening Tor (may take a few minutes; trying direct, then bridges)…",
		MsgAbrindoTorPontes:   "Opening Tor through disguised bridges (obfs4), because this network filters ordinary Tor (may take a few minutes)…",
		MsgTorConectado:       "Tor connected. Claude's traffic will go out through it.",
		MsgTorFalhou:          "I could not get through this network, not even with Tor.",
		MsgTorIndisponivel:    "Tor is not available in this version.",
		MsgLoginInseguro:      "This network is not safe for login: a new login opens this machine's browser, outside the tunnel, and can be seen by whoever controls the network. Log in beforehand, on a network with no blocking or inspection, and bring the pendrive already logged in.",
		PromptLoginMesmoAssim: "Log in here anyway? [y/N] ",
		MsgRedeInspeciona:     "Attention: this network opens secure connections (inspects HTTPS). Whoever controls the network can see the content of your conversations. Tor (option 2) protects the connection; without it, prefer another machine or network.",
		MsgProxyPedeLogin:     "The network proxy asks for a username and password (the same ones you would use in the browser).",
		PromptUsuarioProxy:    "Proxy username (Enter to skip): ",
		PromptSenhaProxy:      "Proxy password: ",
		MsgProxyNaoSuportado:  "This kind of proxy login (%s) is not supported in this version of Andarilho; only Basic.",
		MsgProxyRecusou:       "Proxy username or password rejected; open Andarilho again to try once more.",
		MsgProxyPediuDurante:  "Warning: during the session the network proxy started asking for a login; if something failed, open Andarilho again.",

		MsgBaixandoClaude:      "Downloading Claude Code (first time, ~400 MB; closing the window cancels the download, which resumes where it left off next time)…",
		MsgConferindoClaude:    "Checking the Claude Code version…",
		MsgPreparandoGit:       "Preparing portable Git (only the first time; on a pendrive it may take up to 10 minutes)…",
		MsgAtualizacaoSuspeita: "Warning: the downloaded update did not check out; continuing with the previously verified version.",
		MsgLocalCorrompido:     "The copy of Claude Code kept here was corrupted (it was discarded) and I could not download another: %v",
		MsgLocalCorrompidoHash: "The copy of Claude Code kept here was corrupted (it was discarded) and the version downloaded now did not check out (possible tampering on the network). Try another network.",
		MsgErroGarantir:        "Could not prepare Claude Code: %v",
		MsgSemBash:             "Portable Git is incomplete (bash is missing). Delete the folder Andarilho-dados\\programas\\git and open again.",
		MsgErroProxy:           "Could not open the local tunnel: %v",
		MsgPrimeiraAbertura:    "Opening Claude Code. The first time it may take a few minutes (the antivirus checks the program).",
		MsgErroRodar:           "Could not open Claude Code: %v",
		MsgAte:                 "See you next time.",

		MsgPerguntaAtualizar:   "There is a new version of Claude Code (~400 MB). Download now? [y/N] ",
		MsgBaixandoAtualizacao: "Downloading the new version of Claude Code (closing the window cancels; next time it resumes where it left off)…",
		MsgDownloadParado:      "The download stopped (the network sent nothing for a minute). Open Andarilho again: it resumes where it left off.",

		MsgLoginNavegador: "When you log in, use a private browser window and close it when you finish — the login in this machine's browser is not deleted by Andarilho.",

		MsgAjuda: `Usage: andarilho [--versao] [--ajuda] [--debug [--manter-log]] [--idioma pt|en]

Opens the official Claude Code portably: everything stays in the
Andarilho-dados folder, next to the program. The first time, it asks whether you
want to protect your data with a password.

--debug       records in Andarilho-dados\logs the time of each step (network,
              downloads, Git, vault, session), with no passwords or tokens.
--manter-log  in session mode, keeps that record on exit (normally it is deleted).
--idioma      language: pt (Portuguese) or en (English). Default: the system language.

`,

		MsgPrecisaPreparar:  "Prepare the pendrive on a network without blocking before using it here (the first time, Claude Code has to be downloaded).",
		MsgRastroGuardado:   "Diagnostic record (--debug) at: %s",
		MsgRastroSemArquivo: "Warning: could not create the --debug record (%v); continuing without it.\n",
		MsgRastroApagado:    "Session mode: I deleted the diagnostic record on exit (use --manter-log to keep it).",

		MsgOpcaoDesconhecida: "Unknown option: %s (see --ajuda)\n",
		MsgSemPastaDoExe:     "Could not find the Andarilho folder: %v\n",
		MsgEnterParaFechar:   "Press Enter to close.",
	}
}
