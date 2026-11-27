package app

// Todas as frases mostradas ao usuário ficam aqui.

const msgSeguranca = `O que o Andarilho protege: o caminho até a Anthropic (túnel, DNS) e,
com senha, o que fica gravado no pendrive ou no disco.
O que ele não protege: uma máquina com keylogger, captura de tela ou
interceptação de HTTPS. Nesse caso, se o local permitir, inicie o computador
por um sistema próprio em pendrive (por exemplo, o Tails).`

const (
	msgJaAberto  = "O Andarilho já está aberto nesta máquina."
	msgErroTrava = "Não consegui preparar a pasta Andarilho-dados: %v"

	// Ruling R11: pergunta com padrão NÃO.
	msgDentroDoPerfil = "Você está rodando o Andarilho de dentro da pasta de usuário desta máquina (ex.: Downloads). Configurações deixadas por outras pessoas podem ser carregadas pelo Claude Code. Recomendo mover o andarilho.exe para a raiz do pendrive."
	promptContinuar   = "Continuar mesmo assim? [s/N] "
	msgMoverParaRaiz  = "Mova o andarilho.exe para a raiz do pendrive (ou para uma pasta fora da sua pasta de usuário) e abra de novo."

	msgConfigIlegivel      = "Aviso: as preferências estavam ilegíveis; guardei o arquivo como %s e vou perguntar de novo."
	msgCofreForcaProtegido = "Há um cofre com senha nesta pasta; vou usá-lo (as preferências diziam outra coisa)."
	msgErroRestos          = "Aviso: não consegui apagar restos de uma sessão interrompida: %v"
	msgCofreDanificado     = "O arquivo do cofre está danificado ou não é um cofre do Andarilho: %s\nNada foi apagado. Guarde uma cópia desse arquivo antes de qualquer outra coisa."
	msgLimpezaIncompleta   = "Dados guardados. Alguns arquivos ainda não puderam ser apagados; serão apagados na próxima vez."
	msgPastaAindaAberta    = "Atenção: seus dados foram guardados no cofre, mas a pasta %s ainda tem arquivos abertos (algum programa os está usando). Não retire o pendrive: feche outros programas e rode o Andarilho de novo para terminar a limpeza."
	msgPastaAindaAbertaPC  = "Atenção: seus dados foram guardados no cofre, mas a pasta %s ainda tem arquivos abertos (algum programa os está usando). Feche outros programas e rode o Andarilho de novo para terminar a limpeza antes de ir embora."
	msgConfigSumiuCofre    = "As preferências sumiram, mas há um cofre com senha; vou pedir a senha dele."
	msgErroGravarConfig    = "Não consegui gravar as preferências: %v"
	msgPastaAbertaIncerta  = "Aviso: não consegui verificar a pasta do perfil (%v); vou tratá-la como aberta."

	msgNoPendrive     = "Estou num pendrive."
	msgNoDisco        = "Estou no disco desta máquina."
	msgPerguntaSenha  = "Proteger seus dados com senha? [s/N] "
	msgSemRecuperacao = "Atenção: sem a senha não há como recuperar seus dados. Guarde-a bem."
	msgModoSessao     = "Sem senha no disco de outra máquina: ao sair, apago login, histórico e escolhas (na próxima vez você entra de novo)."
	msgPendriveAberto = "Sem senha: seu login do Claude fica guardado aberto neste pendrive. Quem pegar o pendrive pode usá-lo."

	promptSenhaNova   = "Escolha a senha: "
	promptSenhaRepita = "Repita a senha: "
	promptSenha       = "Senha do Andarilho: "
	msgSenhaVazia     = "A senha não pode ser vazia."
	msgSenhasDiferem  = "As senhas não conferem. Tente de novo."
	msgSenhaErrada    = "Senha errada."
	msgSenhaDesisto   = "Senha errada três vezes. Saindo; seus dados continuam guardados."
	msgErroLerSenha   = "Não consegui ler a senha: %v"

	msgSessaoCaiu         = "A sessão anterior não foi fechada direito. Digite a senha para guardar os dados de novo."
	msgSessaoCaiuSemCofre = "A sessão anterior não foi fechada direito e ainda não há cofre; escolha a senha para guardar os dados."
	msgFalhaFecharAntes   = "Não consegui guardar os dados da sessão anterior: %v"
	msgSessaoLimpa        = "Limpando os dados da sessão anterior."

	msgCofreAbrir    = "Abrindo seus dados…"
	msgErroAbrir     = "Não consegui abrir o cofre: %v"
	msgCofreFechar   = "Guardando seus dados com senha…"
	msgCofreGuardado = "Dados guardados."
	msgFecharVazio   = "A abertura do cofre falhou nesta sessão; nada foi guardado e o cofre anterior continua intacto."
	msgErroFechar    = "Não consegui guardar os dados: %v\nOs arquivos continuam em %s; na próxima vez o Andarilho tenta guardar de novo."
	msgErroLimpar    = "Não consegui apagar tudo da sessão: %v"
	msgErroPastas    = "Não consegui criar as pastas do Andarilho: %v"

	msgTestandoRede       = "Testando a conexão com a Anthropic…"
	msgSemCaminho         = "Não encontrei um caminho até a Anthropic:"
	msgMenu               = "1 tentar de novo  2 passar pelo Tor (mais lento; protege a conexão nesta rede)  0 sair: "
	msgAbrindoTor         = "Abrindo o Tor (pode levar alguns minutos; tentando direto, depois pontes)…"
	msgAbrindoTorPontes   = "Abrindo o Tor por pontes disfarçadas (obfs4), porque esta rede filtra o Tor comum (pode levar alguns minutos)…"
	msgTorConectado       = "Tor conectado. O tráfego do Claude vai sair por ele."
	msgTorFalhou          = "Não consegui passar por esta rede nem pelo Tor."
	msgTorIndisponivel    = "O Tor não está disponível nesta versão."
	msgLoginInseguro      = "Esta rede não é segura para o login: um login novo abre o navegador desta máquina, fora do túnel, e pode ser visto por quem controla a rede. Faça o login antes, numa rede sem bloqueio nem inspeção, e traga o pendrive já logado."
	promptLoginMesmoAssim = "Fazer o login aqui mesmo assim? [s/N] "
	msgRedeInspeciona     = "Atenção: esta rede abre as conexões seguras (inspeciona HTTPS). Quem controla a rede pode ver o conteúdo das suas conversas. O Tor (opção 2) protege a conexão; sem ele, prefira outra máquina ou rede."
	msgProxyPedeLogin     = "O proxy da rede pede usuário e senha (os mesmos que você usaria no navegador)."
	promptUsuarioProxy    = "Usuário do proxy (Enter para pular): "
	promptSenhaProxy      = "Senha do proxy: "
	msgProxyNaoSuportado  = "Este tipo de login de proxy (%s) não é suportado nesta versão do Andarilho; só o Basic."
	msgProxyRecusou       = "Usuário ou senha do proxy recusados; abra o Andarilho de novo para tentar outra vez."
	msgProxyPediuDurante  = "Aviso: durante a sessão o proxy da rede passou a pedir login; se algo falhou, abra o Andarilho de novo."

	msgBaixandoClaude      = "Baixando o Claude Code (primeira vez, ~400 MB; fechar a janela cancela o download, que continua de onde parou na próxima vez)…"
	msgConferindoClaude    = "Conferindo a versão do Claude Code…"
	msgPreparandoGit       = "Preparando o Git portátil (só na primeira vez; num pendrive pode levar até 10 minutos)…"
	msgAtualizacaoSuspeita = "Aviso: a atualização baixada não conferiu; seguindo com a versão anterior verificada."
	msgLocalCorrompido     = "A cópia do Claude Code guardada aqui estava corrompida (foi descartada) e não consegui baixar outra: %v"
	msgLocalCorrompidoHash = "A cópia do Claude Code guardada aqui estava corrompida (foi descartada) e a versão baixada agora não conferiu (possível adulteração na rede). Tente em outra rede."
	msgErroGarantir        = "Não consegui preparar o Claude Code: %v"
	msgSemBash             = "O Git portátil está incompleto (falta o bash). Apague a pasta Andarilho-dados\\programas\\git e abra de novo."
	msgErroProxy           = "Não consegui abrir o túnel local: %v"
	msgPrimeiraAbertura    = "Abrindo o Claude Code. Na primeira vez pode levar alguns minutos (o antivírus confere o programa)."
	msgErroRodar           = "Não consegui abrir o Claude Code: %v"
	msgAte                 = "Até a próxima."

	// Ruling R12
	msgPerguntaAtualizar   = "Há uma versão nova do Claude Code (~400 MB). Baixar agora? [s/N] "
	msgBaixandoAtualizacao = "Baixando a versão nova do Claude Code (fechar a janela cancela; da próxima vez continua de onde parou)…"
	msgDownloadParado      = "O download parou (a rede ficou um minuto sem mandar nada). Abra o Andarilho de novo: ele continua de onde parou."

	// revisão final, item 7
	msgLoginNavegador = "Ao fazer login, use uma janela anônima do navegador e feche-a ao terminar — o login no navegador desta máquina não é apagado pelo Andarilho."
)

