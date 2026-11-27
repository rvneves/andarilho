<p align="center"><img src="Assets/andarilho-logo-fundo-claro.png" alt="Andarilho" width="260"></p>

# Andarilho

[Português](#português) · [English](#english)

## Português

**Andarilho** é um único arquivo `.exe` que abre o [Claude Code](https://claude.com/claude-code) oficial de forma portátil em computadores de uso público (lan house, biblioteca, telecentro). Sem instalar nada, sem pedir administrador: tudo fica numa pasta `Andarilho-dados`, ao lado do programa (de preferência num pendrive seu).

> O nome "Andarilho" não tem ligação com a Anthropic. Este é um projeto independente.

### Duas edições

Há dois downloads, ambos portáteis, bilíngues e com **Tor embutido**:

- **Andarilho GUI** — `andarilho-gui.exe`: abre uma telinha (Português/English, detectando o idioma do Windows) com três ações — **Usar agora** nesta máquina, **Salvar num pendrive** e **Gerar um ZIP** para levar ou enviar, cada uma com barra de progresso. Boa para preparar o pendrive num computador com internet e usar em outro, inclusive em redes bloqueadas.
- **Andarilho texto** — `andarilho-texto.exe`: abre direto no terminal, sem janela. Mesma execução do Claude Code, para quem prefere linha de comando ou máquinas sem interface gráfica. Idioma por `--idioma pt|en` (ou detecção automática).

As duas edições usam a mesma pasta `Andarilho-dados`: você pode preparar com a GUI e rodar com a de texto, ou o contrário.

### O que protege

**No caminho da rede**
- Antes de abrir, testa os caminhos até a Anthropic: conexão direta, o proxy configurado no Windows (só lido, nunca alterado) e, se o DNS da rede falhar ou mentir, resolução de nomes por HTTPS (DoH) como última opção. O nome do site continua visível para a rede (no início da conexão TLS); o conteúdo vai cifrado.
- Cria um proxy local que só aceita quem tem o token da sessão (outros programas da máquina não o usam).
- Descarta variáveis da máquina que mudariam proxy, certificados ou o Git do Claude Code, e o Git não grava senhas no Gerenciador de Credenciais do Windows.
- Ao sair do Claude Code, os programas que ele deixou rodando são encerrados.

**Nos dados locais**
- Cofre opcional com senha (AES-256-GCM, chave derivada com Argon2id) para suas credenciais e conversas.
- Modo sessão (disco da máquina, sem senha): ao sair, apaga login, histórico e configurações (`Andarilho-dados\perfil`, `home` e `temp`), sobrescrevendo com zeros quando dá — em SSD e pendrive isso não garante que não sobre cópia. Ficam os programas baixados (`Andarilho-dados\programas`) e os seus arquivos de trabalho (`Andarilho-trabalho\`).

### O que NÃO protege

- Keylogger (programa que grava o que você digita) ou captura de tela na máquina.
- Máquina comprometida que intercepte HTTPS (certificado falso, por exemplo).
- O login no navegador desta máquina: ao fazer login, use uma janela anônima do navegador e feche-a ao terminar — o login no navegador desta máquina não é apagado pelo Andarilho.

Se a máquina não é confiável, o Andarilho reduz riscos, mas não os elimina. Quando o local permitir, prefira um sistema em pendrive "live", como o Tails.

### Como usar

1. Baixe a edição desejada — `andarilho-gui.exe` ou `andarilho-texto.exe` (veja "Duas edições") — e confira o SHA-256 (veja abaixo).
2. Dê dois cliques (de preferência com o exe na raiz do pendrive: se ele estiver dentro da sua pasta de usuário, como `Downloads`, o Andarilho pergunta antes de continuar). Em pendrive, na primeira vez ele pergunta se você quer proteger os dados com senha. No disco da máquina usa o modo sessão automaticamente (e ainda pergunta sobre a senha).
3. Se houver internet, ele prepara a rede e abre o Claude Code. Sem internet, mostra um menu: **1** tentar de novo, **0** sair.
4. Entre com a **sua própria conta** do Claude. Cada pessoa usa a sua. Ao fazer login, use uma janela anônima do navegador e feche-a ao terminar — o login no navegador desta máquina não é apagado pelo Andarilho.

A primeira abertura baixa cerca de 400 MB e pode levar vários minutos (download e verificação do antivírus). É normal. Se a rede parar por um minuto, o download para; abrindo de novo, ele continua de onde parou. Quando sair uma versão nova do Claude Code, o Andarilho pergunta antes de baixar (Enter abre a versão que já está no pendrive).

`andarilho.exe --ajuda` mostra o resumo de uso; `--versao` mostra a versão.

### Sobre o Claude Code

O Claude Code é software proprietário da Anthropic. O Andarilho **não o redistribui**: na primeira execução baixa o programa do site oficial da Anthropic e confere o SHA-256 publicado por ela. Os termos de uso da Anthropic valem para você.

O Git portátil também é baixado na primeira execução, das Releases do Git for Windows no GitHub, com SHA-256 fixado no programa.

### SmartScreen e verificação do SHA-256

O Windows pode avisar "O Windows protegeu o computador", porque o arquivo é novo e não tem assinatura paga. Para conferir que o arquivo é o original, compare o hash com o arquivo `.sha256` publicado junto de cada exe nas Releases do repositório (troque `-gui` por `-texto` conforme a edição):

```powershell
(Get-FileHash .\andarilho-gui.exe -Algorithm SHA256).Hash
```

Se bater, clique em **Mais informações → Executar assim mesmo**. Se o arquivo veio baixado e o aviso persistir:

```powershell
Unblock-File .\andarilho.exe
```

### Limitações conhecidas

- Fechar a janela mata o processo na hora; os dados são recuperados/limpos na próxima execução.
- Pendrives HD/SSD USB podem ser vistos como disco fixo e ativar o modo sessão.
- Login em proxy da rede: só autenticação Basic.
- Somente Windows x64.

### Privacidade

O Andarilho não envia telemetria. O tráfego do Claude Code segue as regras da Anthropic.

### Roadmap

- **Já incluído:** Tor embutido (ajuda a sair em redes que filtram ou inspecionam a conexão).
- **Em breve:** túneis SSH e WireGuard.
- **Depois:** IA offline (llamafile) e pacote "completa".

### Licença

[MIT](LICENSE). O Claude Code não faz parte deste repositório e segue a licença da Anthropic.

---

## English

**Andarilho** ("wanderer") is a single `.exe` that runs the official [Claude Code](https://claude.com/claude-code) portably on public computers (internet cafes, libraries). No install, no admin rights: everything lives in an `Andarilho-dados` folder next to the program (ideally on your own USB stick).

> "Andarilho" is not affiliated with Anthropic. This is an independent project.

### Two editions

Two downloads, both portable, bilingual and with **Tor bundled in**:

- **Andarilho GUI** — `andarilho-gui.exe`: a small window (English/Portuguese, auto-detecting the Windows language) with three actions — **Use now** on this machine, **Save to a pendrive** and **Make a ZIP** to carry or send, each with a progress bar. Handy for preparing the USB stick on a machine with internet and using it on another, including blocked networks.
- **Andarilho text** — `andarilho-texto.exe`: runs straight in the terminal, no window. Same Claude Code launch, for command-line users or machines without a GUI. Language via `--idioma pt|en` (or auto-detected).

Both editions share the same `Andarilho-dados` folder, so you can prepare with the GUI and run with the text edition, or vice versa.

### What it protects

- **Network path:** before starting, it tests the routes to Anthropic: direct connection, the proxy configured in Windows (read only, never changed) and, as a last resort when the network's DNS fails or lies, DNS over HTTPS. The site name is still visible to the network (at the start of the TLS connection); the content is encrypted. A local proxy only accepts the per-session token. Machine variables that would change Claude Code's proxy, certificates or Git are dropped, and Git does not store passwords in the Windows Credential Manager. Programs Claude Code leaves running are terminated when it exits.
- **Local data:** optional password vault (AES-256-GCM, Argon2id key derivation). Session mode (machine disk, no password) erases login, history and settings on exit (`Andarilho-dados\perfil`, `home`, `temp`), overwriting with zeros when possible (no guarantee on SSDs and USB sticks); downloaded programs (`Andarilho-dados\programas`) and your work files (`Andarilho-trabalho\`) stay.

### What it does NOT protect

- Keyloggers or screen capture on the machine.
- A compromised machine intercepting HTTPS.
- The browser login on this machine: when signing in, use a private/incognito browser window and close it when done — Andarilho does not erase the browser's login.

If the machine is untrusted, use a live USB system such as Tails when allowed.

### Usage

Download your edition (`andarilho-gui.exe` or `andarilho-texto.exe`, see "Two editions"), verify its SHA-256, double-click, and answer the first-run question (on a USB stick it asks about a password; on the machine's disk it uses session mode automatically). With internet it starts Claude Code; without it shows a menu (**1** retry, **0** quit). Sign in with your own Claude account, in a private browser window that you close afterwards. If the exe is inside your user folder (e.g. Downloads) it asks before continuing; keep it at the root of the USB stick. The first start downloads about 400 MB and can take minutes (antivirus scanning); a stalled download resumes where it stopped on the next run, and new Claude Code versions are only downloaded if you say yes.

Claude Code is Anthropic's proprietary software. Andarilho never redistributes it: it is downloaded from Anthropic's official site on first run and verified by SHA-256.

Portable Git is also downloaded on first run from the Git for Windows GitHub Releases, with a pinned SHA-256.

### SmartScreen

Windows may warn because the file is new and unsigned. Check the hash with `(Get-FileHash .\andarilho-gui.exe -Algorithm SHA256).Hash` against the `.sha256` published next to each exe in the repository's Releases (swap `-gui` for `-texto` per edition), then **More info → Run anyway**, or run `Unblock-File .\andarilho-gui.exe`.

### Known limitations

Closing the window kills the process (data is recovered on next run); USB HDD/SSD may be detected as a fixed disk and force session mode; upstream proxy login is Basic only; Windows x64 only.

### Privacy, roadmap, license

No telemetry from Andarilho itself. Tor is already bundled in; coming next: SSH/WireGuard tunnels; later: offline AI (llamafile) and a "complete" package. License: [MIT](LICENSE).
