package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image/png"
	"os"
	"strings"
	"time"

	"github.com/lxn/walk"
	dec "github.com/lxn/walk/declarative"

	"github.com/rvneves/andarilho/internal/app"
	"github.com/rvneves/andarilho/internal/exportar"
	"github.com/rvneves/andarilho/internal/idioma"
	"github.com/rvneves/andarilho/internal/layout"
	"github.com/rvneves/andarilho/internal/versao"
)

//go:embed icone.png
var iconePNG []byte

//go:embed logo.png
var logoPNG []byte

// abrirJanela sobe a tela gráfica (plano 4b/4c). "Usar agora" prepara e abre o
// Claude; "Salvar no pendrive"/"Gerar ZIP" exportam o pacote (baixando o Claude
// antes, se a caixa "rede bloqueada" estiver marcada). Tudo que demora mostra a
// barra de progresso.
func abrirJanela(exe string, o app.Opcoes, id idioma.Idioma) int {
	liberar, ja := travarGUI()
	if ja {
		walk.MsgBox(nil, "Andarilho", app.Catalogo(id).GuiJaAberta, walk.MsgBoxIconInformation)
		return app.SaidaOK
	}
	defer liberar()

	atual := id
	l := layout.Novo(exe)
	glog := novoGUILog(l)
	defer glog.fechar()

	var mw *walk.MainWindow
	var compMain, compPrep *walk.Composite
	var lblLead, lblStatus, lblPrep *walk.Label
	var btnUsar, btnPen, btnZip, btnOK *walk.PushButton
	var chkRede *walk.CheckBox
	var cbIdioma *walk.ComboBox
	var barra *walk.ProgressBar

	// winIcon (barra de tarefas/título) vem do ícone quadrado; a imagem interna
	// usa o logo de fundo claro, que já traz o nome "ANDARILHO".
	var winIcon *walk.Icon
	if img, _ := png.Decode(bytes.NewReader(iconePNG)); img != nil {
		winIcon, _ = walk.NewIconFromImageForDPI(img, 96)
	}
	var icone walk.Image
	if img, _ := png.Decode(bytes.NewReader(logoPNG)); img != nil {
		if bmp, err := walk.NewBitmapFromImageForDPI(img, 96); err == nil {
			icone = bmp
		}
	}

	aplicar := func(t app.Textos) {
		lblLead.SetText(t.GuiLead)
		btnUsar.SetText(t.GuiUsarAgora)
		btnPen.SetText(t.GuiSalvarPendrive)
		btnZip.SetText(t.GuiGerarZip)
		chkRede.SetText(t.GuiRedeBloqueada)
		lblStatus.SetText(t.GuiStatusPronto)
	}

	mostraPreparo := func(texto string) {
		btnOK.SetVisible(false)
		compMain.SetVisible(false)
		compPrep.SetVisible(true)
		barra.SetMarqueeMode(true)
		lblPrep.SetText(texto)
	}

	// voltarInicio fecha a tela de progresso e volta à tela inicial (usado pelo
	// botão OK que aparece ao terminar o ZIP/pendrive).
	voltarInicio := func() {
		btnOK.SetVisible(false)
		barra.SetMarqueeMode(true)
		barra.SetValue(0)
		compPrep.SetVisible(false)
		compMain.SetVisible(true)
	}

	// progresso devolve um callback que atualiza a barra (determinada) e o texto,
	// sem inundar a UI (só quando o % muda).
	progresso := func(verbo string) func(feitos, total int64) {
		ultimo := -1
		return func(feitos, total int64) {
			pct := 0
			if total > 0 {
				pct = int(feitos * 100 / total)
			}
			if pct == ultimo {
				return
			}
			ultimo = pct
			mw.Synchronize(func() {
				barra.SetValue(pct)
				lblPrep.SetText(fmt.Sprintf("%s %d%%", verbo, pct))
			})
		}
	}

	abrirConsole := func() {
		mostraPreparo(app.Catalogo(atual).GuiAbrindo)
		od := o
		od.Debug, od.ManterLog = true, true
		cmd := comandoConsole(exe, od, atual)
		glog.linha("abrindo console: %v", cmd.Args)
		if err := cmd.Start(); err != nil {
			glog.linha("FALHA ao abrir console: %v", err)
			barra.SetMarqueeMode(false)
			lblPrep.SetText(app.Catalogo(atual).GuiErroPreparar)
			return
		}
		glog.linha("console aberto (pid %d); fechando a janela", cmd.Process.Pid)
		go func() {
			time.Sleep(1800 * time.Millisecond)
			mw.Synchronize(func() { mw.Close() })
		}()
	}

	usarAgora := func() {
		precisa := app.PrecisaPreparar(l)
		glog.linha("usar agora (idioma=%s, precisaPreparar=%v)", atual, precisa)
		if !precisa {
			abrirConsole()
			return
		}
		mostraPreparo(app.Catalogo(atual).GuiPreparando)
		glog.linha("preparo: iniciando download")
		go func() {
			err := app.PrepararBinarios(context.Background(), l, atual, func(m string) {
				glog.linha("preparo: %s", m)
				mw.Synchronize(func() { lblPrep.SetText(m) })
			})
			mw.Synchronize(func() {
				if err != nil {
					glog.linha("preparo FALHOU: %v", err)
					barra.SetMarqueeMode(false)
					lblPrep.SetText(app.Catalogo(atual).GuiErroPreparar)
					return
				}
				glog.linha("preparo concluído")
				abrirConsole()
			})
		}()
	}

	// itensPacote monta a lista de arquivos do pacote: o exe (como andarilho.exe)
	// mais o Claude/Git já baixados (programas), se existirem.
	itensPacote := func() ([]exportar.Item, error) {
		itens := []exportar.Item{{Origem: exe, Destino: "andarilho.exe"}}
		if _, err := os.Stat(l.Programas); err == nil {
			pit, err := exportar.ItensDePasta(l.Programas, "Andarilho-dados/programas")
			if err != nil {
				return nil, err
			}
			itens = append(itens, pit...)
		}
		return itens, nil
	}

	// exportarPacote roda a exportação (cópia ou zip) em segundo plano, baixando
	// o Claude antes se a caixa "rede bloqueada" estiver marcada e faltar.
	exportarPacote := func(destino, verbo string, acao func([]exportar.Item, func(int64, int64)) error) {
		incluirBin := chkRede.Checked()
		mostraPreparo(verbo)
		glog.linha("exportar para %q (verbo=%s, redeBloqueada=%v)", destino, verbo, incluirBin)
		go func() {
			if incluirBin && app.PrecisaPreparar(l) {
				mw.Synchronize(func() { barra.SetMarqueeMode(true); lblPrep.SetText(app.Catalogo(atual).GuiExportBaixando) })
				if err := app.PrepararBinarios(context.Background(), l, atual, func(m string) {
					glog.linha("export preparo: %s", m)
					mw.Synchronize(func() { lblPrep.SetText(m) })
				}); err != nil {
					glog.linha("export preparo FALHOU: %v", err)
					mw.Synchronize(func() {
						barra.SetMarqueeMode(false)
						lblPrep.SetText(app.Catalogo(atual).GuiErroPreparar)
						btnOK.SetVisible(true)
					})
					return
				}
			}
			itens, err := itensPacote()
			if err == nil {
				mw.Synchronize(func() { barra.SetMarqueeMode(false); barra.SetRange(0, 100) })
				err = acao(itens, progresso(verbo))
			}
			mw.Synchronize(func() {
				if err != nil {
					glog.linha("exportar FALHOU: %v", err)
					barra.SetMarqueeMode(false)
					lblPrep.SetText(app.Catalogo(atual).GuiExportErro)
					btnOK.SetVisible(true)
					return
				}
				glog.linha("exportar concluído: %s", destino)
				barra.SetValue(100)
				lblPrep.SetText(app.Catalogo(atual).GuiExportOk + "\n" + destino)
				btnOK.SetVisible(true)
			})
		}()
	}

	salvarPendrive := func() {
		dlg := walk.FileDialog{Title: app.Catalogo(atual).GuiTituloPendrive}
		if ok, _ := dlg.ShowBrowseFolder(mw); !ok || dlg.FilePath == "" {
			return
		}
		dest := dlg.FilePath
		exportarPacote(dest, app.Catalogo(atual).GuiCopiando, func(itens []exportar.Item, prog func(int64, int64)) error {
			return exportar.Copiar(dest, itens, prog)
		})
	}

	gerarZip := func() {
		dlg := walk.FileDialog{Title: app.Catalogo(atual).GuiTituloZip, Filter: "ZIP (*.zip)|*.zip|*.*"}
		if ok, _ := dlg.ShowSave(mw); !ok || dlg.FilePath == "" {
			return
		}
		dest := dlg.FilePath
		if !strings.HasSuffix(strings.ToLower(dest), ".zip") {
			dest += ".zip"
		}
		exportarPacote(dest, app.Catalogo(atual).GuiZipando, func(itens []exportar.Item, prog func(int64, int64)) error {
			return exportar.Zipar(dest, itens, prog)
		})
	}

	_, err := (dec.MainWindow{
		AssignTo: &mw,
		Title:    "Andarilho",
		Icon:     winIcon,
		Size:     dec.Size{Width: 340, Height: 240},
		MinSize:  dec.Size{Width: 300, Height: 210},
		Layout:   dec.HBox{},
		Children: []dec.Widget{
			dec.Composite{
				MaxSize: dec.Size{Width: 96},
				Layout:  dec.VBox{MarginsZero: true, SpacingZero: true},
				Children: []dec.Widget{
					dec.ImageView{Image: icone, Mode: dec.ImageViewModeZoom, MinSize: dec.Size{Width: 72, Height: 72}, MaxSize: dec.Size{Width: 88, Height: 88}},
					dec.Label{Text: "v" + versao.Versao, Font: dec.Font{PointSize: 7}, TextColor: walk.RGB(110, 116, 128)},
					dec.VSpacer{},
				},
			},
			dec.Composite{
				AssignTo: &compMain,
				Layout:   dec.VBox{Spacing: 6},
				Children: []dec.Widget{
					dec.Composite{
						Layout: dec.HBox{MarginsZero: true},
						Children: []dec.Widget{
							dec.HSpacer{},
							dec.ComboBox{
								AssignTo:     &cbIdioma,
								MaxSize:      dec.Size{Width: 110},
								Model:        []string{"Português", "English"},
								CurrentIndex: boolToInt(atual == idioma.EN),
								OnCurrentIndexChanged: func() {
									if cbIdioma.CurrentIndex() == 1 {
										atual = idioma.EN
									} else {
										atual = idioma.PT
									}
									aplicar(app.Catalogo(atual))
								},
							},
						},
					},
					dec.Label{AssignTo: &lblLead, Font: dec.Font{PointSize: 8}},
					dec.PushButton{AssignTo: &btnUsar, MinSize: dec.Size{Height: 30}, OnClicked: usarAgora},
					dec.PushButton{AssignTo: &btnPen, MinSize: dec.Size{Height: 28}, OnClicked: salvarPendrive},
					dec.PushButton{AssignTo: &btnZip, MinSize: dec.Size{Height: 28}, OnClicked: gerarZip},
					dec.CheckBox{AssignTo: &chkRede},
					dec.VSpacer{},
					dec.Label{AssignTo: &lblStatus, Font: dec.Font{PointSize: 7}, TextColor: walk.RGB(110, 116, 128)},
				},
			},
			dec.Composite{
				AssignTo: &compPrep,
				Visible:  false,
				Layout:   dec.VBox{},
				Children: []dec.Widget{
					dec.VSpacer{},
					dec.Label{AssignTo: &lblPrep},
					dec.ProgressBar{AssignTo: &barra, MarqueeMode: true, MaxSize: dec.Size{Height: 16}},
					dec.PushButton{AssignTo: &btnOK, Text: "OK", Visible: false, MinSize: dec.Size{Height: 26}, MaxSize: dec.Size{Width: 90}, OnClicked: voltarInicio},
					dec.VSpacer{},
				},
			},
		},
	}).Run()
	if err != nil {
		return app.SaidaErro
	}
	return app.SaidaOK
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