const msgAjuda = `Uso: andarilho [--versao] [--ajuda] [--debug [--manter-log]] [--idioma pt|en]

Abre o Claude Code oficial de forma portátil: tudo fica na pasta
Andarilho-dados, ao lado do programa. Na primeira vez pergunta se você quer
proteger seus dados com senha.

--debug       grava em Andarilho-dados\logs o tempo de cada etapa (rede,
              downloads, Git, cofre, sessão), sem senhas nem tokens.
--manter-log  no modo sessão, guarda esse registro ao sair (o normal é apagar).
--idioma      idioma: pt (português) ou en (inglês). Padrão: o idioma do sistema.

`

const (
	msgPrecisaPreparar  = "Prepare o pendrive numa rede sem bloqueio antes de usar aqui (na primeira vez é preciso baixar o Claude Code)."
	msgRastroGuardado   = "Registro de diagnóstico (--debug) em: %s"
	msgRastroSemArquivo = "Aviso: não consegui criar o registro do --debug (%v); sigo sem ele.\n"
	msgRastroApagado    = "Modo sessão: apaguei o registro de diagnóstico ao sair (use --manter-log para guardá-lo)."
)

// Frases usadas por cmd/andarilho.
const (
	MsgOpcaoDesconhecida = "Opção desconhecida: %s (veja --ajuda)\n"
	MsgSemPastaDoExe     = "Não consegui descobrir a pasta do Andarilho: %v\n"
	MsgEnterParaFechar   = "Pressione Enter para fechar."
)
